package fake

// The lies. Each is a few lines that change one habit of the honest server, or a
// number it started with.

import (
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

// Lies gives the names a server can be started with, "none" among them.
func Lies() []string { return slices.Sorted(maps.Keys(lies)) }

var lies = map[string]func(s *server){
	"none": func(*server) {},

	// One wrong token, in one answer of those written beside others.
	"wrong-first":  func(s *server) { wrongInCompany(s, func(int) int { return 1 }, nil) },
	"wrong-middle": func(s *server) { wrongInCompany(s, middle, nil) },
	"wrong-last":   func(s *server) { wrongInCompany(s, func(n int) int { return n }, nil) },
	// The same as wrong-middle, but the text is that of the right token.
	"same-text": func(s *server) {
		wrongInCompany(s, middle, func(r *request, right int) { r.textAt, r.textOf = len(r.answer())+1, right })
	},
	// The right token with the text of another.
	"other-text": func(s *server) {
		inCompany(s, middle, func(r *request, token int) int {
			r.textAt, r.textOf = len(r.answer())+1, wrong(token)
			return token
		})
	},
	// The first token of the second start, which nothing was killed before.
	"wrong-again": func(s *server) {
		if s.starts == 2 && !s.afterKill {
			wrongOnce(s, func(*request) bool { return true })
		}
	},
	// The first token a request writes after it was pushed out.
	"wrong-after-push": func(s *server) {
		wrongOnce(s, func(r *request) bool { return r.pushes > 0 })
	},
	// The start of every answer that carries on from part of one.
	"forgets-position": wrongContinuations,
	"wrong-after-restart": func(s *server) {
		if s.afterKill {
			wrongContinuations(s)
		}
	},

	"never-combines": func(s *server) { s.core.slots = 1 },
	"claims-busy": func(s *server) {
		s.core.slots = 1
		s.core.report = changeMetric("n_busy_slots_per_decode", func(float64) float64 { return float64(s.options.Slots) })
	},
	// Half the calls go uncounted, so that fewer are counted than tokens written.
	"beside-alone": func(s *server) {
		s.core.report = changeMetric("n_decode_total", func(n float64) float64 { return math.Floor(n / 2) })
	},

	"splits-after-count": func(s *server) { s.core.logged = changeLog("n_ubatch ", "llama_context: n_ubatch              = 1") },
	"no-shared-memory": func(s *server) {
		s.core.logged = func(lines []string) []string {
			lines = changeLog("kv_unified ", "llama_context: kv_unified            = false")(lines)
			for i := range lines { // and then every slot has a stream of its own
				lines[i] = strings.Replace(lines[i], "/1 seqs", fmt.Sprintf("/%d seqs", s.options.Slots), 1)
			}
			return lines
		}
	},
	"no-settings": func(s *server) {
		s.core.logged = func(lines []string) []string {
			return slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "llama_") })
		}
	},

	"never-pushes":   func(s *server) { s.core.memory = math.MaxInt / 2 },
	"pushes-nothing": func(s *server) { s.core.lose = func(*request) int { return 0 } },
	// It counts as if only the question had been in memory.
	"pushes-before-answer": func(s *server) { s.core.lose = func(r *request) int { return r.question } },
	// Each request with company is pushed out once, half way through its answer.
	"pushes-when-together": func(s *server) {
		s.core.called = func(c *core) {
			company := len(c.running) > 1
			for _, r := range c.running {
				if company && r.pushes == 0 && r.inMemory > 0 && len(r.answer()) == middle(r.want) {
					c.pushOut(r)
				}
			}
		}
	},

	"same-start-mark": func(s *server) { s.start = "1" },
	"short":           func(s *server) { s.core.length = func(n int) int { return max(1, n-1) } },
	"long":            func(s *server) { s.core.length = func(n int) int { return n + 1 } },
	"uses-cache": func(s *server) {
		s.core.accept = func(s *server, r *request) {
			r.cached = 1
			s.submit(r)
		}
	},
	"drafts": func(s *server) { s.core.called = func(c *core) { c.drafts++ } },
	"no-counter": func(s *server) {
		s.core.report = func(all []metric) []metric {
			return slices.DeleteFunc(all, func(m metric) bool { return m.name == "kv_preemptions_total" })
		}
	},
	// Every reading of the counters is far below the one before.
	"resets-counters": func(s *server) {
		readings := 0
		s.core.report = func(all []metric) []metric {
			readings++
			for i := range all {
				if all[i].kind == "counter" {
					all[i].value += float64(1_000_000 * (1000 - readings))
				}
			}
			return all
		}
	},
	// Someone else's request is counted with each answer.
	"other-traffic": func(s *server) {
		s.core.ended = func(c *core, _ *request) {
			c.calls, c.busy, c.read, c.written = c.calls+5, c.busy+5, c.read+5, c.written+5
		}
	},
	// Another request runs beside each stream. A tool kills the server that
	// streamed, and its counters go with it.
	"traffic-in-first-half": func(s *server) {
		s.core.accept = func(s *server, r *request) {
			if r.stream {
				s.submit(newRequest([]int{1}, r.want))
			}
			s.submit(r)
		}
	},

	"loses-stream-token": func(s *server) {
		s.core.events = func(send func(reply)) func(reply) {
			return func(e reply) {
				if e.Predicted == 2 && !e.Stop {
					e.Tokens, e.Content = []int{}, ""
				}
				send(e)
			}
		}
	},
	"all-at-once": func(s *server) {
		s.core.events = func(send func(reply)) func(reply) {
			var held []reply
			return func(e reply) {
				if held = append(held, e); e.Stop {
					for _, h := range held {
						send(h)
					}
				}
			}
		}
	},
	// The process ends by itself in the third event of a stream.
	"dies-early": func(s *server) {
		s.core.events = func(send func(reply)) func(reply) {
			return func(e reply) {
				if e.Predicted == 3 {
					os.Exit(3)
				}
				send(e)
			}
		}
	},
	// Nothing here: only a process can outlive a kill. See cmd/fakeserver.
	"survives": func(*server) {},

	"hangs-at-start":  func(s *server) { s.core.health = 503 },
	"hangs-in-answer": func(s *server) { s.core.accept = func(*server, *request) {} },
	"half-speed": func(s *server) {
		if s.options.Limit == 1 {
			slower(s, 2)
		}
	},
	// One start is slow: the third round of a speed run on a new state folder.
	"uneven-speed": func(s *server) {
		if s.starts == 3 {
			slower(s, 3)
		}
	},
}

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

// wrongContinuations changes the first token after a prompt that ends in part of
// an answer. The server knows one by its last token: it is what the rule gives.
func wrongContinuations(s *server) {
	s.core.write = func(_ *core, r *request) int {
		token, n := next(r.tokens), len(r.tokens)
		if len(r.answer()) == 0 && n > 1 && r.tokens[n-1] == next(r.tokens[:n-1]) {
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
