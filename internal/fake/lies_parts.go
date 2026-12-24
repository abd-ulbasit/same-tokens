package fake

// What several lies in lies.go are made of.

import (
	"slices"
	"strings"
	"time"
)

func wrong(token int) int { return (token + 1) % vocabulary }

func middle(n int) int { return max(1, n/2) }

// inCompany changes what is written at one position of one answer: that of the
// first request to get there beside others, and of the same question after that,
// so that two runs on one server each have one.
func inCompany(s *server, at func(length int) int, change func(r *request, token int) int) {
	var chosen []int
	s.core.write = func(c *core, r *request) int {
		token := next(r.tokens)
		question := r.tokens[:r.question]
		if len(r.answer())+1 != at(r.want) || len(c.running) < 2 ||
			chosen != nil && !slices.Equal(chosen, question) {
			return token
		}
		chosen = slices.Clone(question)
		return change(r, token)
	}
}

// wrongInCompany writes a wrong token there. also, when given, sees the right one.
func wrongInCompany(s *server, at func(length int) int, also func(r *request, right int)) {
	inCompany(s, at, func(r *request, token int) int {
		if also != nil {
			also(r, token)
		}
		return wrong(token)
	})
}

// wrongSecondTime writes a wrong token in the middle of one answer, the second
// time its question gets there beside others. A tool's two "together" runs go to
// one server, so the count can live in the process and not in the state folder.
func wrongSecondTime(s *server) {
	var chosen []int
	times := 0
	s.core.write = func(c *core, r *request) int {
		token := next(r.tokens)
		if len(r.answer())+1 != middle(r.want) || len(c.running) < 2 {
			return token
		}
		question := r.tokens[:r.question]
		if chosen == nil {
			chosen = slices.Clone(question)
		}
		if !slices.Equal(chosen, question) {
			return token
		}
		if times++; times == 2 {
			return wrong(token)
		}
		return token
	}
}

// wrongOnce writes one wrong token in the life of the server.
func wrongOnce(s *server, when func(*request) bool) {
	done := false
	s.core.write = func(_ *core, r *request) int {
		if done || !when(r) {
			return next(r.tokens)
		}
		done = true
		return wrong(next(r.tokens))
	}
}

// continues says whether the prompt of r ends in part of an answer. The server
// knows one by its last token: it is what the rule gives.
func continues(r *request) bool {
	n := r.question
	return n > 1 && r.tokens[n-1] == next(r.tokens[:n-1])
}

// wrongContinuations changes the first token after such a prompt.
func wrongContinuations(s *server) {
	s.core.write = func(_ *core, r *request) int {
		token := next(r.tokens)
		if len(r.answer()) == 0 && continues(r) {
			return wrong(token)
		}
		return token
	}
}

func changeMetric(name string, to func(float64) float64) func([]metric) []metric {
	return func(all []metric) []metric {
		for i := range all {
			if all[i].name == name {
				all[i].value = to(all[i].value)
			}
		}
		return all
	}
}

// changeLog replaces the line that holds mark.
func changeLog(mark, with string) func([]string) []string {
	return func(lines []string) []string {
		for i := range lines {
			if strings.Contains(lines[i], mark) {
				lines[i] = with
			}
		}
		return lines
	}
}

func slower(s *server, times int) {
	s.core.cost = func(d time.Duration) time.Duration { return d * time.Duration(times) }
}
