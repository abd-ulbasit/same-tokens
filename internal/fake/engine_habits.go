package fake

// The places where the fake of our engine can be told to lie. honestEngine gives
// what an honest one does at each, and a lie in engine_lies.go changes one.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

type engineHabits struct {
	// choose gives the token and the fingerprint after r.known.
	choose func(l *engineLine, r *engineRequest, rows int) (int, string)
	// count says how many rows the engine adds to its count for one it calculated.
	count  func(l *engineLine, r *engineRequest, position int) int
	called func(l *engineLine) // after each step
	ended  func(l *engineLine, r *engineRequest)
	accept func(s *engineServer, r *engineRequest)
	length func(n int) int
	// events wraps the sending of one answer's lines. Lines sent in one call
	// leave together.
	events func(r *engineRequest, send func(...wire.Token)) func(wire.Token)
	health int // the status of GET /state
	report func(s wire.State) []byte
	cost   func(d time.Duration) time.Duration
}

func honestEngine() engineHabits {
	return engineHabits{
		choose: sums,
		count:  func(*engineLine, *engineRequest, int) int { return 1 },
		called: func(*engineLine) {},
		ended:  func(*engineLine, *engineRequest) {},
		accept: (*engineServer).submit,
		length: func(n int) int { return n },
		events: func(_ *engineRequest, send func(...wire.Token)) func(wire.Token) {
			return func(t wire.Token) { send(t) }
		},
		health: http.StatusOK,
		report: stateText,
		cost:   func(d time.Duration) time.Duration { return d },
	}
}

// stateText writes a state as the real engine does.
func stateText(s wire.State) []byte {
	data, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Sprintf("fake engine: writing %+v: %v", s, err))
	}
	return data
}
