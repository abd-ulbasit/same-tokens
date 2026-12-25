package rescue

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// The four options are read back from the socket of the connection that the
// router really asked over.
func TestKeepAliveOnTheSocket(t *testing.T) {
	a := engine(t, all)
	r, _ := router(a.address)
	options := map[string]int{}
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		raw, err := info.Conn.(*net.TCPConn).SyscallConn()
		if err != nil {
			t.Error(err)
			return
		}
		err = raw.Control(func(fd uintptr) {
			for name, option := range keepAliveOptions {
				value, err := syscall.GetsockoptInt(int(fd), option[0], option[1])
				if err != nil {
					t.Errorf("reading %s: %v", name, err)
				}
				options[name] = value
			}
		})
		if err != nil {
			t.Error(err)
		}
	}}
	data, _ := json.Marshal(question)
	request := httptest.NewRequest(http.MethodPost, "/answer", bytes.NewReader(data))
	r.ServeHTTP(httptest.NewRecorder(), request.WithContext(httptrace.WithClientTrace(context.Background(), trace)))
	// Darwin says 8 for "on", Linux 1.
	if options["on"] == 0 {
		t.Errorf("keep-alive is off")
	}
	for name, want := range map[string]int{"idle": 15, "interval": 5, "count": 3} {
		if options[name] != want {
			t.Errorf("keep-alive %s is %d, want %d", name, options[name], want)
		}
	}
}

func TestTheClient(t *testing.T) {
	d := engineDialer()
	if d.Timeout != 5*time.Second {
		t.Errorf("connecting may take %v, want 5s", d.Timeout)
	}
	transport := (&Router{}).transport()
	if transport.ResponseHeaderTimeout != time.Minute {
		t.Errorf("waiting for the status may take %v, want 1m", transport.ResponseHeaderTimeout)
	}
	if !transport.DisableKeepAlives || !transport.DisableCompression || transport.Proxy != nil {
		t.Errorf("kept connections, compression and proxy must be off: %v %v %v",
			transport.DisableKeepAlives, transport.DisableCompression, transport.Proxy != nil)
	}
}

// An engine that takes the connection and says nothing is left after the limit.
// A healthy one that is silent longer before its first token is waited for.
func TestTheLimitIsForTheStatusAlone(t *testing.T) {
	mute := engine(t, silent)
	slow := engine(t, func(w http.ResponseWriter, _ *http.Request, _ wire.Question) {
		take(w, "same")
		<-time.After(1500 * time.Millisecond) // longer than the limit, not waiting for anything
		send(w, lines(3, 7))
	})
	r, said := router(mute.address, slow.address)
	r.status = time.Second
	wantAnswer(t, ask(t, r), whole())
	wantAsked(t, slow, 0)
	if !strings.Contains(said.String(), "left engine "+mute.address) {
		t.Errorf("the log says %q", said)
	}
}

func TestAnEngineWithoutAStatusBrokeOff(t *testing.T) {
	a := engine(t, silent)
	r, _ := router(a.address)
	r.status = 100 * time.Millisecond
	answer := ask(t, r)
	if answer.status != 502 || !strings.Contains(answer.body, "3 engines in a row broke off") {
		t.Errorf("got %+v", answer)
	}
}

// closing tells whether Close was called.
type closing struct {
	net.Conn
	mu     sync.Mutex
	closed bool
}

func (c *closing) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return c.Conn.Close()
}

// The engine stays alive and keeps its end open. The router must have closed
// its own before it asks the next one.
func TestTheOldConnectionIsClosedFirst(t *testing.T) {
	wrongLine := func(w http.ResponseWriter, request *http.Request, q wire.Question) {
		writes("same", 1, "{}\n")(w, request, q)
		silent(w, request, q)
	}
	// After the reader has the header, the state is read over one connection more.
	t.Run("after a wrong line", func(t *testing.T) { closedFirst(t, wrongLine, 3) })
	t.Run("without a status", func(t *testing.T) { closedFirst(t, silent, 2) })
}

func closedFirst(t *testing.T, first step, connections int) {
	a, b := engine(t, first), engine(t, all)
	r, _ := router(a.address, b.address)
	r.status = time.Second
	var made []*closing
	r.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		for i, old := range made {
			old.mu.Lock()
			if !old.closed {
				t.Errorf("connection %d was open when the next engine was asked", i+1)
			}
			old.mu.Unlock()
		}
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		made = append(made, &closing{Conn: conn})
		return made[len(made)-1], nil
	}
	wantAnswer(t, ask(t, r), whole())
	if len(made) != connections {
		t.Errorf("%d connections, want %d", len(made), connections)
	}
}
