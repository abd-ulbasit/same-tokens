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

// wrongInStreamAt is before every cut the tool and its tests use.
const wrongInStreamAt = 8

// Lies gives the names a server can be started with, "none" among them.
func Lies() []string { return slices.Sorted(maps.Keys(lies)) }

var lies = map[string]func(s *server){
	"none": func(*server) {},

	// One wrong token, in one answer of those written beside others.
	"wrong-first":  func(s *server) { wrongInCompany(s, func(int) int { return 1 }, nil) },
	"wrong-middle": func(s *server) { wrongInCompany(s, middle, nil) },
	"wrong-last":   func(s *server) { wrongInCompany(s, func(n int) int { return n }, nil) },
	// The same token again, but only from the second time on that the question is
	// asked beside others, and only once.
	"wrong-second-time": wrongSecondTime,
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

	// One wrong token in each streamed answer. A tool streams what it is going to
	// kill, and asks for the rest of it without a stream.
	"wrong-in-stream": func(s *server) {
		s.core.write = func(_ *core, r *request) int {
			if r.stream && len(r.answer())+1 == wrongInStreamAt {
				return wrong(next(r.tokens))
			}
			return next(r.tokens)
		}
	},
	// Every second call goes uncounted while it carries on from part of an answer.
	"beside-continued": func(s *server) {
		calls := 0
		s.core.called = func(c *core) {
			if slices.ContainsFunc(c.running, continues) {
				if calls++; calls%2 == 0 {
					c.calls--
				}
			}
		}
	},
	// The start mark changes once, half way through answers written side by
	// side. The counters go on.
	"restarts-midway": func(s *server) {
		done := false
		s.core.called = func(c *core) {
			if !done && len(c.running) > 1 && len(c.running[0].answer()) >= middle(c.running[0].want) {
				done, s.start = true, fmt.Sprint(s.starts+1000)
			}
		}
	},

	// Not a lie: llama.cpp can be ready before its log says the settings. Every
	// row must count.
	"late-log": func(s *server) { s.core.lateLog = 300 * time.Millisecond },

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

	// After a kill in the middle of an answer it gives the killed server's mark.
	"same-start-mark": func(s *server) {
		mark, err := repeatStartMark(s.options.State, s.start, s.afterKill)
		if err != nil {
			panic(fmt.Sprintf("fake server: %v", err))
		}
		s.start = mark
	},
	"short": func(s *server) { s.core.length = func(n int) int { return max(1, n-1) } },
	"long":  func(s *server) { s.core.length = func(n int) int { return n + 1 } },
	"uses-cache": func(s *server) {
		s.core.accept = func(s *server, r *request) {
			r.cached = 1
			s.submit(r)
		}
		// llama.cpp's count of tokens read leaves out those from the cache.
		s.core.ended = func(c *core, r *request) { c.read -= r.cached }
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
		// All tokens in one event, then the final one. One by one, a kill could
		// still land between them.
		s.core.events = func(send func(reply)) func(reply) {
			var all reply
			return func(e reply) {
				if e.Stop {
					send(all)
					send(e)
					return
				}
				all.Tokens = append(all.Tokens, e.Tokens...)
				all.Content += e.Content
				all.Predicted, all.Timings = e.Predicted, e.Timings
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
	// A call of 20 ms, and of 40 with one token per step. With the honest 2 ms a
	// busy machine's own delays were as big as the difference, and the price was
	// refused as too noisy.
	"half-speed": func(s *server) {
		if s.options.Limit == 1 {
			slower(s, 20)
		} else {
			slower(s, 10)
		}
	},
	// One start is slow: the third round of a speed run on a new state folder.
	"uneven-speed": func(s *server) {
		if s.starts == 3 {
			slower(s, 3)
		}
	},
}
