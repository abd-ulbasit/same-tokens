package record

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// fullPrice has every new field a price file may hold.
func fullPrice() Price {
	p := Price{Head: fullHead(), Switch: "-break-rule-1"}
	p.Speaks, p.Unsaid = "engine", []string{"Cached", "Lost"}
	p.Servers[0].Broken = "rule 1"
	run := fullRun()
	run.Before.Counted, run.After.Counted = &Counted{Asked: 8, Rows: 9}, &Counted{Asked: 10, Rows: 30}
	run.Answers[0].Scores, run.Answers[0].Start = []string{"00ff00ff00ff00ff"}, "1000.5"
	p.Rounds = []PriceRound{{Run: run}, {Fast: true, Run: run}}
	return p
}

func writtenPrice(t testing.TB, p Price) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := WritePrice(&b, p); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPriceFileReadsBack(t *testing.T) {
	text := writtenPrice(t, fullPrice())
	golden(t, "testdata/price.json", text)
	got, err := ReadPrice(bytes.NewReader(text))
	if err != nil || !reflect.DeepEqual(got, fullPrice()) {
		t.Errorf("read back %+v, %v", got, err)
	}
	// The other two kinds do not take it, with its new fields and keys.
	if _, err := Read(bytes.NewReader(text)); err == nil {
		t.Error("a price file was read as a table")
	}
	if _, err := ReadSpeed(bytes.NewReader(text)); err == nil {
		t.Error("a price file was read as a speed file")
	}
}

// The text to read is the one a writer without the check would write, so that
// only the check can be the reason.
func TestPriceOfAnotherServer(t *testing.T) {
	for _, speaks := range []string{"", "vllm", "Engine"} {
		p := fullPrice()
		p.Speaks = speaks
		want := `a price is of "engine" alone`
		var out bytes.Buffer
		if err := WritePrice(&out, p); err == nil || !strings.Contains(err.Error(), want) || out.Len() != 0 {
			t.Errorf("%q: writing gave %v and %d bytes", speaks, err, out.Len())
		}
		text, err := layout(p, p.Head)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := ReadPrice(bytes.NewReader(text)); err == nil || !strings.Contains(err.Error(), want) || got.Rounds != nil {
			t.Errorf("%q: reading gave %+v, %v", speaks, got, err)
		}
	}
}

func TestPriceFileIsStrict(t *testing.T) {
	good := string(writtenPrice(t, fullPrice()))
	for _, c := range []struct{ name, old, new, want string }{
		{"a key nobody knows", `"Switch":`, `"Extra":1,"Switch":`, "line"},
		{"a round's key nobody knows", `"Fast":true,`, `"Fast":true,"Extra":1,`, "line"},
		{"another format", `"Format":1`, `"Format":2`, "Format is 2"},
		{"a home path", `-break-rule-1`, "/ho" + "me/x/y", "home path"},
		{"a number below 0", `"Load":1.25`, `"Load":-1.25`, "Load is negative"},
		{"a count below 0", `"Rows":9`, `"Rows":-9`, "Rows is negative"},
	} {
		text := strings.Replace(good, c.old, c.new, 1)
		if text == good {
			t.Fatalf("%s: %q is not in the file", c.name, c.old)
		}
		_, err := ReadPrice(strings.NewReader(text))
		if err == nil || !strings.HasPrefix(err.Error(), "reading the price file: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	p := fullPrice()
	p.Rounds[0].Run.Load = -1
	var out bytes.Buffer
	if err := WritePrice(&out, p); err == nil || out.Len() != 0 {
		t.Errorf("a load below 0 was written: %v", err)
	}
}

// Whatever ReadPrice accepts, WritePrice gives back byte for byte, and it is of
// our engine.
func FuzzReadPrice(f *testing.F) {
	other := fullPrice()
	other.Speaks = "vllm"
	text, err := layout(other, other.Head)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(text)
	seeds(f, writtenPrice(f, fullPrice()), writtenPrice(f, Price{Head: Head{Format: 1, Speaks: "engine"}}))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := ReadPrice(bytes.NewReader(data))
		if err != nil {
			return
		}
		if again := writtenPrice(t, p); !bytes.Equal(again, data) || p.Speaks != "engine" {
			t.Errorf("accepted %q, writes %q", data, again)
		}
	})
}
