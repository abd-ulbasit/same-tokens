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

// The rows of the saved tables come from judge, so that each table is one that
// can occur.
func TestSavedTables(t *testing.T) {
	apart, control, alone, mixed := small(1), small(512), small(512), small(512)
	control.Runs[1].Answers[0].Tokens = []int{10, 11, 99, 13}
	alone.Runs[0].After.Read++
	// A different thing is wrong with each situation. The runs stand in the order
	// of small: alone twice, together twice, too little memory, finished twice.
	mixed.Runs[2].Answers[0].Cached = 2
	mixed.Runs[3].After.Calls = mixed.Runs[3].Before.Calls + 12
	mixed.Runs[4].After.Pushed, mixed.Runs[4].After.Lost = 0, 0
	mixed.Runs[5].Problem = "time limit of 10m0s for one answer"
	mixed.Runs[6].After.Read++
	mixed.Kills[0].Signal = 0
	for _, c := range []struct {
		file   string
		record record.Record
		price  *judge.Price
	}{
		{"normal", small(512), nil},
		{"one", apart, price()},
		{"noisy", apart, refusedPrice()},
		{"control", control, nil},
		{"alone", alone, nil},
		{"refused", mixed, nil},
	} {
		got := printed(t, c.record.Head, judge.Table(c.record), c.price)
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
