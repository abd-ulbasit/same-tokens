// Package rescue is the router: it stands between a reader and the engines,
// passes on each line of an answer byte for byte, and remembers its token. When
// an engine breaks off, it asks another one an ordinary question: the question
// with every token passed on, and the length that is left. See "The router" in
// docs/milestones/4-interfaces.md.
// If it were wrong, a reader would get an answer with a token lost, doubled or
// changed, or a half answer that looks whole, and it would still read well.
//
// Where the design says nothing, the router does this:
//   - A status that is not 200, 400 or 503, also a redirect: not taken.
//   - A 200 without exactly one Engine-Conditions header: not taken.
//   - The conditions of an answer are those in the header its reader got, also
//     when the engine that sent it wrote no token.
//   - The clock of Patience starts when nobody takes the question, and is
//     cleared when an engine breaks off: the minute spent on it is not on it.
//   - "Not taken" between two break-offs does not set their count back.
//   - Lines behind the last one wanted are not read.
//   - A line above 1 KiB is a wrong line.
//   - Any path but /answer is 404, also /state. Any method but POST is 405.
//   - A state that cannot be read is a break-off. The limit for the status
//     holds for all of the state, and for the text of a 400.
//   - Of the text of a 400 the first 1,000 bytes are read and passed on.
//   - A reader that takes nothing is waited for: there is no timer for silence.
package rescue

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

const (
	// pause is what the router waits before it asks the next engine after one did not take the question.
	pause = 100 * time.Millisecond
	// breaks is how many engines in a row may break off without a new token.
	// The question may be what kills them.
	breaks = 3
)

// Router answers POST /answer with the help of the engines.
type Router struct {
	Engines  []string      // host:port, at least one
	Patience time.Duration // how long to look for an engine that takes the question
	Log      *log.Logger

	turn atomic.Uint64 // answers begun: each one starts one further in the list

	// For tests only, each is left empty by the command. dial stands in for the
	// dialer, so that a test can reach an engine over a unix socket. status and
	// now shorten and turn the two waits of a minute.
	dial   func(ctx context.Context, network, address string) (net.Conn, error)
	status time.Duration
	now    func() time.Time
}

// ServeHTTP reads one question and carries its answer to the reader.
func (r *Router) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	switch {
	case request.URL.Path != "/answer":
		http.Error(w, "router: there is only POST /answer", http.StatusNotFound)
		return
	case request.Method != http.MethodPost:
		http.Error(w, "router: /answer takes POST", http.StatusMethodNotAllowed)
		return
	}
	question, err := wire.ReadQuestion(request.Body)
	if err != nil {
		http.Error(w, "router: "+err.Error(), http.StatusBadRequest)
		return
	}
	a := &answer{router: r, engines: r.transport(), w: w, next: question}
	if err := a.carry(request.Context()); err != nil {
		a.giveUp(err)
	}
}

// answer is one answer in the router's hands, and all that it remembers of it.
type answer struct {
	router  *Router
	engines *http.Transport
	w       http.ResponseWriter

	next       wire.Question // what the next engine is asked: all tokens passed on, the length left
	conditions string        // in the header the reader got, "" while nothing was sent
	broke      int           // engines in a row that broke off and gave no new token
	refused    time.Time     // since when nobody takes the question, zero after a break-off
}

// carry asks one engine after the other until the answer has its length, or
// says why it cannot get there.
func (a *answer) carry(ctx context.Context) error {
	r := a.router
	for n := r.turn.Add(1) - 1; ; n++ {
		engine := r.Engines[n%uint64(len(r.Engines))]
		had := len(a.next.Tokens)
		result, err := a.ask(ctx, engine)
		if result == finished {
			return nil
		}
		if gone := ctx.Err(); gone != nil {
			return fmt.Errorf("the reader left: %w", gone)
		}
		switch result {
		case hopeless:
			return err
		case notTaken:
			if err := a.waitFor(engine, err); err != nil {
				return err
			}
		case brokeOff:
			r.Log.Printf("left engine %s at position %d: %v", engine, len(a.next.Tokens), err)
			a.refused = time.Time{}
			if len(a.next.Tokens) > had {
				a.broke = 0
			} else {
				a.broke++
			}
			if a.broke == breaks {
				return fmt.Errorf("%d engines in a row broke off and gave no new token, the last %s: %w", breaks, engine, err)
			}
		}
	}
}

// waitFor is the pause after an engine that did not take the question. It ends
// the search when nobody has taken it for Patience.
func (a *answer) waitFor(engine string, why error) error {
	now := time.Now
	if a.router.now != nil {
		now = a.router.now
	}
	if a.refused.IsZero() {
		a.refused = now()
	}
	if now().Sub(a.refused) >= a.router.Patience {
		return fmt.Errorf("nobody took the question for %v, last %s: %w", a.router.Patience, engine, why)
	}
	time.Sleep(pause) // short enough not to look at the reader meanwhile
	return nil
}

// giveUp ends an answer that cannot be finished. A reader that has nothing yet
// is told why. One that has a part of the answer must not take it for the whole
// one, so its connection is cut and never ended in order.
func (a *answer) giveUp(why error) {
	a.router.Log.Printf("gave up at position %d: %v", len(a.next.Tokens), why)
	if a.conditions == "" {
		http.Error(a.w, "router: "+why.Error(), http.StatusBadGateway)
		return
	}
	panic(http.ErrAbortHandler)
}
