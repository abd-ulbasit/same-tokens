package fake

// The mark of an answer in progress, and the time a kill has.

import (
	"bufio"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func marked(state string) bool {
	_, err := os.Stat(filepath.Join(state, markFile))
	return err == nil
}

// A test that kills a server in the middle of a stream needs time to do it, so
// the last token of a stream is late. The mark says the answer is not finished.
func TestLastTokenOfAStreamIsLate(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	f := serve(t, Options{State: state})
	begun := time.Now()
	response := post(t, f, body([]int{1}, 3, true))
	lines := bufio.NewReader(response.Body)
	for range 3 { // two events and the empty line between them
		if _, err := lines.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
	if !marked(state) {
		t.Error("the answer is not complete and there is no mark")
	}
	events(t, lines)
	if took := time.Since(begun); took < lastTokenPause {
		t.Errorf("the stream took %v, at least %v expected", took, lastTokenPause)
	}
}

// Whoever has a token may kill the server at once, so the mark has to be right
// before a token leaves. Here a token cannot leave until the test takes it.
func TestMarkBeforeTheTokens(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int{"the answer goes on": 2, "the answer ends": 1} {
		state := t.TempDir()
		if err := setMark(state, want == 1); err != nil {
			t.Fatal(err)
		}
		s := &server{options: Options{State: state}, core: newCore(1, 100, 8)}
		r := newRequest([]int{1}, want)
		r.out = make(chan int)
		s.core.add(r)
		returned := make(chan struct{})
		go func() {
			defer close(returned)
			s.call()
		}()
		right := func() bool { return marked(state) == (want > 1) }
		for deadline := time.Now().Add(10 * time.Second); !right() && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
		}
		if !right() {
			t.Errorf("%s: the token can leave and the mark is %v", name, marked(state))
		}
		<-r.out
		<-returned
	}
}
