package verdict

// A line of requests that shares blocks and pushes requests out, as
// docs/milestones/3.md describes it, written as plainly as it can be. It exists
// only for the test of the judge: it makes logs that are true and counts for
// itself what happened. It is not the engine, computes nothing and shares no
// code with the judge.

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

type simBlock struct {
	label  string // the tokens from 0 to its end; "" when it can never be shared
	users  int
	filled bool
}

type simRequest struct {
	question int // from 1
	known    []int
	asked    int // tokens of the question
	length   int
	held     []*simBlock
	next     int
	had      map[int]bool // positions it had a row at
	filled   map[int]bool // blocks it filled
	jumped   []bool       // blocks shared since its last part: true if it had filled it
}

type sim struct {
	size, together, rows int
	all, free            []*simBlock // free: the next to be taken first
	// For the false runs of the comparison: nobody joins a block that has a user.
	noTwo   bool
	line    []*simRequest
	running int
	log     [][][3]int
	// its own counts
	seen             Seen
	parts            int
	waits, cut, held int // met: waiting, a part cut by the row limit, a push-out of one that held blocks
}

// simToken is the model: the next token depends on all the tokens before it.
func simToken(tokens []int) int {
	sum := 0
	for _, t := range tokens {
		sum = (sum*31 + t + 1) % 1009
	}
	return sum % 5
}

func (s *sim) blocksFor(tokens int) int { return (tokens + s.size - 1) / s.size }

func (s *sim) stop(r *simRequest) {
	for i := len(r.held) - 1; i >= 0; i-- {
		b := r.held[i]
		if b.users--; b.users > 0 {
			continue
		}
		if !b.filled {
			b.label = ""
		}
		if b.label != "" {
			s.free = append(s.free, b)
		} else {
			s.free = slices.Insert(s.free, 0, b)
		}
	}
	r.held, r.next = nil, 0
}

func (s *sim) pushOut() *simRequest {
	s.running--
	r := s.line[s.running]
	s.seen.Pushed++
	if len(r.known) > r.asked {
		s.seen.PushedInAnswer++
	}
	if len(r.held) > 0 {
		s.held++
	}
	s.stop(r)
	r.jumped = nil
	return r
}

// place gets r a block for its next position. wait: somebody is filling it.
// self: r was pushed out to make room, and the step ends.
func (s *sim) place(r *simRequest) (wait, self bool) {
	for len(r.held)*s.size <= r.next {
		end, label := r.next+s.size, ""
		if end < len(r.known) {
			label = fmt.Sprint(r.known[:end])
		}
		at := slices.IndexFunc(s.all, func(b *simBlock) bool { return label != "" && b.label == label })
		if at >= 0 && s.noTwo && s.all[at].users > 0 {
			at, label = -1, "" // a second block with these tokens, which nobody can find
		}
		if at >= 0 {
			b := s.all[at]
			if !b.filled {
				s.waits++
				return true, false
			}
			if b.users == 0 {
				s.free = slices.DeleteFunc(s.free, func(f *simBlock) bool { return f == b })
			}
			b.users++
			r.jumped = append(r.jumped, r.filled[r.next/s.size])
			r.held, r.next = append(r.held, b), end
			continue
		}
		for len(s.free) == 0 {
			if s.pushOut() == r {
				return false, true
			}
		}
		b := s.free[0]
		s.free = s.free[1:]
		b.label, b.users, b.filled = label, 1, false
		r.held = append(r.held, b)
	}
	return false, false
}

// plan says which rows the next step calculates.
func (s *sim) plan() (parts [][3]int, who []*simRequest) {
	left := s.rows
	for i := 0; i < len(s.line) && i < s.together && left > 0; i++ {
		r := s.line[i]
		if i == s.running {
			if s.blocksFor(len(r.known)) > len(s.free) {
				break
			}
			s.running++
		}
		wait, self := s.place(r)
		if self {
			break
		}
		if wait {
			continue
		}
		most := min(len(r.held)*s.size, len(r.known)) - r.next
		rows := min(most, left)
		if rows < most {
			s.cut++
		}
		left -= rows
		parts, who = append(parts, [3]int{r.question, r.next, rows}), append(who, r)
	}
	return parts, who
}

// calculate does the planned rows and lets the finished requests go.
func (s *sim) calculate(parts [][3]int, who []*simRequest, answers []report.Answer) {
	read := 0
	for i, r := range who {
		for p := r.next; p < r.next+parts[i][2]; p++ {
			if r.had[p] {
				s.seen.Again++
			}
			r.had[p] = true
		}
		// What it jumped over shows in the log with this part.
		for _, found := range r.jumped {
			if found {
				s.seen.Found++
			} else {
				s.seen.Shared++
			}
		}
		r.jumped = nil
		r.next += parts[i][2]
		s.seen.Rows += parts[i][2]
		read += s.blocksFor(r.next)
		if r.next%s.size == 0 {
			r.held[len(r.held)-1].filled = true
			r.filled[r.next/s.size-1] = true
		}
		if r.next == len(r.known) {
			r.known = append(r.known, simToken(r.known))
			answers[r.question-1].Tokens = slices.Clone(r.known[r.asked:])
		}
		if len(r.known)-r.asked == r.length {
			s.stop(r)
			s.line = slices.DeleteFunc(s.line, func(other *simRequest) bool { return other == r })
			s.running--
		}
	}
	if read > len(s.all) {
		s.seen.Crowded++
	}
	s.log = append(s.log, parts)
	s.parts += len(parts)
	s.seen.Steps++
}

// simulate runs all questions together and gives the log as the engine would.
// s holds the settings; blocks must be enough for the longest question.
func (s *sim) simulate(asked Asked, blocks int) report.Run {
	for range blocks {
		b := &simBlock{}
		s.all, s.free = append(s.all, b), append(s.free, b)
	}
	answers := make([]report.Answer, len(asked.Questions))
	left := len(asked.Questions)
	for clock := 0; left > 0 || len(s.line) > 0; clock++ {
		for i, question := range asked.Questions {
			// In order of arrival, and of number for those that come together.
			if asked.Arrives[i] != clock {
				continue
			}
			left--
			answers[i].Fingerprints = make([]string, asked.Lengths[i])
			s.line = append(s.line, &simRequest{question: i + 1, known: slices.Clone(question),
				asked: len(question), length: asked.Lengths[i], had: map[int]bool{}, filled: map[int]bool{}})
		}
		if len(s.line) == 0 {
			s.log = append(s.log, nil)
			continue
		}
		parts, who := s.plan() // never without a row: the oldest always gets one
		s.calculate(parts, who, answers)
	}
	return report.Run{Together: s.together, Blocks: blocks, Steps: s.log, Answers: answers}
}

// simAsked makes questions that often begin alike, for blocks of one size.
func simAsked(random *rand.Rand, size int) Asked {
	asked := Asked{Positions: size}
	common := make([]int, 3*size+2)
	for i := range common {
		common[i] = random.IntN(5)
	}
	for range 2 + random.IntN(5) {
		question := slices.Clone(common[:1+random.IntN(len(common))])
		switch random.IntN(3) {
		case 0: // leaves the common beginning somewhere
			question = append(question[:random.IntN(len(question))], 5+random.IntN(3))
		case 1: // one early token is another
			question[random.IntN(min(len(question), size))] = 5
		}
		asked.Questions = append(asked.Questions, question)
		asked.Lengths = append(asked.Lengths, 1+random.IntN(2*size+3))
		asked.Arrives = append(asked.Arrives, random.IntN(12))
	}
	return asked
}
