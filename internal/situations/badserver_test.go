package situations

// Two servers that go wrong in ways no lie of the fake does, run by the test
// binary itself so that the tool can start and kill them: each is the honest
// fake with one request answered badly.

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/fake"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// asServer holds the kind of server the test binary is to be.
const asServer = "SITUATIONS_TEST_SERVER"

const (
	// noWholeAnswers streams, and never answers a request without a stream.
	noWholeAnswers = "no-whole-answers"
	// losesTokens ends each stream after one token, having counted 32.
	losesTokens = "loses-tokens"
)

func serveAs(kind string) error {
	if kind == quickEngine { // its flags are the fake engine's
		return serveQuickEngine(os.Args[1:])
	}
	if kind == outliving { // its flags are the fake server's, not these
		return startOutside(os.Args[1], os.Args[2:])
	}
	flags := flag.NewFlagSet(kind, flag.ContinueOnError)
	port := flags.Int("port", 0, "")
	state := flags.String("state", "", "")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	honest, err := fake.New(fake.Options{Slots: 8, Memory: 4096, Limit: 512, State: *state, Log: os.Stderr})
	if err != nil {
		return err
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		asks := r.URL.Path == "/completion"
		switch {
		case asks && kind == noWholeAnswers && strings.Contains(string(body), `"stream":false`):
			<-r.Context().Done()
		case asks && kind == losesTokens:
			const event = "data: {\"tokens\":%s,\"tokens_predicted\":%d,\"stop\":%v,\"timings\":{\"cache_n\":0}}\n\n"
			fmt.Fprintf(w, event, "[7]", 1, false)
			fmt.Fprintf(w, event, "[]", 32, true)
		default:
			honest.ServeHTTP(w, r)
		}
	})
	return http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), handler)
}

// killsOf makes the kills of three questions at cut 8 on a server of this kind.
func killsOf(t *testing.T, kind string) record.Record {
	t.Helper()
	p, _ := fakePlan(t)
	command, pids := script(t, asServer+"="+kind+" exec '"+os.Args[0]+`' "$@"`, "-state", t.TempDir())
	p.Command, p.Questions, p.Cuts, p.AnswerLimit = command, p.Questions[:3], []int{8}, time.Second
	s := &session{plan: p, checked: true}
	if err := os.MkdirAll(p.Logs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.kills(context.Background()); err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	return s.record
}

func TestASecondHalfThatTakesTheWholeLimitEndsTheKills(t *testing.T) {
	got := killsOf(t, noWholeAnswers)
	first := got.Kills[0]
	if len(got.Servers) != 2 || first.Signal != 9 || !strings.Contains(first.Problem, "not done within 1s") {
		t.Errorf("%d servers, the first kill: %+v", len(got.Servers), first)
	}
	for _, k := range got.Kills[1:] {
		if !strings.Contains(k.Problem, "not tried: after question 1 at cut 8 the second half took a whole time limit") {
			t.Errorf("question %d: %q", k.Question, k.Problem)
		}
	}
}

// The final event says how many tokens the server wrote. When that is more than
// arrived, a reader must see it: the question has to be replaced.
func TestAStreamThatLosesTokensSaysWhatTheServerCounted(t *testing.T) {
	got := killsOf(t, losesTokens)
	for _, k := range got.Kills {
		for _, want := range []string{
			"the stream ended with 1 tokens, before the cut of 8 and before the kill",
			"the server counted 32: tokens were lost, replace this question",
			"its final event had arrived",
		} {
			if !strings.Contains(k.Problem, want) {
				t.Errorf("question %d: %q has no %q", k.Question, k.Problem, want)
			}
		}
		if !k.Final || len(k.Counts) != 1 || k.Signal != 9 {
			t.Errorf("question %d: %+v", k.Question, k)
		}
	}
}
