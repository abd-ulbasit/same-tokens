package situations

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/llama"
	"github.com/abd-ulbasit/same-tokens/internal/server"
)

// noPorts is what a dial gives when the computer has no local ports left.
var noPorts = &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.EADDRNOTAVAIL)}

const noPortsSays = "no local ports left"

// A start that used up its time says why the last look failed, and only when
// it was for want of ports.
func TestAStartWithoutLocalPortsSaysSo(t *testing.T) {
	for _, c := range []struct {
		looks []error // what each look gives before the time ends
		says  bool
	}{
		{[]error{noPorts}, true},
		{[]error{errors.New("HTTP 503"), noPorts}, true},
		{[]error{noPorts, errors.New("HTTP 503")}, false},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		old, looks := askReady, c.looks
		askReady = func(llama.Client, context.Context) error {
			if len(looks) == 0 { // the time ends while this look is made
				cancel()
				return context.Canceled
			}
			err := looks[0]
			looks = looks[1:]
			return err
		}
		err := (&running{}).ready(ctx)
		askReady = old
		if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), noPortsSays) != c.says {
			t.Errorf("%v: %v", c.looks, err)
		}
	}
}

// The counters are asked during the start too.
func TestAQuestionToTheServerWithoutLocalPortsSaysSo(t *testing.T) {
	err := (&running{}).why(context.Background(), noPorts)
	if !errors.Is(err, syscall.EADDRNOTAVAIL) || !strings.Contains(err.Error(), noPortsSays) {
		t.Error(err)
	}
}

func TestStillAnswersOnlyWhenSomethingAnswered(t *testing.T) {
	if err := notClosed(7, server.ErrStillAnswers); !strings.Contains(err.Error(), "port 7 still answers") {
		t.Error(err)
	}
	err := notClosed(7, server.NoLocalPorts(noPorts))
	if strings.Contains(err.Error(), "still answers") || !strings.Contains(err.Error(), noPortsSays) {
		t.Error(err)
	}
}
