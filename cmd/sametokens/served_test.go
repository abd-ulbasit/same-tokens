package main

// The test binary as the fake of our engine. The built fake server pauses 2 s
// before a last token twice after every start, so that a kill lands in an answer,
// and a run of the tool starts many engines. This one pauses for nothing: the
// answers that will be killed it holds until the reader is gone.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// asEngine is the variable of the environment that makes the test binary serve.
const asEngine = "SAMETOKENS_TEST_ENGINE"

// heldWork is how many tokens the fake calculates for an answer that will be
// killed. It takes 2 ms or more for each.
const heldWork = 900

// engineScript writes engine.sh: it notes its process, runs first, and serves.
func (b bench) engineScript(first string) {
	b.t.Helper()
	b.write("engine.sh", fmt.Sprintf("#!/bin/sh\ncd '%s'\necho $$ >>pids\n%s\n%s=1 exec '%s' \"$@\"\n",
		b.folder, first, asEngine, os.Args[0]))
}

func serveEngine(args []string) error {
	var o fake.EngineOptions
	flags := flag.NewFlagSet(asEngine, flag.ContinueOnError)
	flags.StringVar(&o.State, "state", "", "")
	flags.StringVar(&o.Lie, "lie", "", "")
	flags.IntVar(&o.Together, "together", 8, "")
	flags.IntVar(&o.Blocks, "blocks", 0, "")
	flags.BoolVar(&o.BreakRule1, "break-rule-1", false, "")
	flags.Int("threads", 1, "")
	port := flags.Int("port", 0, "")
	holdAfter := flags.Int("hold-after", -1, "starts before the first engine that is killed")
	holdLength := flags.Int("hold-length", 0, "the length of an answer that will be killed")
	var meeting fake.Meeting
	flags.Var(&meeting, "meet", "which questions wait for each other")
	if err := flags.Parse(args); err != nil {
		return err
	}
	engine, err := fake.NewEngine(o)
	if err != nil {
		return err
	}
	starts, err := startNumber(o.State)
	if err != nil {
		return err
	}
	engine = meeting.Hold(int(starts), engine)
	holds := *holdAfter >= 0 && starts > int64(*holdAfter)
	held := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		// Only a first half asks for the whole length on these engines.
		if q, err := wire.ReadQuestion(bytes.NewReader(body)); err == nil && holds && q.Length == *holdLength {
			w = &allButLast{ResponseWriter: w, left: q.Length, gone: r.Context().Done()}
			// Holding back the last line is not enough: the fake would finish
			// calculating the answer some 50 ms after the cut and drop its mark
			// "answering", and a kill that came later would not count as one. So
			// it is asked for so much that it is still at work then, for more
			// than a second.
			q.Length = heldWork
			longer, err := json.Marshal(q)
			if err != nil {
				panic(fmt.Sprintf("writing a question: %v", err))
			}
			r.Body = io.NopCloser(bytes.NewReader(longer))
		}
		engine.ServeHTTP(w, r)
	})
	return http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), held)
}

// startNumber counts the starts of a server in this folder, this one included. A
// fake counts its own in the same folder, apart from this.
func startNumber(state string) (int64, error) {
	starts, err := os.OpenFile(state+"/served", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer starts.Close()
	if _, err := starts.WriteString("."); err != nil {
		return 0, err
	}
	info, err := starts.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// allButLast sends every line of an answer but the last, and then waits for the
// reader to go. So the answer cannot have ended when the kill arrives.
type allButLast struct {
	http.ResponseWriter
	left int // lines until the last one
	gone <-chan struct{}
}

func (w *allButLast) Write(line []byte) (int, error) {
	if w.left -= bytes.Count(line, []byte("\n")); w.left <= 0 {
		<-w.gone
		return 0, errors.New("the reader is gone, the last line was never sent")
	}
	return w.ResponseWriter.Write(line)
}

func (w *allButLast) Unwrap() http.ResponseWriter { return w.ResponseWriter }
