// One story of TestStories: the steps of the model as they are made on the
// router, and the comparison at the end.
package rescue

import (
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const (
	answerLong = 3  // tokens, as in the model
	promptLong = 3  // tokens before the answer
	halfLine   = 20 // bytes of a line, for one that is cut off
)

// lineOf is the line of the model's token, the digit of its position in the answer.
func lineOf(token byte) string { return line(promptLong + int(token-'1')) }

func linesOf(tokens string) string {
	var all strings.Builder
	for _, token := range []byte(tokens) {
		all.WriteString(lineOf(token))
	}
	return all.String()
}

// story is one play: a world, and what the test has seen and done in it.
type story struct {
	*world
	question wire.Question
	engines  []net.Conn // of each try the test has taken
	read     string     // what the reader got so far
}

// next is what the router does next: it dials an engine or it says something.
func (s *story) next() (d dialled, said string, err error) {
	select {
	case d = <-s.dials:
		s.conns = append(s.conns, d.conn)
	case said = <-s.logs:
	case <-time.After(hang): // reached only when the router is wrong
		err = fmt.Errorf("nothing from the router for %v: no request and no log line", hang)
	}
	return d, said, err
}

// ask is the model's ask: the router must send the question with the tokens
// known, to the engine whose turn it is.
func (s *story) ask(known string) error {
	d, said, err := s.next()
	if err != nil || said != "" {
		return fmt.Errorf("want the request of try %d, the router said %q: %v", len(s.engines)+1, said, err)
	}
	return s.take(d, known)
}

func (s *story) take(d dialled, known string) error {
	want := storyEngines[len(s.engines)%len(storyEngines)]
	// The model knows nothing of the look at the state before a rest.
	if len(s.engines) > 0 {
		r, err := request(d.conn)
		if err != nil || r.Method != http.MethodGet || r.URL.Path != "/state" || d.address != want {
			return fmt.Errorf("want GET /state at %s, got %v at %s: %v", want, r, d.address, err)
		}
		state := `{"engine":"MARK","conditions":"same","broken":"","waiting":0,"questions":0,"read":0,"written":0,"steps":0,"rows":0,"pushed":0}`
		if _, err := fmt.Fprintf(d.conn, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: %d\r\n\r\n%s", len(state), state); err != nil {
			return err
		}
		if d, err = s.dialled(); err != nil {
			return err
		}
	}
	r, err := request(d.conn)
	if err != nil || r.Method != http.MethodPost || r.URL.Path != "/answer" || d.address != want {
		return fmt.Errorf("want POST /answer at %s, got %v at %s: %v", want, r, d.address, err)
	}
	got, err := wire.ReadQuestion(r.Body)
	asked := s.question
	asked.Tokens = slices.Clone(asked.Tokens)
	for _, token := range []byte(known) {
		asked.Tokens = append(asked.Tokens, promptLong+int(token-'1')+100) // as line writes it
	}
	asked.Length -= len(known)
	if err != nil || !slices.Equal(got.Tokens, asked.Tokens) || got.Length != asked.Length ||
		got.Temperature != asked.Temperature || got.Seed != asked.Seed {
		return fmt.Errorf("%s was asked %+v, want %+v: %v", want, got, asked, err)
	}
	s.engines = append(s.engines, d.conn)
	_, err = fmt.Fprint(d.conn, "HTTP/1.1 200 OK\r\nEngine-Conditions: same\r\nConnection: close\r\nTransfer-Encoding: chunked\r\n\r\n")
	return err
}

func (s *story) dialled() (dialled, error) {
	d, said, err := s.next()
	if err == nil && said != "" {
		err = fmt.Errorf("want a request, the router said %q", said)
	}
	return d, err
}

// left waits until the router says that it left the engine of try, knowing so
// many tokens of the answer. With quiet the reader has all it may have, and a
// line that reaches it meanwhile is one too many.
func (s *story) left(try, known int, quiet bool) error {
	lines := s.lines
	if !quiet {
		lines = nil
	}
	want := fmt.Sprintf("left engine %s at position %d: ", storyEngines[try-1], promptLong+known)
	for {
		select {
		case said := <-s.logs:
			if !strings.HasPrefix(said, want) {
				return fmt.Errorf("the router said %q, want %q", said, want)
			}
			return nil
		case line, open := <-lines:
			if open {
				return fmt.Errorf("the reader got a line too many: %s", short(line))
			}
			lines = nil // it gave up: the log says so first
		case <-time.After(hang):
			return fmt.Errorf("the router did not leave %s within %v", storyEngines[try-1], hang)
		}
	}
}

// hear lets one line in and compares all the reader has with the model's got.
// While the engine lives the router has no reason to say anything.
func (s *story) hear(got string, alive bool) error {
	logs := s.logs
	if !alive {
		logs = nil // it leaves a dead engine when it gets there, not when the test does
	}
	select {
	case said := <-logs:
		return fmt.Errorf("want a line for the reader, the router said %q", said)
	case line, open := <-s.lines:
		if !open {
			return fmt.Errorf("the answer ended (%v), the reader has %s, want %s", s.broken, short(s.read), short(linesOf(got)))
		}
		s.read += line
	case <-time.After(hang):
		return fmt.Errorf("no line reached the reader in %v, it has %s, want %s", hang, short(s.read), short(linesOf(got)))
	}
	if s.read != linesOf(got) {
		return fmt.Errorf("the reader has %s, want %s", short(s.read), short(linesOf(got)))
	}
	return nil
}

// play takes one step of the model, from the state before to the state after.
func (s *story) play(a arrow, before, after modelState) error {
	switch a.what {
	case "ask":
		return s.ask(after.known)
	case "write":
		// The engine that is heard sends its token with hear or kill, or the
		// router would have it too early. One given up sends it now, and the
		// router has closed that connection: the error is expected.
		if way := after.way[a.try-1]; a.try != before.hears && way != "" {
			_ = write(s.engines[a.try-1], lineOf(way[len(way)-1]))
		}
	case "hear":
		if before.lives(a.try) { // a dead engine has sent all it had
			if err := write(s.engines[a.try-1], lineOf(before.way[a.try-1][0])); err != nil {
				return fmt.Errorf("the router closed the connection it should read: %w", err)
			}
		}
		return s.hear(after.got, before.lives(a.try))
	case "kill":
		way := before.way[a.try-1]
		text := linesOf(way[:a.n])
		if a.half {
			text += lineOf(way[a.n])[:halfLine]
		}
		if text != "" {
			if err := write(s.engines[a.try-1], text); err != nil {
				return fmt.Errorf("the router closed the connection it should read: %w", err)
			}
		}
		return s.engines[a.try-1].Close()
	case "leave":
		return s.leave(a, before)
	}
	return nil
}

// leave makes the router leave the engine it reads from, if the engine lives,
// and waits until it has: only then is an old engine's token surely too late.
func (s *story) leave(a arrow, before modelState) error {
	try := before.hears
	if before.lives(try) {
		next := promptLong + len(before.known)
		if a.wrongLine {
			if err := write(s.engines[try-1], line(next+1)); err != nil {
				return err
			}
		} else {
			if err := write(s.engines[try-1], line(next)[:halfLine]); err != nil {
				return err
			}
			if err := s.engines[try-1].Close(); err != nil {
				return err
			}
		}
	}
	return s.left(try, len(before.known), true)
}

// finish compares the state the story ends in with what the router did, and
// lets the answer end so that nothing stays unseen.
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
		switch {
		case err != nil:
			return err
		case said == "":
			if err := s.take(d, known); err != nil {
				return err
			}
			rest := "123"[len(known):] // the router reads no further than this
			if err := write(s.engines[len(s.engines)-1], linesOf(rest)); err != nil {
				return err
			}
			known = "123"
		case end.tries < answerLong || !strings.HasPrefix(said, want):
			return fmt.Errorf("after %d tries the router said %q, want it to ask again", end.tries, said)
		default:
			gaveUp = true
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
