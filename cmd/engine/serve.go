package main

// Serving: the same model and line, with the questions coming over HTTP instead
// of from an ask file. Package serve does the answering. Here is what only the
// process knows: what it is, where it listens, and when it has to end.

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"

	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/serve"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// serveQuestions answers over HTTP until a step fails. It never returns nil. The
// caller must then end the program: the readers who are waiting learn from the
// cut connections that their answers are not whole.
func serveQuestions(o options, errs io.Writer) error {
	// Before the model: the program's file may be replaced while that loads.
	file, err := program()
	if err != nil {
		return fmt.Errorf("reading the program's own file, for its sha256: %w", err)
	}
	model, err := loadModel(o)
	if err != nil {
		return err
	}
	line := schedule.New(model, makePool(o.sizes, o.blocks), o.settings(o.together))
	server := serve.New(model, line, startState(o, model, file))
	// Only now, with the model loaded: whoever can connect gets an answer.
	port, err := net.Listen("tcp", o.serve)
	if err != nil {
		return fmt.Errorf("-serve %s: %w", o.serve, err)
	}
	// The one way to learn the port when -serve leaves it to the system.
	fmt.Fprintf(errs, "engine: listening on %s\n", port.Addr())
	return answerOn(port, server)
}

// answerOn answers on port until the HTTP server or the line ends, and says why.
func answerOn(port net.Listener, server *serve.Server) error {
	ended := make(chan error, 2)
	go func() {
		// No Read- or WriteTimeout: one of 10 s would cut every answer that takes longer.
		err := (&http.Server{Handler: server.Handler()}).Serve(port)
		ended <- fmt.Errorf("serving on %s: %w", port.Addr(), err)
	}()
	go func() { ended <- server.Run() }()
	return <-ended
}

// readProgram reads the running program's file: another build may round another
// way. On Linux /proc/self/exe is that very file, also when it was replaced.
func readProgram() ([]byte, error) {
	if runtime.GOOS == "linux" {
		return os.ReadFile("/proc/self/exe")
	}
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// startState is what /state says from the start on. The conditions are equal on
// two engines that must give the same bits, and the router compares them.
func startState(o options, model *engine.Model, program []byte) wire.State {
	sum := sha256.Sum256(program)
	state := wire.State{
		// The mark: how the lines of this start are told from those of any other.
		Engine: rand.Text()[:16],
		Conditions: fmt.Sprintf("model=%.16s program=%x system=%s/%s",
			o.sizes.File, sum[:8], runtime.GOOS, runtime.GOARCH),
	}
	// What is broken is said twice, from here: in words, and in the conditions, so
	// that a broken engine never passes for the same as a right one. There is one
	// switch at most: parseOptions refuses both.
	// Read from the model, not from the flag: it says which path the sums take.
	if model.BreakRule1 {
		state.Broken, state.Conditions = "rule 1", state.Conditions+" broken=1"
	}
	if o.breakRule4 {
		state.Broken, state.Conditions = "rule 4", state.Conditions+" broken=4"
	}
	return state
}
