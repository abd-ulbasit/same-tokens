package table

import (
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestRefusedRowShowsNoCount(t *testing.T) {
	odd := judge.Row{Changed: 7771, First: 7772, Last: 7773, PerStep: 7774.5, PerCall: 7775.5, Pushed: 7776, Asked: 48}
	for _, name := range []string{record.Alone, record.Together, "sent together, calculated apart", record.Killed} {
		for _, c := range []struct {
			code  judge.Code
			words string
		}{{judge.Stopped, "it stopped"}, {judge.Stopped, ""}, {judge.Counts, "it stopped"}} {
			row := odd
			row.Name, row.Code, row.Refused = name, c.code, c.words
			got := printed(t, head(512), []judge.Row{row}, nil)
			if !strings.Contains(got, "REFUSED") || strings.Contains(got, "777") || strings.Contains(got, "of 48") {
				t.Errorf("%s, code %q, words %q: a refused row shows a result:\n%s", name, c.code, c.words, got)
			}
			if strings.Contains(got, "Killed rows") {
				t.Errorf("%s: the note of the kill stands under a table with no killed row that counts", name)
			}
		}
	}
}

func TestRefusedPriceShowsNoNumber(t *testing.T) {
	p := &judge.Price{Normal: 7771, One: 7772, Ratio: 7773, Low: 7774, High: 7775, Code: judge.TooNoisy, Refused: "noisy"}
	got := printed(t, head(1), oneRows(), p)
	if strings.Contains(got, "777") || strings.Contains(got, "times") {
		t.Errorf("a refused price shows a number:\n%s", got)
	}
}

func TestSlowerOnlyWhenItIs(t *testing.T) {
	got := printed(t, head(1), oneRows(), &judge.Price{Ratio: 0.9, Low: 0.8, High: 1})
	if strings.Contains(got, "slower") || !strings.Contains(got, "0.9 (0.8 to 1.0)") {
		t.Errorf("a ratio under 1:\n%s", got)
	}
}

// What was only sent together is never called "together", and never gets a
// number of requests per step other than the 1 that the step allows.
func TestOneTokenPerStep(t *testing.T) {
	got := printed(t, head(1), oneRows(), price())
	for _, at := range regexp.MustCompile(`together`).FindAllStringIndex(got, -1) {
		if !strings.HasSuffix(got[:at[0]], "sent ") {
			t.Errorf("%q stands without \"sent\":\n%s", "together", got)
		}
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "sent together, calculated apart") && !strings.Contains(line, " 1, of ") {
			t.Errorf("no \"1, of ... per call\": %s", line)
		}
	}
}

func TestKillNote(t *testing.T) {
	const note = "Killed rows: the first half of a kill is checked less."
	with := printed(t, head(512), []judge.Row{{Name: record.Killed, Cut: 32, Asked: 48}}, nil)
	without := printed(t, head(512), []judge.Row{{Name: record.Finished, Cut: 32, Asked: 48}}, nil)
	if !strings.Contains(with, note) || strings.Contains(without, note) {
		t.Errorf("the note belongs to a killed row that counts:\n%s\n%s", with, without)
	}
}

func TestHeadWithoutOneValue(t *testing.T) {
	h := head(512)
	h.Servers, h.Command = nil, []string{"llama-server", "-m", "a.gguf", "--model", "b.gguf"}
	got := printed(t, h, nil, nil)
	for _, want := range []string{"Server build: not in the file", "Largest step: not in the file", "not one value: a.gguf | b.gguf"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestLinesArePlainAndNotTooWide(t *testing.T) {
	long := head(512)
	long.Processor = strings.Repeat("é processor\x1b ", 30)
	for _, got := range []string{
		printed(t, long, refusedRows(), refusedPrice()),
		printed(t, head(512), normalRows(), nil),
		printed(t, head(1), []judge.Row{{Name: record.LowMemory, Asked: 48, Pushed: 1<<63 - 1}}, price()),
	} {
		for _, line := range strings.Split(got, "\n") {
			if len(line) > width || strings.TrimRight(line, " ") != line {
				t.Errorf("%d wide or ends in a space: %q", len(line), line)
			}
			if strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' }) {
				t.Errorf("not plain ASCII: %q", line)
			}
		}
	}
}

// failing takes n bytes and then fails; with err nil it only writes short.
type failing struct {
	n   int
	err error
}

func (f *failing) Write(p []byte) (int, error) {
	if len(p) <= f.n {
		f.n -= len(p)
		return len(p), nil
	}
	took := f.n
	f.n = 0
	return took, f.err
}

func TestWriterErrors(t *testing.T) {
	full := len(printed(t, head(1), oneRows(), price()))
	broken := errors.New("broken")
	for n := range full {
		if err := Print(&failing{n, broken}, head(1), oneRows(), price()); !errors.Is(err, broken) {
			t.Fatalf("after %d of %d bytes: got %v", n, full, err)
		}
		if err := Print(&failing{n, nil}, head(1), oneRows(), price()); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short after %d of %d bytes: got %v", n, full, err)
		}
	}
}
