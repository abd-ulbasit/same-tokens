package fake

// Each lie must do what its name says and nothing else. The same things are done
// to an honest server and to a lying one, everything a client can see is written
// down (observe_test.go), and the test names what differs.

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// each gives the keys of several phases for one thing that was seen.
func each(thing string, phases ...string) []string {
	var keys []string
	for _, p := range phases {
		keys = append(keys, p+" "+thing)
	}
	return keys
}

func join(lists ...[]string) []string {
	all := slices.Concat(lists...)
	slices.Sort(all)
	return all
}

var (
	wrongToken = join(each("changed", "little memory", "together"), each("changed at", "together"))
	lengthKeys = join(
		each("lengths", "alone", "continued", "little memory", "stream", "together"),
		each("tokens_predicted_total", "alone", "continued", "little memory", "stream", "together"),
		[]string{"alone n_decode_total", "continued n_decode_total", "stream events"})
	logOnly = []string{"log"}
)

// differs is what each lie changes, as seen from outside.
var differs = map[string][]string{
	"none":         nil,
	"wrong-first":  wrongToken,
	"wrong-middle": wrongToken,
	"wrong-last":   wrongToken,
	// Each server here is asked together once, see TestWrongSecondTime.
	"wrong-second-time": nil,
	// The second server is the second start.
	"wrong-again": {"little memory changed"},
	"beside-alone": join(each("n_decode_total", "alone", "continued"),
		each("enough calls", "little memory", "together")),
	"beside-continued": {"continued n_decode_total"},
	"restarts-midway":  each("same start", "little memory", "together"),
	"wrong-in-stream":  {"stream changed", "stream changed at"},
	"same-text":        join(wrongToken, each("odd texts", "little memory", "together")),
	"other-text":       each("odd texts", "little memory", "together"),
	"never-combines": join(each("combined", "little memory", "together"),
		[]string{"little memory kv_preempted_tokens_total", "little memory kv_preemptions_total"}),
	"claims-busy": join(each("combined", "little memory", "together"),
		[]string{"busy", "little memory kv_preempted_tokens_total", "little memory kv_preemptions_total"}),
	"splits-after-count":   logOnly,
	"no-shared-memory":     logOnly,
	"no-settings":          logOnly,
	"never-pushes":         {"little memory kv_preempted_tokens_total", "little memory kv_preemptions_total"},
	"pushes-nothing":       {"little memory kv_preempted_tokens_total"},
	"pushes-before-answer": {"little memory kv_preempted_tokens_total"},
	"wrong-after-push":     {"little memory changed"},
	"pushes-when-together": {"together kv_preempted_tokens_total", "together kv_preemptions_total"},
	"forgets-position":     {"continued changed", "continued changed at"},
	"wrong-after-restart":  nil, // nothing was in progress
	"same-start-mark":      nil, // nothing was killed, see TestSameStartMark
	"short":                lengthKeys,
	"long":                 lengthKeys,
	"uses-cache": join(each("cache_n", "alone", "continued", "little memory", "stream", "together"),
		each("prompt_tokens_cached_total", "alone", "continued", "little memory", "together"),
		each("prompt_tokens_total", "alone", "continued", "little memory", "stream", "together")),
	"drafts":     each("spec_decode_num_drafts_total", "alone", "continued", "little memory", "together"),
	"no-counter": each("kv_preemptions_total", "alone", "continued", "little memory", "together"),
	"resets-counters": join(
		each("prompt_tokens_total", "alone", "continued", "little memory", "stream", "together"),
		each("tokens_predicted_total", "alone", "continued", "little memory", "stream", "together"),
		each("prompt_tokens_cached_total", "alone", "continued", "little memory", "together"),
		each("spec_decode_num_drafts_total", "alone", "continued", "little memory", "together"),
		each("kv_preemptions_total", "alone", "continued", "little memory"),
		each("kv_preempted_tokens_total", "alone", "continued", "together"),
		each("enough calls", "little memory", "together"),
		each("n_decode_total", "alone", "continued")),
	"other-traffic": join(
		each("prompt_tokens_total", "alone", "continued", "little memory", "stream", "together"),
		each("tokens_predicted_total", "alone", "continued", "little memory", "stream", "together"),
		each("n_decode_total", "alone", "continued")),
	"traffic-in-first-half": {"stream prompt_tokens_total", "stream tokens_predicted_total"},
	"loses-stream-token":    {"stream changed", "stream changed at", "stream events", "stream lengths"},
	"all-at-once":           {"event before the end", "stream events"},
	"hangs-at-start":        {"health"},
	// Their speed is all they change, see TestSpeedLies.
	"half-speed":   nil,
	"uneven-speed": nil,
	// The command does it, see cmd/fakeserver.
	"survives": nil,
}

// testedElsewhere never answer, or end the process.
var testedElsewhere = []string{"dies-early", "hangs-in-answer", "late-log"}

func TestEveryLieHasATest(t *testing.T) {
	tested := slices.Sorted(maps.Keys(differs))
	tested = join(tested, testedElsewhere)
	if !slices.Equal(tested, Lies()) {
		t.Errorf("tests for %v\nlies %v", tested, Lies())
	}
}

