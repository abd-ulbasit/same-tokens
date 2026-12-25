// Package client is what the tool asks of any server on this machine, five
// calls, and the one way to send a request there.
//
// It exists so that the situations run the same experiment on every server and
// know none of them: llama.cpp is behind it in package llama, our engine in
// package own. If it were wrong, a request could go to another machine, or to a
// server that was killed, or one server's numbers could be taken for another's.
// What a server does not say is left empty here and named in Kind.Unsaid; it is
// never made up.
package client

import (
	"context"
	"io"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Client speaks to one server on one port of this machine.
type Client interface {
	// Ready is nil when the server is ready. Why it is not tells the tool apart
	// a server that is starting from a machine that has no port left.
	Ready(ctx context.Context) error
	// Ask sends token numbers and returns the whole answer as one event.
	Ask(ctx context.Context, send []int, length int) (Event, error)
	// Stream asks the same and calls each for every event, in order, as it
	// arrives. An error means that the answer did not end as the server's API
	// promises; the events given to each before it did arrive.
	Stream(ctx context.Context, send []int, length int, each func(Event)) error
	Counters(ctx context.Context) (record.Counters, error)
	// Settings is what the server was set to, read from its log or asked from
	// it. complete says that nothing more is coming. Start, Memory and Limit are
	// filled in by the caller.
	Settings(ctx context.Context, log io.Reader) (s record.Server, complete bool, err error)
}

// Event is one piece of an answer.
type Event struct {
	Tokens []int
	Scores []string // one fingerprint for each token; nil when the server gives none
	Start  string   // the mark in the lines; "" when they have none
	// Count is the server's own count of tokens written so far. It can be more
	// than the tokens received: llama.cpp b13647 leaves out of a stream the
	// tokens that end in the middle of a character.
	Count, Cached int
	Final         bool
}

// Kind is one sort of server.
type Kind struct {
	Name string // "" is llama.cpp
	New  func(port int) Client
	// Fresh says that the server uses again what it calculated, so each run
	// needs a new one.
	Fresh bool
	// Unsaid are the numbers this kind never says.
	Unsaid []string
	// Block is how many tokens one unit of {memory} holds, 0 when it counts
	// tokens. Kept is how many of those units the server keeps back for itself.
	Block, Kept int
	// Limit says that the server takes {limit}.
	Limit bool
	// Steps adds up a log that has a line for each step of the server. nil when
	// its log has none.
	Steps func(log io.Reader) (*record.Steps, error)
}
