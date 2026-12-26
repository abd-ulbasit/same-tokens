package fake

// What several lies of the fake engine are made of.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// halfWay is the position, from 1, in the middle of an answer of n tokens.
func halfWay(n int) int { return middle(n) }

// changeChoice changes what is written, token or fingerprint, where when says.
func changeChoice(s *engineServer, when func(l *engineLine, r *engineRequest) bool,
	change func(token int, print string, r *engineRequest) (int, string)) {
	honest := s.line.choose
	s.line.choose = func(l *engineLine, r *engineRequest, rows int) (int, string) {
		token, print := honest(l, r, rows)
		if !when(l, r) {
			return token, print
		}
		return change(token, print, r)
	}
}

// otherToken is another token, and so other scores: an honest difference.
func otherToken(token int, _ string, r *engineRequest) (int, string) {
	return wrong(token), scores(r.known, "wrong")
}

// engineInCompany changes one position of one answer written beside others.
func engineInCompany(s *engineServer, at func(length int) int,
	change func(token int, print string, r *engineRequest) (int, string)) {
	var chosen []int
	changeChoice(s, func(l *engineLine, r *engineRequest) bool {
		question := r.known[:r.question]
		if len(r.known)-r.question+1 != at(r.want-r.question) || !l.company ||
			chosen != nil && !slices.Equal(chosen, question) {
			return false
		}
		chosen = slices.Clone(question)
		return true
	}, change)
}

func engineWrongInCompany(s *engineServer, at func(length int) int) {
	engineInCompany(s, at, otherToken)
}

// engineSecondTime is wrong the second time a question is half way with company.
// Every run of the tool has a new engine, so the question and the count are kept
// in the state folder.
func engineSecondTime(s *engineServer) {
	path := filepath.Join(s.options.State, "second-time")
	changeChoice(s, func(l *engineLine, r *engineRequest) bool {
		if len(r.known)-r.question+1 != halfWay(r.want-r.question) || !l.company {
			return false
		}
		question := fmt.Sprint(r.known[:r.question])
		kept, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			err = os.WriteFile(path, []byte(question), 0o600)
		case err == nil && string(kept) == question:
			// The third time finds it emptied: one wrong answer in all.
			if err = os.WriteFile(path, nil, 0o600); err == nil {
				return true
			}
		}
		if err != nil {
			panic(fmt.Sprintf("fake engine: %v", err))
		}
		return false
	}, otherToken)
}

// engineWrongOnce writes one wrong token in the life of the engine.
func engineWrongOnce(s *engineServer, when func(*engineRequest) bool) {
	done := false
	changeChoice(s, func(_ *engineLine, r *engineRequest) bool {
		if done || !when(r) {
			return false
		}
		done = true
		return true
	}, otherToken)
}

func engineWrongInFirstHalf(s *engineServer) {
	continued := false // the first question of this start
	changeChoice(s, func(_ *engineLine, r *engineRequest) bool {
		if r.id == 1 {
			continued = engineContinues(r)
		}
		return continued && r.id == 2 && !engineContinues(r) && len(r.known)-r.question+1 == wrongInStreamAt
	}, otherToken)
}

// engineWrongContinuations changes the first token after part of an answer.
func engineWrongContinuations(s *engineServer) {
	changeChoice(s, func(_ *engineLine, r *engineRequest) bool {
		return len(r.known) == r.question && engineContinues(r)
	}, otherToken)
}

// otherMark changes the mark of one line, in the answer to the first request.
func otherMark(s *engineServer) {
	s.line.events = func(r *engineRequest, send func(...wire.Token)) func(wire.Token) {
		return func(t wire.Token) {
			if r.id == 1 && t.Position == r.question+1 {
				t.Engine = "FAKEOTHERMARK000"
			}
			send(t)
		}
	}
}

func changeLines(s *engineServer, change func(*wire.Token)) {
	s.line.events = func(_ *engineRequest, send func(...wire.Token)) func(wire.Token) {
		return func(t wire.Token) {
			change(&t)
			send(t)
		}
	}
}

// changeState changes what /state says, not what is counted.
func changeState(s *engineServer, change func(*wire.State)) {
	s.line.report = func(t wire.State) []byte {
		change(&t)
		return stateText(t)
	}
}

// keepsSecretly does not count the first block of the first request that is
// alone and fills one, as if it had been kept from somebody else.
func keepsSecretly(s *engineServer) {
	var chosen *engineRequest
	s.line.count = func(l *engineLine, r *engineRequest, position int) int {
		if chosen == nil && len(l.line) == 1 && r.want-1 >= blockSize {
			chosen = r
		}
		if r == chosen && position < blockSize && position >= r.calculated {
			return 0
		}
		return 1
	}
}

// countAgain says which rows calculated a second time are still counted.
func countAgain(s *engineServer, counted func(r *engineRequest, position int) bool) {
	s.line.count = func(_ *engineLine, r *engineRequest, position int) int {
		if position < r.calculated && !counted(r, position) {
			return 0
		}
		return 1
	}
}

func engineSlower(s *engineServer, times int) {
	s.line.cost = func(d time.Duration) time.Duration { return d * time.Duration(times) }
}
