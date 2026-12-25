package judge

// An honest record of our engine as it is played by package fake: asked through
// package own, with the answers and counts that came back. It holds what the
// hand record only says of the engine against a second account of it: blocks
// found again, push-outs and steps with several requests in them.

import (
	"context"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/own"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	playedLength = 24
	playedCut    = 8
)

// The first question ends on a block's border.
var playedSizes = []int{32, 40, 40, 40}

type player struct {
	t         *testing.T
	ctx       context.Context
	state     string // one for all, so that each start has a mark of its own
	questions [][]int
}

// engine is a new fake engine with room for so many requests and blocks, and
// its entry in the list of servers. Engines are started one after the other;
// what they are asked may run side by side.
func (p player) engine(together, blocks int, atOnce bool) (own.Client, record.Server) {
	handler, err := fake.NewEngine(fake.EngineOptions{Together: together, Blocks: blocks, State: p.state})
	if err != nil {
		p.t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	if atOnce {
		web.Config.Handler = allArrived(together, handler)
	}
	p.t.Cleanup(web.Close)
	c := own.Client{Port: web.Listener.Addr().(*net.TCPAddr).Port}
	server, _, err := c.Settings(p.ctx, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	before, err := c.Counters(p.ctx)
	if err != nil {
		p.t.Fatal(err)
	}
	server.Start, server.Memory = before.Start, blocks
	return c, server
}

// allArrived lets no question in until n are there, so that all of them are in
// the line for the first step, also on a loaded machine.
func allArrived(n int, handler http.Handler) http.Handler {
	var missing sync.WaitGroup
	missing.Add(n)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/answer" {
			missing.Done()
			missing.Wait()
		}
		handler.ServeHTTP(w, r)
	})
}

// ask sends question q from after the first cut tokens of its answer alone.
func (p player) ask(c own.Client, q, cut int, first []int) record.Answer {
	send := slices.Concat(p.questions[q-1], first)
	e, err := c.Ask(p.ctx, send, playedLength-cut)
	if err != nil {
		p.t.Error(err)
	}
	return record.Answer{Question: q, Sent: send, Tokens: e.Tokens, Scores: e.Scores, Start: e.Start}
}

// run asks every question, all at once or one after the other.
func (p player) run(c own.Client, situation string, cut int, alone []record.Answer, atOnce bool) record.Run {
	run := record.Run{Situation: situation, Cut: cut, Answers: make([]record.Answer, len(p.questions))}
	run.Before = p.counters(c)
	var all sync.WaitGroup
	for i := range p.questions {
		one := func() {
			var first []int
			if cut > 0 {
				first = alone[i].Tokens[:cut]
			}
			run.Answers[i] = p.ask(c, i+1, cut, first)
		}
		if atOnce {
			all.Go(one)
		} else {
			one()
		}
	}
	all.Wait()
	run.After = p.counters(c)
	return run
}

func (p player) counters(c own.Client) record.Counters {
	got, err := c.Counters(p.ctx)
	if err != nil {
		p.t.Error(err)
	}
	return got
}

// firstHalf streams an answer to the end and keeps what had arrived when a
// server would have been killed.
func (p player) firstHalf(c own.Client, q int, k *record.Kill) {
	err := c.Stream(p.ctx, p.questions[q-1], playedLength, func(e client.Event) {
		if len(k.Received) <= k.Cut {
			k.Received, k.Scores = append(k.Received, e.Tokens...), append(k.Scores, e.Scores...)
			k.Counts, k.Marked = append(k.Counts, e.Count), e.Start
		}
	})
	if err != nil {
		p.t.Error(err)
	}
}

func played(t *testing.T) record.Record {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel) // only matters when something is wrong
	p := player{t: t, ctx: ctx, state: t.TempDir()}
	for q, size := range playedSizes {
		p.questions = append(p.questions, tokens(1000*(q+1), size))
	}
	n := len(p.questions)
	r := record.Record{Head: record.Head{Format: 1, Questions: n, Length: playedLength, Speaks: own.Kind.Name,
		Unsaid: own.Kind.Unsaid}, Cuts: []int{playedCut}}
	engine := func(blocks int, atOnce bool) own.Client {
		c, server := p.engine(n, blocks, atOnce)
		r.Servers = append(r.Servers, server)
		return c
	}
	alone := p.run(engine(256, false), record.Alone, 0, nil, false)

	r.Runs = []record.Run{alone, {}, {}, {}, {}, {}}
	// 12 blocks hold the four questions, but not with their answers.
	runs := []struct {
		situation string
		c         own.Client
		cut       int
		atOnce    bool
	}{
		{record.AloneAgain, engine(256, false), 0, false},
		{record.Together, engine(256, true), 0, true},
		{record.Together, engine(256, true), 0, true},
		{record.LowMemory, engine(12, true), 0, true},
		{record.Finished, engine(256, false), playedCut, false},
	}
	var engines []own.Client // engines[i] answers the second half of kill i-1 and is kill i
	var marks []string
	for range n + 1 {
		engines = append(engines, engine(256, false))
		marks = append(marks, r.Servers[len(r.Servers)-1].Start)
	}
	r.Kills = make([]record.Kill, n)
	for i := range r.Kills {
		r.Kills[i] = record.Kill{Question: i + 1, Cut: playedCut, Start: marks[i], Signal: 9, PortClosed: true}
	}
	var all sync.WaitGroup
	for i, run := range runs {
		all.Go(func() { r.Runs[i+1] = p.run(run.c, run.situation, run.cut, alone.Answers, run.atOnce) })
	}
	for i, c := range engines {
		all.Go(func() {
			if i > 0 {
				k := &r.Kills[i-1]
				k.Before = p.counters(c)
				k.Rest = p.ask(c, i, playedCut, alone.Answers[i-1].Tokens[:playedCut])
				k.After = p.counters(c)
			}
			if i < n {
				p.firstHalf(c, i+1, &r.Kills[i])
			}
		})
	}
	all.Wait()
	return r
}

func TestEnginePlayed(t *testing.T) {
	// The fake waits before the last token of an engine's first answers. Run
	// beside the other parallel tests, and after all the quick ones.
	t.Parallel()
	r := played(t)
	rows := Table(r)
	if got := refusals(t, rows); len(got) != 0 || len(rows) != 6 {
		t.Fatalf("refused %v of %v: %+v", got, labels(rows), rows)
	}
	for _, row := range rows {
		if row.Changed != 0 {
			t.Errorf("%s: %d changed", label(row), row.Changed)
		}
		if together := row.Name == record.Together; together != (row.PerStep >= 2) {
			t.Errorf("%s: %v tokens a step", label(row), row.PerStep)
		}
	}
	// The record does hold what it is about.
	low := r.Runs[4]
	again := low.After.Counted.Rows - (low.After.Read + low.After.Written - 4)
	if low.After.Pushed == 0 || again <= 40*low.After.Pushed {
		t.Errorf("%d push-outs, %d rows again", low.After.Pushed, again)
	}
	// And the engine's own counts keep the rules: a block it kept shows.
	x := &r.Runs[1]
	x.After.Counted.Rows -= blockSize
	want := map[string]Code{}
	for _, row := range rows {
		want[label(row)] = Cached
	}
	if got := refusals(t, Table(r)); !maps.Equal(got, want) {
		t.Errorf("16 rows fewer in alone, again: %v", got)
	}
}
