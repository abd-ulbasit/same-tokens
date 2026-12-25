// Package llama speaks to llama.cpp's server: it asks for tokens, one answer
// whole or as a stream, reads the server's counters, and reads its start-up log.
//
// It is the one place that knows that server's API, so the rest of the tool
// only sees token numbers and counts. If it were wrong, a table would report
// an answer, a counter or a setting that the server never had: a made-up 0
// would look like safety. So it fills in nothing it was not told, and a reply
// that is not what the API promises is an error. Whether an answer is good is
// not decided here; that is the work of package judge.
package llama

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// Client speaks to the server on one port of this machine.
type Client struct{ Port int }

// Kind is llama.cpp. It says every number, and the tool asks it to keep nothing
// between requests.
var Kind = client.Kind{Limit: true, New: func(port int) client.Client { return Client{Port: port} }}

// Ready asks the server whether it is ready. nil says that it is.
func (c Client) Ready(ctx context.Context) error {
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

// complete asks for length tokens after the tokens in send.
func (c Client) complete(ctx context.Context, send []int, length int, stream bool) (*http.Response, error) {
	body, err := json.Marshal(struct {
		Prompt          []int `json:"prompt"`
		Predict         int   `json:"n_predict"`
		Temperature     int   `json:"temperature"`
		IgnoreEOS       bool  `json:"ignore_eos"`
		ReturnTokens    bool  `json:"return_tokens"`
		CachePrompt     bool  `json:"cache_prompt"`
		Stream          bool  `json:"stream"`
		TimingsPerToken bool  `json:"timings_per_token"`
	}{send, length, 0, true, true, false, stream, true})
	if err != nil {
		return nil, err
	}
	return c.send(ctx, http.MethodPost, "/completion", body)
}
