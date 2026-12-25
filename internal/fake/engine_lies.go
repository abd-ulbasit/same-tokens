package fake

// The lies of the fake engine, each one habit changed. The new ones are the
// table "Planted mistakes" of docs/milestones/5-interfaces.md. Of the old ones,
// these make no sense for our engine and are refused:
//   - same-text, other-text: our lines have no text.
//   - traffic-in-first-half: an engine that is killed takes its counts with it,
//     so another request beside a first half would leave no trace at all.
//   - late-log, splits-after-count, no-shared-memory: about llama.cpp's log, and
//     the engine's log says no setting.
//   - claims-busy, uses-cache, drafts: about numbers that /state does not have.
//     A block that was kept and not said is keeps-secretly.
//
// And same-beginning of the table is not here: what a question begins with is in
// the question file, which no server can change.

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// EngineLies gives the names a fake engine can be started with.
func EngineLies() []string { return slices.Sorted(maps.Keys(engineLies)) }

var engineLies = map[string]func(s *engineServer){
	"none": func(*engineServer) {},

	"other-score": func(s *engineServer) {
		engineInCompany(s, halfWay, func(token int, _ string, r *engineRequest) (int, string) {
			return token, scores(r.known, "other")
		})
	},
	"same-scores": func(s *engineServer) {
		engineInCompany(s, halfWay, func(token int, print string, _ *engineRequest) (int, string) {
			return wrong(token), print
		})
	},
	"no-scores":   func(s *engineServer) { changeLines(s, func(t *wire.Token) { t.Fingerprint = "" }) },
	"short-score": func(s *engineServer) { changeLines(s, func(t *wire.Token) { t.Fingerprint = t.Fingerprint[:15] }) },
	// The second line of the first answer says another mark.
	"other-mark":     otherMark,
	"keeps-secretly": keepsSecretly,
	"works-twice": func(s *engineServer) {
		done := false
		s.line.count = func(*engineLine, *engineRequest, int) int {
			if done {
				return 1
			}
			done = true
			return 2
		}
	},
	"asked-too-often": func(s *engineServer) {
		s.line.ended = func(l *engineLine, _ *engineRequest) { l.said.Questions++ }
	},
	// The fast path under the name of the safe one.
	"says-safe": func(s *engineServer) { s.line.fast = true },

	"wrong-first":       func(s *engineServer) { engineWrongInCompany(s, func(int) int { return 1 }) },
	"wrong-middle":      func(s *engineServer) { engineWrongInCompany(s, halfWay) },
	"wrong-last":        func(s *engineServer) { engineWrongInCompany(s, func(n int) int { return n }) },
	"wrong-second-time": engineSecondTime,
	"wrong-again": func(s *engineServer) {
		if s.starts == 2 && !s.afterKill {
			engineWrongOnce(s, func(*engineRequest) bool { return true })
		}
	},
	"wrong-after-push": func(s *engineServer) {
		engineWrongOnce(s, func(r *engineRequest) bool { return r.pushes > 0 })
	},
	"forgets-position": engineWrongContinuations,
	"wrong-after-restart": func(s *engineServer) {
		if s.afterKill {
			engineWrongContinuations(s)
		}
	},
	// One wrong token in a first half. The engine only streams, but after a kill
	// its first question continues an answer and its second, the one to be
	// killed, does not. The engine of the very first kill cannot tell.
	"wrong-in-stream": engineWrongInFirstHalf,
	// Every second step goes uncounted while it carries on from part of an answer.
	"beside-continued": func(s *engineServer) {
		steps := 0
		s.line.called = func(l *engineLine) {
			if slices.ContainsFunc(l.line, engineContinues) {
				if steps++; steps%2 == 0 {
					l.said.Steps--
				}
			}
		}
	},
	// Only /state changes its mark: the lines keep the one of the start.
	"restarts-midway": func(s *engineServer) {
		changed := false
		s.line.called = func(l *engineLine) {
			changed = changed || l.running > 1 &&
				len(l.line[0].known)-l.line[0].question >= halfWay(l.line[0].want-l.line[0].question)
		}
		changeState(s, func(state *wire.State) {
			if changed {
				state.Engine = "FAKERESTARTED000"
			}
		})
	},
	"never-combines": func(s *engineServer) { s.line.together = 1 },
	"beside-alone":   func(s *engineServer) { changeState(s, func(t *wire.State) { t.Steps /= 2 }) },
	"no-settings": func(s *engineServer) {
		s.line.said.Conditions = "model=fake"
	},
	"never-pushes": func(s *engineServer) { s.line.allocate(1 << 14) },
	// Rows calculated again after a push-out are not counted.
	"pushes-nothing": func(s *engineServer) { countAgain(s, func(*engineRequest, int) bool { return false }) },
	// Only those of the question are, as if no answer had been in memory.
	"pushes-before-answer": func(s *engineServer) {
		countAgain(s, func(r *engineRequest, position int) bool { return position < r.question })
	},
	"pushes-when-together": func(s *engineServer) {
		s.line.called = func(l *engineLine) {
			for _, r := range l.line[:l.running] {
				if l.running > 1 && r.pushes == 0 && len(r.held) > 0 &&
					len(r.known)-r.question == halfWay(r.want-r.question) {
					l.pushOut(r)
				}
			}
		}
	},
	"same-start-mark": func(s *engineServer) {
		mark, err := repeatStartMark(s.options.State, s.line.said.Engine, s.afterKill)
		if err != nil {
			panic(fmt.Sprintf("fake engine: %v", err))
		}
		s.line.said.Engine = mark
	},
	"short": func(s *engineServer) { s.line.length = func(n int) int { return max(1, n-1) } },
	"long":  func(s *engineServer) { s.line.length = func(n int) int { return n + 1 } },
	"no-counter": func(s *engineServer) {
		s.line.report = func(t wire.State) []byte {
			before, _, _ := bytes.Cut(stateText(t), []byte(`,"pushed":`)) // the last field
			return append(before, '}')
		}
	},
	"resets-counters": func(s *engineServer) {
		readings := 0
		changeState(s, func(t *wire.State) {
			readings++
			for _, n := range []*int{&t.Questions, &t.Read, &t.Written, &t.Steps, &t.Rows, &t.Pushed} {
				*n += 1_000_000 * (1000 - readings)
			}
		})
	},
	// Someone else's request of 5 tokens and 5 more is counted with each answer.
	"other-traffic": func(s *engineServer) {
		s.line.ended = func(l *engineLine, _ *engineRequest) {
			l.said.Questions++
			l.said.Read, l.said.Written, l.said.Steps, l.said.Rows =
				l.said.Read+5, l.said.Written+5, l.said.Steps+5, l.said.Rows+9
		}
	},
	"loses-stream-token": func(s *engineServer) {
		s.line.events = func(r *engineRequest, send func(...wire.Token)) func(wire.Token) {
			return func(t wire.Token) {
				if t.Position != r.question+1 {
					send(t)
				}
			}
		}
	},
	"all-at-once": func(s *engineServer) {
		s.line.events = func(r *engineRequest, send func(...wire.Token)) func(wire.Token) {
			var all []wire.Token
			return func(t wire.Token) {
				if all = append(all, t); t.Position == r.want-1 {
					send(all...)
				}
			}
		}
	},
	"dies-early": func(s *engineServer) {
		s.line.events = func(r *engineRequest, send func(...wire.Token)) func(wire.Token) {
			return func(t wire.Token) {
				if t.Position == r.question+2 {
					os.Exit(3)
				}
				send(t)
			}
		}
	},
	// Nothing here: only a process can outlive a kill. See cmd/fakeserver.
	"survives":        func(*engineServer) {},
	"hangs-at-start":  func(s *engineServer) { s.line.health = 503 },
	"hangs-in-answer": func(s *engineServer) { s.line.accept = func(*engineServer, *engineRequest) {} },
	// Twice as long a step on the safe path as on the fast one: a price of 2.
	"half-speed": func(s *engineServer) {
		if s.options.BreakRule1 {
			engineSlower(s, 10)
		} else {
			engineSlower(s, 20)
		}
	},
	"uneven-speed": func(s *engineServer) {
		if s.starts == 3 {
			engineSlower(s, 3)
		}
	},
}

func engineContinues(r *engineRequest) bool {
	n := r.question
	return n > 1 && r.known[n-1] == next(r.known[:n-1])
}
