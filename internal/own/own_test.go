package own

// Against the real server of package serve, with the tiny model.

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/engine"
	"github.com/abd-ulbasit/same-tokens/internal/memory"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/schedule"
	"github.com/abd-ulbasit/same-tokens/internal/serve"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const (
	model      = "../../reference/tiny/model.safetensors"
	mark       = "MARKOFTHISSTART0"
	conditions = "model=0123 program=4567 system=any/any broken=1"
)

// at starts a server on this machine and returns a client for it.
func at(t testing.TB, handler http.Handler) Client {
	t.Helper()
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return Client{Port: web.Listener.Addr().(*net.TCPAddr).Port}
}

// served is a client for a real server that has just started. asked gets every
// body that was sent to it.
func served(t *testing.T) (c Client, asked *[]string) {
	t.Helper()
	m, err := engine.Load(model, engine.Tiny)
	if err != nil {
		t.Fatal(err)
	}
	s := engine.Tiny
	pool := memory.NewPool(s.Layers, s.Keys*s.HeadWidth, 16, 8)
	line := schedule.New(m, pool, schedule.Settings{Together: 4, Threads: 1})
	server := serve.New(m, line, wire.State{Engine: mark, Conditions: conditions, Broken: "rule 1"})
	// Never ends while the steps go well, and these do.
	go server.Run()
	asked = &[]string{}
	handler := server.Handler()
	return at(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			*asked = append(*asked, string(body))
			r.Body = io.NopCloser(strings.NewReader(string(body)))
		}
		handler.ServeHTTP(w, r)
	})), asked
}

// An answer whole and the same answer as a stream, and what was sent for it.
func TestAskAndStream(t *testing.T) {
	question := []int{5, 12, 19, 26, 33, 40, 47, 54}
	first, asked := served(t)
	if err := first.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	whole, err := first.Ask(context.Background(), question, 5)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"tokens":[5,12,19,26,33,40,47,54],"length":5,"temperature":0,"seed":0}`
	if !slices.Equal(*asked, []string{want}) {
		t.Errorf("sent %q, want %s", *asked, want)
	}
	if len(whole.Tokens) != 5 || len(whole.Scores) != 5 || whole.Start != mark || whole.Count != 5 ||
		!whole.Final || whole.Cached != 0 {
		t.Errorf("the whole answer is %+v", whole)
	}

	// A new server: the same question must give the same tokens and scores.
	second, _ := served(t)
	var events []client.Event
	if err := second.Stream(context.Background(), question, 5, func(e client.Event) { events = append(events, e) }); err != nil {
		t.Fatal(err)
	}
	for i, e := range events {
		wanted := client.Event{Tokens: []int{whole.Tokens[i]}, Scores: []string{whole.Scores[i]},
			Start: mark, Count: i + 1, Final: i == 4}
		if !reflect.DeepEqual(e, wanted) {
			t.Errorf("event %d is %+v, want %+v", i+1, e, wanted)
		}
	}
	if len(events) != 5 || slices.Compact(slices.Sorted(slices.Values(whole.Scores)))[0] == "" {
		t.Errorf("%d events, scores %q", len(events), whole.Scores)
	}
}

func TestCountersAndSettings(t *testing.T) {
	c, _ := served(t)
	before, err := c.Counters(context.Background())
	if want := (record.Counters{Start: mark, Counted: &record.Counted{}}); err != nil || !reflect.DeepEqual(before, want) {
		t.Errorf("at the start %+v, %v", before, err)
	}
	if _, err := c.Ask(context.Background(), []int{5, 12, 19, 26, 33, 40, 47, 54}, 5); err != nil {
		t.Fatal(err)
	}
	// 8 tokens in one step, then 4 steps of one. The last token is never read.
	want := record.Counters{Start: mark, Calls: 5, Read: 8, Written: 5, Counted: &record.Counted{Asked: 1, Rows: 12}}
	if got, err := c.Counters(context.Background()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("after one answer %+v %+v, %v; want %+v %+v", got, got.Counted, err, want, want.Counted)
	}
	settings, complete, err := c.Settings(context.Background(), nil)
	wantSettings := record.Server{Build: "program=4567 system=any/any", Info: conditions, Broken: "rule 1"}
	if err != nil || !complete || settings != wantSettings {
		t.Errorf("settings %+v, %v, %v; want %+v", settings, complete, err, wantSettings)
	}
}

// Seven numbers that differ, so that none can stand in for another, and none is
// left out without a difference.
func TestEveryCounterFromItsOwnNumber(t *testing.T) {
	body := `{"engine":"A","conditions":"program=1 system=x/y","broken":"",` +
		`"waiting":1,"questions":2,"read":3,"written":4,"steps":5,"rows":6,"pushed":7}`
	got, err := answers(t, 200, body, false).Counters(context.Background())
	want := record.Counters{Start: "A", Calls: 5, Read: 3, Written: 4, Pushed: 7,
		Counted: &record.Counted{Asked: 2, Rows: 6}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %+v, %v; want %+v %+v", got, got.Counted, err, want, want.Counted)
	}
}

func TestKind(t *testing.T) {
	want := []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}
	if Kind.Name != "engine" || !Kind.Fresh || !slices.Equal(Kind.Unsaid, want) || Kind.New(7) != (Client{Port: 7}) {
		t.Errorf("the kind is %+v", Kind)
	}
}
