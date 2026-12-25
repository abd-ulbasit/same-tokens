// Package vllm speaks to vLLM's server, version 0.36.0 on a CPU: it asks for
// tokens, one answer whole or as a stream, reads its counters, adds up the
// lines its log has for each step, and reads its settings from that log.
//
// It is the one place that knows that server's side of the tool. If it were
// wrong, a table would report a token, a count or a setting that the server
// never had, and a made-up 0 would look like safety. So a reply, a page or a
// line of the settings that is not as expected is an error, a line of a step
// that is not as expected is counted as odd, and a number the server does not
// say is named in Kind.Unsaid. Whether an answer is good is not decided here;
// that is the work of package judge.
package vllm

import (
	"context"
	"net/http"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// Client speaks to the server on one port of this machine.
type Client struct{ Port int }

// Kind is vLLM. Its {memory} counts blocks of 32 tokens, one of which it keeps
// back. No counter says how many tokens a push-out lost: its log does, a line
// for each step, and package judge works it out from the sums of those lines.
var Kind = client.Kind{
	Name:   "vllm",
	New:    func(port int) client.Client { return Client{Port: port} },
	Unsaid: []string{"CachedEach", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"},
	Block:  32,
	Kept:   1,
	Steps:  Steps,
}

// readyTry is how long one look at /health may take. While vLLM loads, its port
// first refuses and then takes a connection and sends nothing, so a look has to
// end by itself for the next one to be made. A variable for the test.
var readyTry = 5 * time.Second

// Ready asks /health. No reply within readyTry is "not ready".
func (c Client) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, readyTry)
	defer cancel()
	response, err := c.send(ctx, http.MethodGet, "/health", nil)
	if err != nil {
		return err
	}
	response.Body.Close()
	return nil
}

func (c Client) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	return client.Send(ctx, c.Port, method, path, body)
}
