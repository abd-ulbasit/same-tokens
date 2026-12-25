// How a story of TestStories ends: what the reader got, what the router
// remembers and which engines it asked, held against the last state.
package rescue

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// finish compares the state the story ends in with what the router did, and
// lets the answer end so that nothing stays unseen.
//
// Two columns of the map are not compared. asked is how many tokens were known
// when a try began, and take looks at that in the request itself. wrote is the
// engines' own count, and the test plays the engines.
func (s *story) finish(end modelState) error {
	if s.read != linesOf(end.got) || len(s.engines) != end.tries {
		return fmt.Errorf("the reader has %s after %d requests, want %s after %d",
			short(s.read), len(s.engines), short(linesOf(end.got)), end.tries)
	}
	known := end.known
	if try := end.hears; try != 0 {
		dead := !end.lives(try)
		if dead { // its whole tokens are sent, and the router takes them all
			known += strings.TrimSuffix(end.way[try-1], "0")
		}
		if len(known) < answerLong {
			if !dead {
				if err := s.engines[try-1].Close(); err != nil {
					return err
				}
			}
			if err := s.left(try, len(known), false); err != nil {
				return err
			}
		}
	}
	gaveUp := false
	if len(known) < answerLong {
		d, said, err := s.next()
		want := fmt.Sprintf("gave up at position %d: ", promptLong+len(known))
		// After three tries the router gives up exactly when no token ever came:
		// then three broke off in a row. A token starts that count again, so then
		// it asks once more.
		mustGiveUp := end.tries == maxTries && known == ""
		switch {
		case err != nil:
			return err
		case said == "" && !mustGiveUp:
			if err := s.take(d, known); err != nil {
				return err
			}
			rest := "123"[len(known):] // the router reads no further than this
			if err := write(s.engines[len(s.engines)-1], linesOf(rest)); err != nil {
				return err
			}
			known = "123"
		case mustGiveUp && strings.HasPrefix(said, want):
			gaveUp = true
		case mustGiveUp:
			return fmt.Errorf("after %d tries and no token the router said %q and asked %q, want it to give up", end.tries, said, d.address)
		default:
			return fmt.Errorf("after %d tries, with %d tokens known, the router said %q, want it to ask again", end.tries, len(known), said)
		}
	}
	return s.ended(known, gaveUp)
}

// ended reads the answer to its end: it must hold the lines of known and no
// more, and be cut exactly when the router gave up.
func (s *story) ended(known string, gaveUp bool) error {
	for open := true; open; {
		var line string
		select {
		case line, open = <-s.lines:
			s.read += line
		case said := <-s.logs: // nothing is left to do but to end the answer
			return fmt.Errorf("the router said %q, the reader has %s, want %s", said, short(s.read), short(linesOf(known)))
		case <-time.After(hang):
			return fmt.Errorf("the answer did not end in %v, the reader has %s, want %s", hang, short(s.read), short(linesOf(known)))
		}
	}
	if s.read != linesOf(known) || s.status != http.StatusOK || s.conditions != "same" || (s.broken != nil) != gaveUp {
		return fmt.Errorf("the answer ended with status %d, conditions %q, error %v, lines %s\nwant 200, \"same\", cut %v, lines %s",
			s.status, s.conditions, s.broken, short(s.read), gaveUp, short(linesOf(known)))
	}
	select {
	case <-s.done:
	case <-time.After(hang):
		return fmt.Errorf("the router did not return in %v", hang)
	}
	select {
	case d := <-s.dials:
		s.conns = append(s.conns, d.conn)
		return fmt.Errorf("the router dialled %s once more", d.address)
	case said := <-s.logs:
		return fmt.Errorf("the router said one thing more: %q", said)
	default:
		return nil
	}
}
