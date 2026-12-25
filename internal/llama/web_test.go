package llama

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Go never sends a request for 127.0.0.1 through a proxy of the environment, so
// behaviour alone cannot show that none was asked for. The second check does.
func TestNoProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://192.0.2.1:9")
	t.Setenv("http_proxy", "http://192.0.2.1:9")
	if serve(t, reply("")).Ready(context.Background()) != nil {
		t.Error("not ready with a proxy set in the environment")
	}
	if web.Transport.(*http.Transport).Proxy != nil {
		t.Error("the transport asks for a proxy")
	}
}

// A kept connection would still lead to a server that has been killed.
func TestEveryRequestHasItsOwnConnection(t *testing.T) {
	var from []string
	client := serve(t, func(_ http.ResponseWriter, r *http.Request) { from = append(from, r.RemoteAddr) })
	for range 2 {
		if client.Ready(context.Background()) != nil {
			t.Fatal("not ready")
		}
	}
	if len(from) != 2 || from[0] == from[1] {
		t.Errorf("requests came from %v, want two connections", from)
	}
}

// A redirect could lead anywhere, also off this machine.
func TestNoRedirectIsFollowed(t *testing.T) {
	text, _ := jsonEvent([]int{7}, 1, 0, true)
	other := serve(t, reply(text))
	client := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fmt.Sprintf("http://127.0.0.1:%d/completion", other.Port), http.StatusTemporaryRedirect)
	})
	tokens, _, err := client.Ask(context.Background(), question, 1)
	if err == nil || tokens != nil || !strings.Contains(err.Error(), "307 Temporary Redirect") {
		t.Errorf("got %v and %v, want the redirect as an error", tokens, err)
	}
}
