package server

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// noSignal is End.Signal when the program was not ended by a signal.
const noSignal = -1

// End is how a server ended.
type End struct {
	// Signal is the number of the signal that ended the program, read from its
	// wait status. It is -1 when no signal did, for example when the program
	// exited. 9 means that signal 9 ended it and that we had not seen it end
	// before we sent ours: a 9 from outside just before Kill looks the same. A
	// program seen to have ended with a 9 that we did not send is -1.
	//
	// The program is the one the command names. For a wrapper script this
	// describes the script, not the server that the script started.
	Signal int
	// PortClosed is true when a connection to the port was refused.
	PortClosed bool
	// Open is why PortClosed is false: ErrStillAnswers, or why no look could tell.
	Open error
}

// sweep is what the sweeper runs once the tool lets go of its pipe: signal 9 to
// group $1 until there is nobody left to signal. Once is not enough: on macOS a
// process that is being forked while the group is signalled can miss the signal,
// and our tests found such survivors. The loop gives up after 500 rounds, which
// is over 5 seconds.
const sweep = `read -r line
i=0
while kill -9 -"$1" 2>/dev/null; do
	i=$((i+1))
	[ $i -lt 500 ] || exit 1
	sleep 0.01
done`

// guard is a small shell that waits for the tool to let go of a pipe. Only the
// tool can write to the pipe and nobody does, so the shell's read ends when the
// tool closes it or is gone, however it went.
type guard struct {
	shell *exec.Cmd
	line  io.Closer
}

// startGuard starts a shell in a process group of its own, so that Ctrl-C in a
// terminal does not reach it.
func startGuard(script string, args ...string) (guard, error) {
	shell := exec.Command("/bin/sh", append([]string{"-c", script, "sh"}, args...)...)
	shell.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	line, err := shell.StdinPipe()
	if err != nil {
		return guard{}, err
	}
	return guard{shell, line}, shell.Start()
}

// release closes the pipe and waits for the shell to end.
func (g guard) release() error {
	closed := g.line.Close()
	if err := g.shell.Wait(); err != nil {
		return errors.Join(err, closed)
	}
	return nil
}

// startGuards starts the two guards of a server. The anchor leads the process
// group that the server will join, and only stays: while it lives, no other
// program can get the group's number, also when the server has long ended. The
// sweeper stands outside the group and kills it.
func (p *Process) startGuards() error {
	anchor, err := startGuard("read -r line")
	if err != nil {
		return err
	}
	p.anchor = anchor
	p.group = anchor.shell.Process.Pid
	p.sweeper, err = startGuard(sweep, strconv.Itoa(p.group))
	if err != nil {
		return errors.Join(err, anchor.release())
	}
	return nil
}

// endGuards ends the anchor and then lets the sweeper finish the group.
func (p *Process) endGuards() error {
	// The anchor's read fails when its pipe closes, so it always ends with an
	// error. Only a failure to wait for it is one.
	var ended *exec.ExitError
	anchor := p.anchor.release()
	if errors.As(anchor, &ended) {
		anchor = nil
	}
	// The anchor first: on Linux an ended process that nobody has waited for
	// can still be signalled, so the sweeper would never be done.
	sweeper := p.sweeper.release()
	if sweeper != nil {
		sweeper = fmt.Errorf("processes are left in group %d: %w", p.group, sweeper)
	}
	return errors.Join(anchor, sweeper)
}

func (p *Process) wait() {
	// The error only repeats the wait status, which Kill reads.
	_ = p.program.Wait()
	close(p.done)
}

// Done is closed when the program has ended, for whatever reason.
func (p *Process) Done() <-chan struct{} { return p.done }

// stop kills the server and returns when it is gone. The context and Kill may
// both ask; it happens once.
func (p *Process) stop() error {
	p.once.Do(func() { p.stopped = p.killAll() })
	return p.stopped
}

// killAll sends signal 9 to the program, which may have left the group, waits
// for it, and then has the group killed.
func (p *Process) killAll() error {
	select {
	case <-p.done:
	default:
		p.sent = true
	}
	err := p.program.Process.Kill()
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err // waiting now could wait for ever
	}
	<-p.done
	return p.endGuards()
}

// Kill sends signal 9 to the server and everything in its process group, waits
// until they have ended, tries the port and gives up the claim on it. When Kill
// fails the claim stays, because the server may still be there.
func (p *Process) Kill() (End, error) {
	if err := p.stop(); err != nil {
		return End{}, fmt.Errorf("kill the server on port %d: %w", p.Port, err)
	}
	if p.program.ProcessState == nil {
		return End{}, fmt.Errorf("kill the server on port %d: could not wait for it", p.Port)
	}
	status := p.program.ProcessState.Sys().(syscall.WaitStatus)
	signal := noSignal
	if status.Signaled() {
		signal = int(status.Signal())
	}
	if signal == int(syscall.SIGKILL) && !p.sent {
		signal = noSignal
	}
	open := closes(p.Port)
	end := End{Signal: signal, PortClosed: open == nil, Open: open}
	// Only now may another server have the number. A second Kill closes a closed
	// listener, which changes nothing.
	_ = p.claim.Close()
	return end, nil
}
