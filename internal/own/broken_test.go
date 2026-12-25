package own

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// line is a line of an answer as the engine writes one.
func line(position, token int, engine string) string {
	data, err := json.Marshal(wire.Token{Position: position, Token: token, Fingerprint: "0123456789abcdef", Engine: engine})
	if err != nil {
		panic(err)
	}
	return string(data) + "\n"
}

// answers gives this status and body to every request. With more it then drops
// the connection, so that the answer does not end in order.
func answers(t *testing.T, status int, body string, more bool) Client {
	return at(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
		if more {
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
	}))
}

// The question has 3 tokens and 2 are asked for.
func TestAnswersThatAreRefused(t *testing.T) {
	one, two := line(3, 7, "A"), line(4, 8, "A")
	for name, c := range map[string]struct {
		status int
		body   string
		more   bool
		events int
		want   string
	}{
		"no line":            {200, "", false, 0, "the answer ended early, after 0 of 2 lines"},
		"ends early":         {200, one, false, 1, "the answer ended early, after 1 of 2 lines"},
		"starts too late":    {200, two + line(5, 8, "A"), false, 0, "line 1 is out of order: position 4, want 3"},
		"a position twice":   {200, one + one, false, 1, "line 2 is out of order: position 3, want 4"},
		"a position left":    {200, one + line(5, 8, "A"), false, 1, "line 2 is out of order: position 5, want 4"},
		"two marks":          {200, one + line(4, 8, "B"), false, 1, `two marks in one answer, "A" and then "B"`},
		"a line too many":    {200, one + two + line(5, 9, "A"), false, 2, "a line too many after the 2 asked for"},
		"a byte too many":    {200, one + two + "\n", false, 2, "a line too many after the 2 asked for"},
		"cut in a line":      {200, one + two[:20], false, 1, "line 2: reading the line of a token"},
		"no new line":        {200, one + strings.TrimSuffix(two, "\n"), false, 1, "it was cut off"},
		"a field missing":    {200, strings.Replace(one, `"token":7,`, "", 1) + two, false, 0, "line 1: reading"},
		"connection dropped": {200, one, true, 1, "reading after 1 of 2 lines: unexpected EOF"},
		"refused":            {400, "serve: no", false, 0, `HTTP 400 Bad Request: "serve: no"`},
	} {
		asked := answers(t, c.status, c.body, c.more)
		events := 0
		err := asked.Stream(context.Background(), []int{1, 2, 3}, 2, func(client.Event) { events++ })
		if err == nil || events != c.events || !strings.Contains(err.Error(), c.want) || !strings.HasPrefix(err.Error(),
			"streaming 2 tokens after the 3 tokens of a question that begins [1 2 3]: ") {
			t.Errorf("%s: %d events and %v, want %d and %q", name, events, err, c.events, c.want)
		}
		got, err := asked.Ask(context.Background(), []int{1, 2, 3}, 2)
		if err == nil || got.Tokens != nil || got.Final || !strings.Contains(err.Error(), c.want) || !strings.HasPrefix(err.Error(),
			"asking for 2 tokens after the 3 tokens of a question that begins [1 2 3]: ") {
			t.Errorf("%s: %+v and %v, want %q", name, got, err, c.want)
		}
	}
}

func TestStatesThatAreRefused(t *testing.T) {
	text := func(change func(*wire.State)) string {
		s := wire.State{Engine: "A", Conditions: "model=1 program=2 system=x/y"}
		change(&s)
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	good := text(func(*wire.State) {})
	// Every call reads the state, so each of them must refuse.
	for name, c := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"HTTP error":       {500, "no", "500 Internal Server Error"},
		"no field":         {200, strings.Replace(good, `"rows":0,`, "", 1), "reading the state of an engine"},
		"empty mark":       {200, text(func(s *wire.State) { s.Engine = "" }), "an empty engine mark"},
		"negative waiting": {200, text(func(s *wire.State) { s.Waiting = -1 }), "a negative number"},
		"negative asked":   {200, text(func(s *wire.State) { s.Questions = -1 }), "a negative number"},
		"negative read":    {200, text(func(s *wire.State) { s.Read = -1 }), "a negative number"},
		"negative written": {200, text(func(s *wire.State) { s.Written = -1 }), "a negative number"},
		"negative steps":   {200, text(func(s *wire.State) { s.Steps = -1 }), "a negative number"},
		"negative rows":    {200, text(func(s *wire.State) { s.Rows = -1 }), "a negative number"},
		"negative pushed":  {200, text(func(s *wire.State) { s.Pushed = -1 }), "a negative number"},
	} {
		asked := answers(t, c.status, c.body, false)
		counters, err := asked.Counters(context.Background())
		_, complete, serr := asked.Settings(context.Background(), nil)
		for _, got := range []error{asked.Ready(context.Background()), err, serr} {
			if got == nil || !strings.Contains(got.Error(), c.want) {
				t.Errorf("%s: got %v, want %q", name, got, c.want)
			}
		}
		if counters.Start != "" || counters.Counted != nil || complete {
			t.Errorf("%s: %+v, complete %v", name, counters, complete)
		}
	}
	// The build of the results file comes from two words, each there once.
	for _, conditions := range []string{"model=1 system=x/y", "program=2", "program=2 program=3 system=x/y", "program= system=x/y"} {
		asked := answers(t, 200, text(func(s *wire.State) { s.Conditions = conditions }), false)
		server, complete, err := asked.Settings(context.Background(), nil)
		if err == nil || complete || server.Build != "" || !strings.Contains(err.Error(), "reading the settings of port") {
			t.Errorf("%s: %+v, %v, %v", conditions, server, complete, err)
		}
	}
}

// No server there: every call says so.
func TestNoServer(t *testing.T) {
	gone := Client{Port: 1}
	if err := gone.Ready(context.Background()); err == nil {
		t.Error("ready")
	}
	if _, err := gone.Ask(context.Background(), []int{1}, 1); err == nil {
		t.Error("answered")
	}
}
