package situations

import (
	"context"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// A server that is stopped between answers and goes on answering refuses the
// run it was stopped after. Here that is "alone", so no row can count.
//
// The first server is a script that starts the fake server in a process group
// of its own, which the tool's kill does not reach.
func TestAServerThatOutlivesAnOrdinaryStopGetsEveryRowRefused(t *testing.T) {
	p, pids := fakePlan(t)
	p.Questions, p.Cuts = p.Questions[:2], p.Cuts[:1]
	folder := t.TempDir()
	// set -m gives a job a group of its own. The watch ends it should the test
	// not get that far.
	body := "if [ ! -e '" + folder + "/group' ]; then\n" +
		"set -m\n" +
		"sh -c '\"$0\" \"$@\" & sleep 60; kill $!' '" + fakeserver + "' \"$@\" &\n" +
		"echo $! >'" + folder + "/group'\nwait\nfi\n" +
		"exec '" + fakeserver + "' \"$@\""
	var command []string
	command, pids = script(t, body, p.Command[3:]...)
	p.Command = command
	t.Cleanup(func() {
		text, err := os.ReadFile(folder + "/group")
		group, bad := strconv.Atoi(strings.TrimSpace(string(text)))
		if err != nil || bad != nil || group <= 1 {
			t.Errorf("no group to end: %q, %v", text, err)
			return
		}
		if err := syscall.Kill(-group, syscall.SIGKILL); err != nil {
			t.Errorf("the server that was to outlive its stop had ended: %v", err)
		}
	})

	got, err := Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	noneLeft(t, pids)
	rows := judge.Table(got)
	if len(rows) == 0 || rows[0].Name != record.Alone {
		t.Fatalf("no row for alone: %+v", rows)
	}
	for _, row := range rows {
		if row.Code != judge.Stopped || !strings.Contains(row.Refused, "still answers") {
			t.Errorf("%s: code %q (%s)", row.Name, row.Code, row.Refused)
		}
	}
}
