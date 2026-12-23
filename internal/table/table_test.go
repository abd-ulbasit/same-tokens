package table

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

var update = flag.Bool("update", false, "write testdata/*.txt anew; read every line before committing")

// Every number here is made up.
func head(step int) record.Head {
	server := record.Server{Build: "build 13647 (00756dea4) with AppleClang 21.0.0.21000101 for Darwin arm64", LargestStep: step}
	return record.Head{
		System: "darwin/arm64", Processor: "Apple M1 Pro",
		Command:   []string{"llama-server", "-m", "q8_0.gguf", "--port", "{port}"},
		Questions: 48, Length: 128,
		Servers: []record.Server{server, server},
	}
}

func normalRows() []judge.Row {
	return []judge.Row{
		{Name: record.AloneAgain, Asked: 48},
		{Name: record.Together, Run: 1, Asked: 48, Changed: 16, First: 3, Last: 119, PerStep: 7.79},
		{Name: record.Together, Run: 2, Asked: 48, Changed: 17, First: 3, Last: 121, PerStep: 2},
		{Name: record.LowMemory, Asked: 48, Changed: 11, First: 9, Last: 101, Pushed: 29},
		{Name: record.Finished, Cut: 32, Asked: 48, Changed: 3, First: 33, Last: 90},
		{Name: record.Finished, Cut: 64, Asked: 48, Changed: 1, First: 70, Last: 70},
		{Name: record.Killed, Cut: 32, Asked: 48, Changed: 3, First: 33, Last: 90},
		{Name: record.Killed, Cut: 64, Asked: 48, Code: judge.LostToken,
			Refused: "question 7: 64 tokens arrived in 63 events that do not count 1, 2, 3: replace this question"},
	}
}

func oneRows() []judge.Row {
	const apart = "sent together, calculated apart"
	return []judge.Row{
		{Name: record.AloneAgain, Asked: 48},
		{Name: apart, Run: 1, Asked: 48, PerCall: 8},
		{Name: apart, Run: 2, Asked: 48, PerCall: 7.96},
		{Name: record.LowMemory, Asked: 48, Code: judge.NotPushedOut, Refused: "nobody was pushed out: lower -low-memory"},
		{Name: record.Killed, Cut: 32, Asked: 48},
	}
}

func refusedRows() []judge.Row {
	why := "no row can be compared: alone, again: the server read 1700 and wrote 6145 tokens, we sent 1664 and got 6144: nobody else may use it"
	rows := []judge.Row{{Name: record.Alone, Asked: 48, Code: judge.OtherTraffic, Refused: why}}
	for _, row := range normalRows() {
		rows = append(rows, judge.Row{Name: row.Name, Cut: row.Cut, Run: row.Run, Asked: 48, Code: judge.OtherTraffic, Refused: why})
	}
	// Rows nobody asked for carry names from the file, which can be anything.
	return append(rows,
		judge.Row{Name: "a situation with a very long name that nobody asked for é\n\tat all", Cut: -5, Code: judge.Missing,
			Refused: "the file holds a run that nobody asked for: make the run again"},
		judge.Row{Name: record.Killed, Cut: 2000000000, Code: judge.Stopped,
			Refused: "the run stopped early: (path)/" + string(bytes.Repeat([]byte("x"), 130))})
}

func price() *judge.Price {
	return &judge.Price{Normal: 310, One: 100, Ratio: 3.1, Low: 2.8, High: 3.3}
}

func refusedPrice() *judge.Price {
	return &judge.Price{Normal: 310, One: 100, Ratio: 3.1, Low: 1.8, High: 3.3, Code: judge.TooNoisy,
		Refused: "the highest ratio is over 1.5 times the lowest: stop what else is running and measure again"}
}

func printed(t *testing.T, h record.Head, rows []judge.Row, p *judge.Price) string {
	t.Helper()
	var out bytes.Buffer
	if err := Print(&out, h, rows, p); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSavedTables(t *testing.T) {
	differing := head(512)
	differing.Servers[1] = record.Server{LargestStep: 1}
	differing.Processor = ""
	differing.Command = []string{"llama-server"}
	for _, c := range []struct {
		file  string
		head  record.Head
		rows  []judge.Row
		price *judge.Price
	}{
		{"normal", head(512), normalRows(), nil},
		{"one", head(1), oneRows(), price()},
		{"refused", differing, refusedRows(), nil},
		{"noisy", head(1), oneRows()[:2], refusedPrice()},
	} {
		got := printed(t, c.head, c.rows, c.price)
		path := filepath.Join("testdata", c.file+".txt")
		if *update {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s: got\n%s\nwant\n%s", path, got, want)
		}
	}
}
