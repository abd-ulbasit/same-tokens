package fake

// What a client of one server, or two, can see, written down by name.

import (
	"bufio"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// Short answers, so that all lies can be tried in seconds.
const short = 32

type seenOutside map[string]string

// changed counts the answers that are not what the rule gives, and lists where
// each of those first differs, from 1. A missing token is not a difference.
func changed(asked [][]int, answers []event) (string, string) {
	var at []int
	for i, a := range answers {
		right := ruleAnswer(asked[i], len(a.Tokens))
		for j := range a.Tokens {
			if a.Tokens[j] != right[j] {
				at = append(at, j+1)
				break
			}
		}
	}
	return fmt.Sprint(len(at)), fmt.Sprint(at)
}

func (s seenOutside) answers(phase string, asked [][]int, answers []event) {
	var lengths, cached, texts []int
	for _, a := range answers {
		lengths = append(lengths, len(a.Tokens), a.Predicted)
		cached = append(cached, a.Timings.CacheN)
		if a.Content != textOf(a.Tokens) {
			texts = append(texts, 1)
		}
	}
	s[phase+" changed"], s[phase+" changed at"] = changed(asked, answers)
	s[phase+" lengths"] = fmt.Sprint(lengths)
	s[phase+" cache_n"] = fmt.Sprint(cached)
	s[phase+" odd texts"] = fmt.Sprint(len(texts))
}

func textOf(tokens []int) string {
	all := ""
	for _, t := range tokens {
		all += fmt.Sprintf(" t%d", t)
	}
	return all
}

var counterNames = []string{
	"prompt_tokens_total", "prompt_tokens_cached_total", "tokens_predicted_total", "n_decode_total",
	"kv_preemptions_total", "kv_preempted_tokens_total", "spec_decode_num_drafts_total",
}

// counted runs a phase and writes down how much each counter grew, as the tool does.
func (s seenOutside) counted(t *testing.T, f fixture, phase string, names []string, run func()) map[string]int {
	before, start := metrics(t, f)
	run()
	after, end := metrics(t, f)
	s[phase+" same start"] = fmt.Sprint(start == end)
	grew := map[string]int{}
	for _, name := range names {
		a, there := after[name]
		grew[name] = a - before[name]
		if s[phase+" "+name] = fmt.Sprint(grew[name]); !there {
			s[phase+" "+name] = "missing"
		}
	}
	return grew
}

// alone asks one question at a time, then one that ends in part of an answer.
func (s seenOutside) alone(t *testing.T, f fixture, asked [][]int) {
	var answers []event
	s.counted(t, f, "alone", counterNames, func() {
		for _, q := range asked {
			answers = append(answers, ask(t, f, q, short))
		}
	})
	s.answers("alone", asked, answers)
	first := append(slices.Clone(asked[0]), ruleAnswer(asked[0], 5)...)
	var rest event
	s.counted(t, f, "continued", counterNames, func() { rest = ask(t, f, first, short-5) })
	s.answers("continued", [][]int{first}, []event{rest})
	got, _ := metrics(t, f)
	s["busy"] = fmt.Sprint(got["n_busy_slots_per_decode"])
}

func (s seenOutside) stream(t *testing.T, f fixture, question []int) {
	var all []event
	s.counted(t, f, "stream", []string{"prompt_tokens_total", "tokens_predicted_total"}, func() {
		all = events(t, post(t, f, body(question, short, true)).Body)
	})
	var shape []string
	whole := event{}
	for _, e := range all {
		shape = append(shape, fmt.Sprintf("%d:%d:%v", e.Predicted, len(e.Tokens), e.Stop))
		whole.Tokens = append(whole.Tokens, e.Tokens...)
		whole.Content += e.Content
		whole.Predicted, whole.Timings = e.Predicted, e.Timings
	}
	s["stream events"] = strings.Join(shape, " ")
	s.answers("stream", [][]int{question}, []event{whole})
}

// early says whether the first event of a long stream arrives while the answer is
// still being written. The rest is not wanted, so it goes away and waits for the
// server to have ended the request.
func (s seenOutside) early(t *testing.T, f fixture, state string) {
	response := post(t, f, body([]int{7}, 1000, true))
	if _, err := bufio.NewReader(response.Body).ReadString('\n'); err != nil {
		t.Error(err)
	}
	s["event before the end"] = fmt.Sprint(marked(state))
	response.Body.Close()
	for deadline := time.Now().Add(time.Minute); marked(state); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the request was never ended")
		}
	}
}

// together asks all questions at once.
func (s seenOutside) together(t *testing.T, f fixture, phase string, asked [][]int) {
	var answers []event
	grew := s.counted(t, f, phase, counterNames, func() { answers = askAll(t, f, asked, short) })
	s.answers(phase, asked, answers)
	// How many calls and push-outs there are depends on who arrived when.
	pushed, lost := grew["kv_preemptions_total"], grew["kv_preempted_tokens_total"]
	_, longest := total(asked)
	// A request writes at most one token in a call.
	s[phase+" enough calls"] = fmt.Sprint(grew["n_decode_total"] >= len(answers[0].Tokens))
	s[phase+" combined"] = fmt.Sprint(grew["n_decode_total"] < grew["tokens_predicted_total"]/2)
	if s[phase+" kv_preemptions_total"] != "missing" {
		s[phase+" kv_preemptions_total"] = fmt.Sprint(pushed > 0)
	}
	s[phase+" kv_preempted_tokens_total"] = fmt.Sprint(lost > pushed*longest)
	s[phase+" n_decode_total"] = "see combined"
	if phase == "little memory" {
		delete(s, phase+" changed at")
	}
}

// look does everything to two servers that share a state folder.
func look(t *testing.T, lie string, limit int, afterKill bool) seenOutside {
	t.Helper()
	s := seenOutside{}
	state := t.TempDir()
	if afterKill {
		if err := setMark(state, true); err != nil {
			t.Fatal(err)
		}
	}
	asked := questions(6, 5)
	first := serveHeld(t, Options{Lie: lie, State: state, Limit: limit})
	response, err := http.Get(first.url + "/health")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	s["health"] = response.Status
	s["log"] = first.log.String()
	_, s["first start mark"] = metrics(t, first)
	s.alone(t, first, asked)
	s.stream(t, first, asked[1])
	s.early(t, first, state)
	s.together(t, first, "together", asked)

	second := serveHeld(t, Options{Lie: lie, State: state, Memory: 100, Limit: limit})
	_, s["second start mark"] = metrics(t, second)
	s.together(t, second, "little memory", asked)
	return s
}

func differences(honest, other seenOutside) []string {
	var keys []string
	for key := range maps.Keys(honest) {
		if honest[key] != other[key] {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}
