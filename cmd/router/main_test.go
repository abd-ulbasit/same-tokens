package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

func TestFlags(t *testing.T) {
	o, err := parseOptions([]string{"-listen", "127.0.0.1:0", "-engines", "a:1,b:2"})
	if err != nil || o.listen != "127.0.0.1:0" || !slices.Equal(o.engines, []string{"a:1", "b:2"}) || o.patience != time.Minute {
		t.Errorf("%+v %v", o, err)
	}
	o, err = parseOptions([]string{"-listen", ":0", "-engines", "[::1]:1", "-patience", "2s"})
	if err != nil || o.patience != 2*time.Second {
		t.Errorf("%+v %v", o, err)
	}
}

func TestWrongFlags(t *testing.T) {
	// No port can be opened at this address: a router that takes wrong flags
	// fails here, and does not run for ever.
	ok := []string{"-listen", "256.0.0.1:1", "-engines", "a:1"}
	with := func(more ...string) []string { return append(slices.Clone(ok), more...) }
	for what, c := range map[string]struct {
		args []string
		says string
	}{
		"no flags":         {nil, "-listen is needed"},
		"no engines":       {ok[:2], "-engines is needed"},
		"an unknown flag":  {with("-threads", "1"), "not defined: -threads"},
		"a word":           {with("now"), `"now" is not a flag`},
		"no port":          {with("-engines", "a"), `engine "a"`},
		"an empty engine":  {with("-engines", "a:1,"), `engine ""`},
		"an empty host":    {with("-engines", ":1"), `engine ":1"`},
		"an empty port":    {with("-engines", "a:"), `engine "a:"`},
		"a path":           {with("-engines", "a:1/x"), `engine "a:1/x"`},
		"a space":          {with("-engines", "a:1, b:2"), `engine " b:2"`},
		"a query":          {with("-engines", "a:1?x"), `engine "a:1?x"`},
		"a host with more": {with("-engines", "a/b:1"), `engine "a/b:1"`},
		"port 0":           {with("-engines", "a:0"), `engine "a:0"`},
		"a port too high":  {with("-engines", "a:99999"), `engine "a:99999"`},
		"no patience":      {with("-patience", "0s"), "-patience is 0s"},
		"a wrong patience": {with("-patience", "soon"), "-patience"},
		"no such address":  {ok, "listening on 256.0.0.1:1"},
	} {
		var errs strings.Builder
		code := run(c.args, &errs)
		if code != 2 || !strings.Contains(errs.String(), c.says) || strings.Count(errs.String(), "\n") != 1 {
			t.Errorf("%s: code %d, %q", what, code, errs.String())
		}
	}
}

// The server the command starts is the router, with the engines and the
// patience it was given.
func TestServes(t *testing.T) {
	var asked [2]atomic.Int32
	full := engineThat(t, &asked[0], 503, "")
	free := engineThat(t, &asked[1], 200, `{"position":1,"token":5,"fingerprint":"0123456789abcdef","engine":"MARK"}`+"\n")

	ask := serving(t, options{engines: []string{full, free}, patience: time.Minute})
	for range 2 {
		if status, body := ask(); status != 200 || !strings.Contains(body, `"token":5`) {
			t.Errorf("%d %q", status, body)
		}
	}
	if asked[0].Load() == 0 || asked[1].Load() != 2 {
		t.Errorf("the engines were asked %d and %d times", asked[0].Load(), asked[1].Load())
	}
	// A patience of a fifth of a second ends long before the reader's limit.
	ask = serving(t, options{engines: []string{full}, patience: 200 * time.Millisecond})
	if status, body := ask(); status != 502 || !strings.Contains(body, "for 200ms") {
		t.Errorf("%d %q", status, body)
	}
}

// engineThat answers every request with status and body.
func engineThat(t *testing.T, asked *atomic.Int32, status int, body string) string {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.Header().Set(wire.Conditions, "same")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body) // a router that left is no fault of the engine
	}))
	t.Cleanup(server.Close)
	return server.Listener.Addr().String()
}

// serving starts the command's server and gives a way to ask it one question.
func serving(t *testing.T, o options) func() (int, string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error)
	go func() { ended <- serve(l, o, io.Discard) }()
	t.Cleanup(func() {
		l.Close()
		if err := <-ended; err == nil {
			t.Errorf("a server that ended says nothing")
		}
	})
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 20 * time.Second}
	return func() (int, string) {
		question := `{"tokens":[1],"length":1,"temperature":0,"seed":0}`
		response, err := client.Post("http://"+l.Addr().String()+"/answer", "application/json", strings.NewReader(question))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Errorf("reading the answer: %v", err)
		}
		return response.StatusCode, string(body)
	}
}

func TestReadingARequestHasALimit(t *testing.T) {
	if limit := newServer(options{}, io.Discard).ReadHeaderTimeout; limit != 10*time.Second {
		t.Errorf("a request header may take %v, want 10s", limit)
	}
}
