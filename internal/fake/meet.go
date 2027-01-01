package fake

// Questions that wait for each other. Only tests use this.
//
// The servers of this package wait 20 ms for the next question before their
// first step. On a busy machine the tool can need longer to send it. Then the
// questions are served one after the other, and the judge is right to refuse the
// row, but the test wanted one that counts. With a meeting it does not depend on
// the machine any more: the questions go in together, however late one comes.

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// Meeting says which questions wait: those of the starts First to Last of a
// server that come after the first After ones, until Size of them are here.
type Meeting struct {
	First, Last, After, Size int
	// Late plays a busy machine: each of them comes so much after the one before.
	Late time.Duration
}

// String is how a test gives a meeting to the process that serves.
func (m Meeting) String() string {
	return fmt.Sprintf(meetingWords, m.First, m.Last, m.After, m.Size, m.Late)
}

const meetingWords = "starts %d to %d, after %d: %d meet, late %v"

// Set reads what String gives.
func (m *Meeting) Set(words string) error {
	var late string
	if _, err := fmt.Sscanf(words, meetingWords, &m.First, &m.Last, &m.After, &m.Size, &late); err != nil {
		return fmt.Errorf("reading the meeting %q: %w", words, err)
	}
	var err error
	m.Late, err = time.ParseDuration(late)
	return err
}

// Hold gives next the questions of this start, and those that meet only when all
// are here. One whose sender has gone is dropped.
func (m Meeting) Hold(start int, next http.Handler) http.Handler {
	if start < m.First || start > m.Last {
		return next
	}
	var asked, here atomic.Int64
	all := make(chan struct{})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		if place := int(asked.Add(1)) - m.After; 1 <= place && place <= m.Size {
			time.Sleep(time.Duration(place-1) * m.Late)
			if int(here.Add(1)) == m.Size {
				close(all)
			}
			select {
			case <-all:
			case <-r.Context().Done():
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
