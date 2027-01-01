package fake

// Questions that wait for each other. Only tests use this.
//
// The servers of this package wait 20 ms for the next question before their
// first step. On a busy machine the tool can need longer to send it. Then the
// questions are served one after the other, and the judge is right to refuse the
// row, but the test wanted one that counts. With a meeting the questions go in
// together, however late one comes. What is left to the machine is the way from
// there to the server, in the same process: that must still take less than 20 ms.

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// Meeting says which questions wait: those of the starts First to Last of a
// server that come after the first After ones, until Size of them are here. The
// next Size questions wait for each other in the same way, Again times.
type Meeting struct {
	First, Last, After, Size, Again int
	// Late plays a busy machine: each of them comes so much after the one before.
	Late time.Duration
}

// String is how a test gives a meeting to the process that serves.
func (m Meeting) String() string {
	return fmt.Sprintf(meetingWords, m.First, m.Last, m.After, m.Size, m.Again, m.Late)
}

const meetingWords = "starts %d to %d, after %d: %d meet, again %d times, late %v"

// Set reads what String gives.
func (m *Meeting) Set(words string) error {
	var late string
	if _, err := fmt.Sscanf(words, meetingWords, &m.First, &m.Last, &m.After, &m.Size, &m.Again, &late); err != nil {
		return fmt.Errorf("reading the meeting %q: %w", words, err)
	}
	var err error
	m.Late, err = time.ParseDuration(late)
	return err
}

// meetLimit is how long a question waits for the others. Without a limit a tool
// that does not ask together would hang here, and no test could say why.
const meetLimit = 10 * time.Second

// group is the questions that wait for each other: how many are here, and all is
// closed when none is missing.
type group struct {
	here atomic.Int64
	all  chan struct{}
}

// Hold gives next the questions of this start, and those that meet only when all
// are here. One that waits too long is refused, one whose sender has gone is dropped.
func (m Meeting) Hold(start int, next http.Handler) http.Handler {
	if start < m.First || start > m.Last {
		return next
	}
	var asked atomic.Int64
	groups := make([]group, 1+m.Again)
	for i := range groups {
		groups[i].all = make(chan struct{})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		if place := int(asked.Add(1)) - m.After - 1; 0 <= place && place < m.Size*len(groups) {
			time.Sleep(time.Duration(place%m.Size) * m.Late)
			mine := &groups[place/m.Size]
			if int(mine.here.Add(1)) == m.Size {
				close(mine.all)
			}
			select {
			case <-mine.all:
			case <-time.After(meetLimit):
				http.Error(w, fmt.Sprintf("only %d of %d questions came within %v: they were not asked together",
					mine.here.Load(), m.Size, meetLimit), http.StatusServiceUnavailable)
				return
			case <-r.Context().Done():
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
