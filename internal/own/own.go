// Package own speaks to our own engine, over /answer and /state: it puts that
// engine behind package client, so that the tool can do to it what it does to
// llama.cpp.
//
// It is the one place that knows this server's side of the tool, and it takes
// nothing of the engine but the types on the wire and how they are read. If it
// were wrong, a table would report a token, a fingerprint or a count that the
// engine never had, or an answer with a part missing would pass for whole. So a
// line that is not what was asked for is an error, and a number the engine does
// not say is named in Kind.Unsaid and left at 0 or false.
package own

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// Client speaks to the engine on one port of this machine.
type Client struct{ Port int }

// Kind is our engine. It keeps blocks of what it calculated, so each run needs a
// new one. /state has none of the numbers in Unsaid.
var Kind = client.Kind{
	Name:   "engine",
	New:    func(port int) client.Client { return Client{Port: port} },
	Fresh:  true,
	Unsaid: []string{"Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"},
}

// Ready asks for the state: the engine listens only once its model is loaded.
func (c Client) Ready(ctx context.Context) error {
	_, err := c.state(ctx)
	return err
}

// Counters takes them from /state. The engine calls what it does a step.
func (c Client) Counters(ctx context.Context) (record.Counters, error) {
	s, err := c.state(ctx)
	if err != nil {
		return record.Counters{}, fmt.Errorf("reading the counters of port %d: %w", c.Port, err)
	}
	return record.Counters{
		Start: s.Engine, Calls: int64(s.Steps), Read: int64(s.Read), Written: int64(s.Written), Pushed: int64(s.Pushed),
		Counted: &record.Counted{Asked: int64(s.Questions), Rows: int64(s.Rows)},
	}, nil
}

// Settings asks the engine what it is. Its log says no setting, so it is not
// read, and one answer is all there is: complete at once.
func (c Client) Settings(ctx context.Context, _ io.Reader) (record.Server, bool, error) {
	server, err := c.settings(ctx)
	if err != nil {
		return record.Server{}, false, fmt.Errorf("reading the settings of port %d: %w", c.Port, err)
	}
	return server, true, nil
}

// settings takes the build from the two words of the conditions that tell one
// program on one kind of machine from another.
func (c Client) settings(ctx context.Context) (record.Server, error) {
	s, err := c.state(ctx)
	if err != nil {
		return record.Server{}, err
	}
	var build []string
	for _, name := range []string{"program=", "system="} {
		found := 0
		for _, word := range strings.Fields(s.Conditions) {
			if strings.HasPrefix(word, name) && word != name {
				build, found = append(build, word), found+1
			}
		}
		if found != 1 {
			return record.Server{}, fmt.Errorf("the conditions %s have %d words %s..., want 1",
				client.Short([]byte(s.Conditions)), found, name)
		}
	}
	return record.Server{Build: strings.Join(build, " "), Info: s.Conditions, Broken: s.Broken}, nil
}

// state reads /state, and refuses what no engine can say.
func (c Client) state(ctx context.Context) (wire.State, error) {
	response, err := client.Send(ctx, c.Port, http.MethodGet, "/state", nil)
	if err != nil {
		return wire.State{}, err
	}
	defer response.Body.Close()
	s, err := listen.ReadState(response.Body)
	switch {
	case err != nil:
	case s.Engine == "":
		err = errors.New("the state has an empty engine mark")
	case min(s.Waiting, s.Questions, s.Read, s.Written, s.Steps, s.Rows, s.Pushed) < 0:
		err = fmt.Errorf("the state has a negative number: %+v", s)
	}
	if err != nil {
		return wire.State{}, err
	}
	return s, nil
}
