package main

// The kills as the tool makes them, by hand, and what package judge says about
// them: the lies that are about the kill must end in the rule they are for.

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

const (
	answerLength = 64
	cut          = 32
)

// starting lets one server start at a time. server.Start picks a port by
// listening on it and closing it. A process forked at that moment, by another
// start, holds the listener until its exec, and the port then looks busy. The
// tool starts one server at a time.
var starting sync.Mutex

type hand struct {
	t       *testing.T
	lie     string
	state   string
	servers []record.Server
	logs    map[*server.Process]string
}

// start starts a server as the tool does and waits until it is ready.
func (h *hand) start() (*server.Process, llama.Client) {
	h.t.Helper()
	log := filepath.Join(h.t.TempDir(), "log")
	command := []string{os.Args[0], "-state", h.state, "-lie", h.lie, "--port", "{port}", "-c", "{memory}", "-ub", "{limit}"}
	starting.Lock()
	p, err := server.Start(h.t.Context(), command, 4096, 512, log)
	starting.Unlock()
	if err != nil {
		h.t.Fatal(err)
	}
	h.logs[p] = log
	h.t.Cleanup(func() { h.stop(p) })
	client := llama.Client{Port: p.Port}
	ctx, cancel := context.WithTimeout(h.t.Context(), time.Minute)
	defer cancel()
	for !client.Ready(ctx) {
		select {
		case <-p.Done():
			h.t.Fatal("the server ended before it was ready")
		case <-ctx.Done():
			h.t.Fatal("the server was not ready in time")
		case <-time.After(time.Millisecond):
		}
	}
	text, err := os.ReadFile(log)
	if err != nil {
		h.t.Fatal(err)
	}
	info, err := llama.ReadLog(strings.NewReader(string(text)))
	if err != nil {
		h.t.Fatal(err)
	}
	info.Start, info.Memory, info.Limit = h.counters(client).Start, 4096, 512
	h.servers = append(h.servers, info)
	return p, client
}

// stop ends a server whose kill is not being looked at, its ghost first:
// server.Kill waits a while for a port that goes on answering.
func (h *hand) stop(p *server.Process) {
	endGhost(h.logs[p])
	p.Kill()
}

// endGhost ends the second process of the lie survives, when there is one.
func endGhost(log string) {
	text, err := os.ReadFile(log)
	if _, rest, found := strings.Cut(string(text), ghostLine); err == nil && found {
		id, _, _ := strings.Cut(rest, "\n")
		if pid, err := strconv.Atoi(id); err == nil {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

func (h *hand) counters(c llama.Client) record.Counters {
	h.t.Helper()
	counters, err := c.Counters(h.t.Context())
	if err != nil {
		h.t.Fatal(err)
	}
	return counters
}

func (h *hand) ask(c llama.Client, question int, send []int) record.Answer {
	h.t.Helper()
	tokens, cached, err := c.Ask(h.t.Context(), send, answerLength-(len(send)-2))
	if err != nil {
		h.t.Fatal(err)
	}
	return record.Answer{Question: question, Sent: send, Tokens: tokens, Cached: cached}
}

func (h *hand) alone(situation string, questions [][]int) record.Run {
	p, client := h.start()
	defer h.stop(p)
	run := record.Run{Situation: situation, Before: h.counters(client)}
	for i, q := range questions {
		run.Answers = append(run.Answers, h.ask(client, i+1, q))
	}
	run.After = h.counters(client)
	return run
}

// kill streams an answer, kills the server at the cut, and asks a new one for
// the rest.
func (h *hand) kill(question int, send []int) record.Kill {
	p, client := h.start()
	k := record.Kill{Question: question, Cut: cut, Start: h.servers[len(h.servers)-1].Start}
	var end server.End
	killed := false
	kill := func() {
		if !killed {
			killed = true
			var err error
			if end, err = p.Kill(); err != nil {
				h.t.Fatal(err)
			}
		}
	}
	// How the stream ends says nothing, see llama.Stream.
	_ = client.Stream(h.t.Context(), send, answerLength, func(e llama.Event) {
		if e.Final {
			k.Final = true
			return
		}
		k.Received = append(k.Received, e.Tokens...)
		k.Counts = append(k.Counts, e.Count)
		if len(k.Received) >= cut {
			kill()
		}
	})
	kill()
	k.Signal, k.PortClosed = end.Signal, end.PortClosed

	second, client := h.start()
	defer h.stop(second)
	k.Before = h.counters(client)
	if len(k.Received) >= cut {
		k.Rest = h.ask(client, question, append(append([]int(nil), send...), k.Received[:cut]...))
	}
	k.After = h.counters(client)
	return k
}

// killedRow runs "alone" twice and two kills, and gives the judge's row for them.
func killedRow(t *testing.T, lie string) judge.Row {
	h := &hand{t: t, lie: lie, state: t.TempDir(), logs: map[*server.Process]string{}}
	questions := [][]int{{9906, 1}, {100, 200}}
	r := record.Record{
		Head: record.Head{Format: 1, Questions: len(questions), Length: answerLength},
		Cuts: []int{cut},
		Runs: []record.Run{h.alone(record.Alone, questions), h.alone(record.AloneAgain, questions)},
	}
	for i, q := range questions {
		r.Kills = append(r.Kills, h.kill(i+1, q))
	}
	r.Servers = h.servers
	for _, row := range judge.Table(r) {
		if row.Name == record.Killed {
			return row
		}
	}
	t.Fatal("no row for the kills")
	return judge.Row{}
}

func TestKillsAsJudged(t *testing.T) {
	t.Setenv(asServer, "1")
	for lie, want := range map[string]struct {
		code           judge.Code
		changed, first int
	}{
		"none":                {judge.Counts, 0, 0},
		"all-at-once":         {judge.KilledTooLate, 0, 0},
		"same-start-mark":     {judge.SameStart, 0, 0},
		"survives":            {judge.StillAnswers, 0, 0},
		"dies-early":          {judge.NotKilled, 0, 0},
		"loses-stream-token":  {judge.LostToken, 0, 0},
		"beside-continued":    {judge.NotAlone, 0, 0},
		"wrong-in-stream":     {judge.Counts, 2, 8},
		"wrong-after-restart": {judge.Counts, 2, cut + 1},
		"forgets-position":    {judge.Counts, 2, cut + 1},
	} {
		t.Run(lie, func(t *testing.T) {
			t.Parallel()
			row := killedRow(t, lie)
			// The judge asks for the server's settings before it compares start
			// marks, and two servers with one mark have none it can find.
			if lie == "same-start-mark" && row.Code == judge.NoSettings {
				return
			}
			if row.Code != want.code || row.Changed != want.changed || row.First != want.first {
				t.Errorf("code %q, %d changed, first at %d (%s), want %+v", row.Code, row.Changed, row.First, row.Refused, want)
			}
		})
	}
}
