package main

import (
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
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

// The server the command starts is the router, with the flags it was given.
func TestServes(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error)
	go func() { ended <- serve(l, options{engines: []string{"a:1"}, patience: time.Second}, io.Discard) }()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 20 * time.Second}
	response, err := client.Get("http://" + l.Addr().String() + "/state")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 404 || !strings.Contains(string(body), "POST /answer") {
		t.Errorf("%d %q %v", response.StatusCode, body, err)
	}
	l.Close()
	if err := <-ended; err == nil {
		t.Errorf("a server that ended says nothing")
	}
}
