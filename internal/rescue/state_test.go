// The state of an engine, which is read before it is asked for a rest.
package rescue

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// isIn answers GET /state as an engine under conditions does.
func isIn(conditions string) step {
	return func(w http.ResponseWriter, _ *http.Request, _ wire.Question) {
		data, err := json.Marshal(wire.State{Engine: "MARK", Conditions: conditions})
		if err != nil {
			panic(err)
		}
		send(w, string(data))
	}
}

func (p *played) looks() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.looked
}

// Before the rest of an answer the state is read. What goes wrong there counts
// as it does for the question itself.
func TestTheStateBeforeTheRest(t *testing.T) {
	half := func(w http.ResponseWriter, _ *http.Request, _ wire.Question) { send(w, `{"engine":`) }
	for what, c := range map[string]struct {
		state step
		left  bool // a break-off, which the log says
	}{
		"not there":   {says(404, "no"), false},
		"not a state": {says(200, "{}"), true},
		"no status":   {silent, true},
		"silent after the status": {func(w http.ResponseWriter, request *http.Request, q wire.Question) {
			half(w, request, q)
			silent(w, request, q)
		}, true},
		"cut off": {func(w http.ResponseWriter, request *http.Request, q wire.Question) {
			half(w, request, q)
			panic(http.ErrAbortHandler)
		}, true},
	} {
		t.Run(what, func(t *testing.T) {
			a, b := engine(t, cuts(2, ""), all), engine(t, all)
			b.states = []step{c.state}
			r, said := router(a.address, b.address)
			r.status = time.Second
			wantAnswer(t, ask(t, r), whole())
			wantAsked(t, a, 0, 2)
			wantAsked(t, b)
			if left := strings.Contains(said.String(), "left engine "+b.address); left != c.left {
				t.Errorf("the log says %q", said)
			}
		})
	}
}
