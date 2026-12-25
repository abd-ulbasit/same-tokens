package situations

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// outliving is the kind of server that starts another one outside its own
// process group and stays until it is killed.
const outliving = "outliving"

// startOutside runs the command in a session of its own, which a kill of our
// group does not reach, and writes its number to the file group. A shell ends it
// after a minute, should the test not get that far.
func startOutside(group string, command []string) error {
	watched := append([]string{"-c", `"$0" "$@" & sleep 60; kill $!`}, command...)
	outside := exec.Command("/bin/sh", watched...)
	outside.Stderr = os.Stderr // the server's log
	outside.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := outside.Start(); err != nil {
		return fmt.Errorf("starting a server outside the group: %w", err)
	}
	if err := os.WriteFile(group, []byte(strconv.Itoa(outside.Process.Pid)), 0o600); err != nil {
		return fmt.Errorf("writing the group's number: %w", err)
	}
	return outside.Wait()
}

// A server that is stopped between answers and goes on answering refuses the
// run it was stopped after. Here that is "alone", so no row can count.
//
// The first server is this test binary, which starts the fake server outside
// its group: see startOutside.
func TestAServerThatOutlivesAnOrdinaryStopGetsEveryRowRefused(t *testing.T) {
	t.Parallel()
	p, pids := fakePlan(t)
	p.Questions, p.Cuts = p.Questions[:2], p.Cuts[:1]
	folder := t.TempDir()
	body := "if [ ! -e '" + folder + "/group' ]; then\n" +
		asServer + "=" + outliving + " exec '" + os.Args[0] + "' '" + folder + "/group' '" + fakeserver + "' \"$@\"\nfi\n" +
		"exec '" + fakeserver + "' \"$@\""
	var command []string
	command, pids = script(t, body, p.Command[3:]...)
	p.Command = command
	t.Cleanup(func() {
		text, err := os.ReadFile(folder + "/group")
		group, bad := strconv.Atoi(strings.TrimSpace(string(text)))
		if err != nil || bad != nil || group <= 1 {
			t.Errorf("no group to end: %q, %v", text, err)
			return
		}
		if err := syscall.Kill(-group, syscall.SIGKILL); err != nil {
			t.Errorf("the server that was to outlive its stop had ended: %v", err)
		}
	})

	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	rows := judge.Table(got)
	if len(rows) == 0 || rows[0].Name != record.Alone {
		t.Fatalf("no row for alone: %+v", rows)
	}
	for _, row := range rows {
		if row.Code != judge.Stopped || !strings.Contains(row.Refused, "still answers") {
			t.Errorf("%s: code %q (%s)", row.Name, row.Code, row.Refused)
		}
	}
}
