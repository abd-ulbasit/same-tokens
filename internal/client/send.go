package client

// Sending a request, and saying what came back when it was not what was wanted.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

// web reaches this machine and nowhere else: no proxy from the environment and
// no redirect is followed.
//
// Every request gets a connection of its own. The tool kills a server and
// starts another, maybe on the same port, and a kept connection would still
// lead to the old one. It also keeps Go from quietly sending a request a second
// time, which it may do when a kept connection turns out to be dead. Which
// process then answers on the port is not known here: the server's start mark
// tells.
//
// There is no time limit: the caller's context decides.
var web = &http.Client{
	Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// Send sends one request to this machine's port; a body is JSON. It returns only
// a reply with status 200; the caller closes its body.
func Send(ctx context.Context, port int, method, path string, body []byte) (*http.Response, error) {
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json") // vLLM answers 400 without it
	}
	response, err := web.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		defer response.Body.Close()
		// The status says enough when the body cannot be read.
		said, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("HTTP %s: %s", response.Status, Short(said))
	}
	return response, nil
}

// homePath is what package record refuses to write. An error of a client ends
// up in a results file, and a server's reply can name the model's folder.
var homePath = regexp.MustCompile(`/(Users|home)/|\\Users\\|(^|[\s="':])(/root/|~[\w.-]*/)`)

// Short is what came back, short enough for an error message.
func Short(said []byte) string {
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
