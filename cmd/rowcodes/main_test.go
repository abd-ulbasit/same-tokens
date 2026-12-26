package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// A table of milestone 1: some of its rows have changed answers, all count.
const kept = "../../results/mac/q8_0-normal.json"

// A name of a row, then one word, or the words of what stopped something. No count of answers can stand in the
// first kind of line.
var line = regexp.MustCompile(`^([a-z][a-z ,]*(, cut (32|64|96))?(, run [1-9])? *\t(counts|[a-z]+(-[a-z]+)*)|why\t.+)$`)

func codes(t *testing.T, path string) []string {
	t.Helper()
	var out, errs strings.Builder
	if status := run([]string{path}, &out, &errs); status != 0 {
		t.Fatalf("exit %d: %s", status, errs.String())
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	for _, l := range lines {
		if !line.MatchString(l) {
			t.Errorf("a line that could hold more than a name and a code: %q", l)
		}
	}
	return lines
}

func TestRowsThatCount(t *testing.T) {
	for _, l := range codes(t, kept) {
		if !strings.HasSuffix(l, "\tcounts") {
			t.Errorf("want counts: %q", l)
		}
	}
}

// spoiled is the kept table, changed, in a file of its own.
func spoiled(t *testing.T, change func(*record.Record)) string {
	t.Helper()
	file, err := os.Open(kept)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	r, err := record.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	change(&r)
	path := filepath.Join(t.TempDir(), "spoiled.json")
	written, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := record.Write(written, r); err != nil {
		t.Fatal(err)
	}
	if err := written.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// A number in an answer stands for all that a rehearsal must not give away.
const planted = 424242

func TestARefusedRowGivesItsCodeAndWhy(t *testing.T) {
	path := spoiled(t, func(r *record.Record) {
		last := &r.Runs[len(r.Runs)-1]
		last.Answers[0].Tokens[0] = planted
		last.Problem = "time limit of 10m0s\nwas reached"
		r.Runs[len(r.Runs)-2].Problem = "time limit of 10m0s was reached"
	})
	got := strings.Join(codes(t, path), "\n")
	if !strings.Contains(got, "\tstopped") {
		t.Errorf("no row says stopped:\n%s", got)
	}
	if n := strings.Count(got, "why\ttime limit of 10m0s was reached"); n != 1 {
		t.Errorf("the words stand %d times, want once:\n%s", n, got)
	}
	if strings.Contains(got, strconv.Itoa(planted)) {
		t.Errorf("a number of an answer is printed:\n%s", got)
	}
}

// why is the line that is printed for one kill that was stopped by these words,
// which are cleaned before they are stored, as for a real run.
func why(t *testing.T, problem string) string {
	t.Helper()
	path := spoiled(t, func(r *record.Record) {
		r.Kills = append(r.Kills, record.Kill{Question: 1, Cut: 32, Problem: record.Clean(problem)})
	})
	lines := codes(t, path)
	return lines[len(lines)-1]
}

// The refusal of the real vLLM that a rehearsal did not say.
const refusal = `{"error":{"message":"1 validation error:\n  Unsupported Media Type: Only 'application/json' is allowed",` +
	`"type":"BadRequestError","param":null,"code":400}}`

func TestARefusalOfTheServerIsShown(t *testing.T) {
	long := refusal[:len(refusal)-1] + `,"more":"` + strings.Repeat("x", 300) + `"}`
	for name, body := range map[string]string{
		"whole": refusal, "cut at 200": long,
	} {
		words := "HTTP 400 Bad Request: " + client.Short([]byte(body))
		// Cleaning takes the line break of the reply for a path. The rest stays.
		if got := why(t, words); got != "why\t"+record.Clean(words) || !strings.Contains(got, "Only 'application/json' is allowed") {
			t.Errorf("%s: got %q\nwant the words as they were stored: %q", name, got, record.Clean(words))
		}
	}
}

// hiddenAs asks that of the words only what stands outside the quotes is left.
func hiddenAs(t *testing.T, piece string) {
	t.Helper()
	got := why(t, "the reply was cut off: EOF, after "+client.Short([]byte(piece)))
	want := regexp.MustCompile(`^why\tthe reply was cut off: EOF, after \([0-9]+ bytes, not shown\)( and more, [0-9]+ bytes)?$`)
	if !want.MatchString(got) {
		t.Errorf("of %q is shown: %q", piece, got)
	}
}

func TestAnEventWithOnlyTokenIDsIsNotShown(t *testing.T) {
	hiddenAs(t, `data: {"token_ids":[424242]}`)
}

func TestNoWordOfAnAnswerIsShownWhereverTheReplyIsCut(t *testing.T) {
	const reply = `{"choices":[{"text":"He said, \"hello there\" and","token_ids":[424242,515151]}]}`
	for cut := 1; cut <= len(reply); cut++ {
		for _, body := range []string{reply[:cut], reply[strings.Index(reply, "He"):][:min(cut, 40)]} {
			// Without a file for each cut: that took half a minute.
			stored := record.Clean("the reply was cut off: EOF, after " + client.Short([]byte(body)))
			got := strings.Join(problems(record.Record{Kills: []record.Kill{{Problem: stored}}}), "\n")
			if !strings.HasPrefix(got, "the reply was cut off: EOF, after (") {
				t.Errorf("cut at %d: %q, want our own words and then a size", cut, got)
			}
			for _, word := range []string{"said", "hello", "there", "424", "515"} {
				if strings.Contains(got, word) {
					t.Errorf("cut at %d, of %q is shown: %q", cut, body, got)
				}
			}
		}
	}
}

func TestANumberThatDidNotFitAndAnUnpairedQuoteAreNotShown(t *testing.T) {
	for words, want := range map[string]string{
		"json: cannot unmarshal number 424242.5 into Go value": "json: cannot unmarshal number (not shown) into Go value",
		"json: cannot unmarshal number -424242 into Go value":  "json: cannot unmarshal number (not shown) into Go value",
		`it said "424242 and no more`:                          "it said (19 bytes, not shown)",
		`it said "`:                                            "it said (1 bytes, not shown)",
	} {
		if got := why(t, words); got != "why\t"+want {
			t.Errorf("of %q: got %q, want %q", words, got, want)
		}
	}
}

func TestWhatIsNoRefusalIsNotShown(t *testing.T) {
	for _, piece := range []string{
		`{"id":"cmpl-1","object":"text_completion","created":1,"model":"m",`, // cut before "choices"
		`{"error":null,"choices":[{"index":0}]}`,
		`{"error":null,"token_ids":[424242]}`,
		`{"error":null,"text":"424242"}`,
		`"text":"say \"424242\""}`,
		"424242 is not JSON at all",
		// A refusal too, but cleaning leaves it unreadable, so it stays hidden.
		`{"error":{"message":"say \"424242\""}}`,
	} {
		hiddenAs(t, piece)
	}
}

// An answer can hold the word of a refusal. Two quoted texts in one error are one
// piece here, and not one text: what they say together is not known.
func TestAnAnswerIsNotTakenForARefusal(t *testing.T) {
	first := client.Short([]byte(`the answer, cut after "error`))
	second := client.Short([]byte("424242"))
	got := problems(record.Record{Kills: []record.Kill{{Problem: record.Clean(first + " and then " + second)}}})
	if len(got) != 1 || !regexp.MustCompile(`^\([0-9]+ bytes, not shown\)$`).MatchString(got[0]) {
		t.Errorf("shown: %q", got)
	}
}

func TestWhatItCannotRead(t *testing.T) {
	for _, args := range [][]string{nil, {"a", "b"}, {"no-such-file"}, {"main.go"}} {
		var out, errs strings.Builder
		if status := run(args, &out, &errs); status != 2 || out.Len() != 0 || errs.Len() == 0 {
			t.Errorf("%v: exit %d, out %q, errors %q", args, status, out.String(), errs.String())
		}
	}
}