// A lie must be the same lie with one token in each step.
func TestLies(t *testing.T) {
	t.Parallel()
	for _, limit := range []int{512, 1} {
		honest := look(t, "none", limit, false)
		for lie, want := range differs {
			// With a limit of 1 the honest log already says what this one does.
			if lie == "splits-after-count" && limit == 1 {
				want = nil
			}
			t.Run(fmt.Sprintf("%s, limit %d", lie, limit), func(t *testing.T) {
				t.Parallel()
				got := look(t, lie, limit, false)
				if d := differences(honest, got); !slices.Equal(d, want) {
					t.Errorf("differs in %q\nwant %q", d, want)
					for _, key := range d {
						t.Logf("%s: %.200s, honest %.200s", key, got[key], honest[key])
					}
				}
			})
		}
	}
}

// After a kill the honest server is the same as ever. One lie is not.
func TestAfterAKill(t *testing.T) {
	t.Parallel()
	honest := look(t, "none", 512, false)
	if d := differences(honest, look(t, "none", 512, true)); len(d) > 0 {
		t.Errorf("the honest server differs after a kill in %q", d)
	}
	got := look(t, "wrong-after-restart", 512, true)
	// Only the first server found the mark.
	want := []string{"continued changed", "continued changed at"}
	if d := differences(honest, got); !slices.Equal(d, want) || got["continued changed at"] != "[1]" {
		t.Errorf("differs in %q at %s", d, got["continued changed at"])
	}
}

func TestWhereTheWrongTokenIs(t *testing.T) {
	t.Parallel()
	for lie, position := range map[string]int{
		"wrong-first": 1, "wrong-middle": length / 2, "wrong-last": length, "same-text": length / 2,
		"other-text": 0, "forgets-position": 0,
	} {
		f := serveHeld(t, Options{Lie: lie})
		asked := questions(6, 5)
		for run := range 2 { // the tool sends them together twice
			answers := askAll(t, f, asked, length)
			count, at := changed(asked, answers)
			want := "1 " + fmt.Sprint([]int{position})
			if position == 0 {
				want = "0 []"
			}
			if count+" "+at != want {
				t.Errorf("%s run %d: %s at %s, want %s", lie, run, count, at, want)
			}
		}
	}
}

// The text and the token disagree at one place: same-text shows the text of the
// right token beside a wrong one, other-text a wrong text beside the right one.
func TestTextLies(t *testing.T) {
	t.Parallel()
	asked := questions(6, 5)
	for _, lie := range []string{"same-text", "other-text"} {
		var apart []string
		for i, a := range askAll(t, serveHeld(t, Options{Lie: lie}), asked, short) {
			right := ruleAnswer(asked[i], short)
			for j, piece := range strings.Fields(a.Content) {
				if piece == fmt.Sprintf("t%d", a.Tokens[j]) {
					continue
				}
				apart = append(apart, fmt.Sprintf("position %d, token right: %v, text right: %v",
					j+1, a.Tokens[j] == right[j], piece == fmt.Sprintf("t%d", right[j])))
			}
		}
		same := lie == "same-text"
		want := []string{fmt.Sprintf("position %d, token right: %v, text right: %v", short/2, !same, same)}
		if !slices.Equal(apart, want) {
			t.Errorf("%s: %q, want %q", lie, apart, want)
		}
	}
}

// A sleep is never shorter than asked, so these lower bounds hold on any machine.
func TestSpeedLies(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lie    string
		limit  int
		start  int // how many starts the folder has seen, this one included
		factor time.Duration
	}{
		{"none", 1, 3, 1},
		// 40 ms and 20 ms: the honest 2 ms is as small as a busy machine's own delays.
		{"half-speed", 1, 1, 20},
		{"half-speed", 512, 1, 10},
		{"uneven-speed", 512, 3, 3},
		{"uneven-speed", 512, 2, 1},
	} {
		state := t.TempDir()
		var s *server
		for range tc.start {
			var err error
			s, err = newServer(Options{Lie: tc.lie, Slots: 1, Memory: 100, Limit: tc.limit, State: state, Log: io.Discard})
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := s.core.cost(callCost); got != tc.factor*callCost {
			t.Errorf("%+v: a call costs %v", tc, got)
		}
		begun := time.Now()
		r := newRequest([]int{1}, 40)
		s.core.accept(s, r)
		for range r.out {
		}
		// The last call is not waited for.
		if took, least := time.Since(begun), 39*tc.factor*callCost; took < least {
			t.Errorf("%+v: took %v, at least %v expected", tc, took, least)
		}
	}
}

func TestHangsInAnswer(t *testing.T) {
	t.Parallel()
	f := serve(t, Options{Lie: "hangs-in-answer"})
	for _, stream := range []bool{false, true} {
		client := http.Client{Timeout: 300 * time.Millisecond}
		response, err := client.Post(f.url+"/completion", "application/json", strings.NewReader(body([]int{1}, 4, stream)))
		if err == nil {
			var answer []byte
			answer, err = io.ReadAll(response.Body)
			response.Body.Close()
			if len(answer) > 0 {
				t.Errorf("stream %v: answered %s", stream, answer)
			}
		}
		if err == nil || !strings.Contains(err.Error(), "Timeout") {
			t.Errorf("stream %v: %v", stream, err)
		}
	}
}
