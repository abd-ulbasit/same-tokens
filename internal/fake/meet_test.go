package fake

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// meeting serves a meeting that passes each question it lets in to the channel.
func meeting(t *testing.T, m Meeting, start int) (ask func(context.Context, string), in chan string) {
	t.Helper()
	in = make(chan string, 9)
	server := httptest.NewServer(m.Hold(start, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		in <- r.Method + r.URL.Path
	})))
	t.Cleanup(server.Close)
	return func(ctx context.Context, name string) {
		method, path, _ := strings.Cut(name, "/")
		r, err := http.NewRequestWithContext(ctx, method, server.URL+"/"+path, nil)
		if err != nil {
			t.Error(err)
			return
		}
		if reply, err := http.DefaultClient.Do(r); err == nil {
			reply.Body.Close()
		}
	}, in
}

// nobody fails the test when a question was let in. It waits a moment, so that a
// meeting that holds nothing is seen. One that holds never fails here.
func nobody(t *testing.T, in chan string) {
	t.Helper()
	select {
	case name := <-in:
		t.Fatalf("%s was let in before all were here", name)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestQuestionsThatMeetGoInTogether(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	ask, in := meeting(t, Meeting{First: 2, Last: 3, After: 1, Size: 3}, 2)
	ask(ctx, "POST/warm-up")
	<-in
	for _, name := range []string{"POST/a", "POST/b"} {
		go ask(ctx, name)
	}
	nobody(t, in)
	ask(ctx, "GET/state") // is no question
	if got := <-in; got != "GET/state" {
		t.Errorf("let in %s, want the state", got)
	}
	go ask(ctx, "POST/c")
	got := <-in + <-in + <-in
	for _, name := range []string{"POST/a", "POST/b", "POST/c"} {
		if !strings.Contains(got, name) {
			t.Errorf("let in %s, %s is missing", got, name)
		}
	}
	ask(ctx, "POST/later")
	if got := <-in; got != "POST/later" {
		t.Errorf("after the meeting came %s", got)
	}
}

func TestTheNextQuestionsMeetAgain(t *testing.T) {
	t.Parallel()
	ask, in := meeting(t, Meeting{First: 1, Last: 1, Size: 2, Again: 1}, 1)
	for range 2 {
		go ask(t.Context(), "POST/a")
		nobody(t, in)
		ask(t.Context(), "POST/b")
		<-in
		<-in
	}
	ask(t.Context(), "POST/later")
	<-in
}

func TestNobodyMeetsOnAnotherStart(t *testing.T) {
	t.Parallel()
	for _, start := range []int{1, 4} {
		ask, in := meeting(t, Meeting{First: 2, Last: 3, Size: 3}, start)
		ask(t.Context(), "POST/a")
		<-in
	}
}

func TestAMeetingDropsAQuestionWhoseSenderIsGone(t *testing.T) {
	t.Parallel()
	ask, in := meeting(t, Meeting{First: 1, Last: 1, Size: 2}, 1)
	ctx, leave := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer leave()
	ask(ctx, "POST/a")
	nobody(t, in)
}

// The clock in the bubble jumps, so this takes no ten seconds.
func TestAQuestionThatWaitsTooLongIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		meeting := Meeting{First: 1, Last: 1, Size: 3}.Hold(1, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Error("it was let in")
		}))
		begun, reply := time.Now(), httptest.NewRecorder()
		meeting.ServeHTTP(reply, httptest.NewRequest(http.MethodPost, "/", nil))
		if reply.Code != http.StatusServiceUnavailable || !strings.Contains(reply.Body.String(), "only 1 of 3 questions came") {
			t.Errorf("status %d, %q", reply.Code, reply.Body)
		}
		if took := time.Since(begun); took != meetLimit {
			t.Errorf("refused after %v", took)
		}
	})
}

func TestAMeetingIsReadAsItIsWritten(t *testing.T) {
	t.Parallel()
	want := Meeting{First: 4, Last: 5, After: 8, Size: 3, Again: 2, Late: 100 * time.Millisecond}
	var got Meeting
	if err := got.Set(want.String()); err != nil || got != want {
		t.Errorf("%q gives %+v, %v", want, got, err)
	}
	for _, words := range []string{"", "starts 4 to 5", "starts 4 to 5, after 8: 3 meet, again 0 times, late soon"} {
		if err := new(Meeting).Set(words); err == nil {
			t.Errorf("%q was read", words)
		}
	}
}
