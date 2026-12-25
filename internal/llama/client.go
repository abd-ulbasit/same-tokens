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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

// Client speaks to the server on one port of this machine.
type Client struct{ Port int }

// web reaches this machine and nowhere else: no proxy from the environment and
// no redirect is followed.
//
// Every request gets a connection of its own. The tool kills a server and
// starts another, maybe on the same port, and a kept connection would still
// lead to the old one. It also keeps Go from quietly sending a request a second
// time, which it may do when a kept connection turns out to be dead. Which
// process then answers on the port is not known here: the start mark of
// Counters tells.
//
// There is no time limit: the caller's context decides.
var web = &http.Client{
	Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// Ready asks the server whether it is ready. nil says that it is.
func (c Client) Ready(ctx context.Context) error {
	response, err := c.send(ctx, http.MethodGet, "/health", nil)
	if err != nil {
		return err
	}
	response.Body.Close()
	return nil
}

// send returns only a reply with status 200; the caller closes its body.
func (c Client) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	url := fmt.Sprintf("http://127.0.0.1:%d%s", c.Port, path)
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	response, err := web.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		defer response.Body.Close()
		// The status says enough when the body cannot be read.
		said, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("HTTP %s: %s", response.Status, short(said))
	}
	return response, nil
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

// homePath is what package record refuses to write. An error of this package
// ends up in a results file, and a server's reply can name the model's folder.
var homePath = regexp.MustCompile(`/(Users|home)/|\\Users\\|(^|[\s="':])(/root/|~[\w.-]*/)`)

// short is what came back, short enough for an error message.
func short(said []byte) string {
	const most = 200
	switch {
	case homePath.Match(said):
		return fmt.Sprintf("%d bytes, not shown because they hold a home path", len(said))
	case len(said) > most:
		return fmt.Sprintf("%q and more, %d bytes", said[:most], len(said))
	default:
		return fmt.Sprintf("%q", said)
	}
}
