package client

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve starts a server on this machine and returns its port.
func serve(t *testing.T, handler http.HandlerFunc) int {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.Listener.Addr().(*net.TCPAddr).Port
}

func get(port int) (string, error) {
	response, err := Send(context.Background(), port, http.MethodGet, "/x", nil)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return string(body), err
}

// Go never sends a request for 127.0.0.1 through a proxy of the environment, so
// behaviour alone cannot show that none was asked for. The second check does.
func TestNoProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://192.0.2.1:9")
	t.Setenv("http_proxy", "http://192.0.2.1:9")
	port := serve(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "here") })
	if got, err := get(port); got != "here" {
		t.Errorf("with a proxy set in the environment: %q, %v", got, err)
	}
	if web.Transport.(*http.Transport).Proxy != nil {
		t.Error("the transport asks for a proxy")
	}
}

// A kept connection would still lead to a server that has been killed.
func TestEveryRequestHasItsOwnConnection(t *testing.T) {
	var from []string
	port := serve(t, func(_ http.ResponseWriter, r *http.Request) { from = append(from, r.RemoteAddr) })
	for range 2 {
		if _, err := get(port); err != nil {
			t.Fatal(err)
		}
	}
	if len(from) != 2 || from[0] == from[1] {
		t.Errorf("requests came from %v, want two connections", from)
	}
}

// The real vLLM answers 400 to a question that does not say it is JSON. The
// played servers did not ask, so only a rehearsal with the real one showed it.
func TestABodyIsSaidToBeJSON(t *testing.T) {
	var said []string
	port := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		said = append(said, strings.Join(r.Header.Values("Content-Type"), " and "))
	})
	response, err := Send(context.Background(), port, http.MethodPost, "/x", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if _, err := get(port); err != nil {
		t.Fatal(err)
	}
	if len(said) != 2 || said[0] != "application/json" || said[1] != "" {
		t.Errorf("with a body and without one: %q, want application/json and nothing", said)
	}
}

// A redirect could lead anywhere, also off this machine.
func TestNoRedirectIsFollowed(t *testing.T) {
	other := serve(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "elsewhere") })
	port := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fmt.Sprintf("http://127.0.0.1:%d/x", other), http.StatusTemporaryRedirect)
	})
	got, err := get(port)
	if err == nil || got != "" || !strings.Contains(err.Error(), "307 Temporary Redirect") {
		t.Errorf("got %q and %v, want the redirect as an error", got, err)
	}
}

// What a server said goes into errors, and those into public files.
func TestShort(t *testing.T) {
	// Built from two parts so that this file holds no home path itself.
	home := "no file /" + "Users/someone/model.gguf"
	for said, want := range map[string]string{
		"no":                      `"no"`,
		home:                      "not shown because they hold a home path",
		strings.Repeat("a", 1000): "and more, 1000 bytes",
	} {
		if got := Short([]byte(said)); !strings.Contains(got, want) || len(got) > 250 {
			t.Errorf("Short(%.40q) = %s, want %q", said, got, want)
		}
	}
}
