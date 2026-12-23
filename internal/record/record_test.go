package record

import (
	"bytes"
	"flag"
	"os"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "write testdata again, after a change of layout on purpose")

// fullHead, fullRun and fullRecord set every field, each to a value that is not
// its zero value somewhere in the example.
func fullHead() Head {
	return Head{
		Format: 1, System: "darwin/arm64", Processor: "Apple M1 Pro",
		Command:         []string{"llama-server", "-m", "q8_0.gguf", "--port", "{port}", "-c", "{memory}", "-ub", "{limit}"},
		Files:           []File{{Name: "llama-server", SHA256: "aa11"}, {Name: "q8_0.gguf", SHA256: "bb22"}},
		QuestionsSHA256: "cc33", Questions: 2, Length: 4,
		Servers: []Server{{Start: "1000.5", Memory: 4096, Limit: 512, Build: "build 13647", Info: "system_info: <a & b> | [] : {\"x\"} \\ é",
			Backend: "libggml-cpu.so", LargestStep: 512, SharedMemory: true, Streams: 1}},
	}
}

func fullRun() Run {
	return Run{
		Situation: Finished, Cut: 2, Load: 1.25, Seconds: 3.5,
		Before:  Counters{Start: "1000.5", Calls: 1, Read: 2, Cached: 3, Written: 4, Pushed: 5, Lost: 6, Drafts: 7},
		After:   Counters{Start: "1000.5", Calls: 11, Read: 12, Cached: 13, Written: 14, Pushed: 15, Lost: 16, Drafts: 17},
		Answers: []Answer{{Question: 1, Sent: []int{5, 6, 7, 8}, Tokens: []int{9, 10}, Cached: 3}, {Question: 2, Sent: []int{11}, Tokens: []int{0}}},
		Problem: "time limit",
	}
}

func fullRecord() Record {
	return Record{
		Head: fullHead(),
		Cuts: []int{2, 3},
		Runs: []Run{fullRun(), {Situation: Alone, Answers: []Answer{{Question: 1, Sent: []int{5}, Tokens: []int{6}}}}},
		Kills: []Kill{
			{Question: 1, Cut: 2, Start: "1000.5", Received: []int{9, 10, 11}, Counts: []int{1, 2, 3}, Cached: 1, Final: true, Signal: 9, PortClosed: true,
				Before: fullRun().Before, After: fullRun().After,
				Rest: Answer{Question: 1, Sent: []int{5, 9, 10}, Tokens: []int{11, 12}, Cached: 2}, Problem: "no second server"},
			// A process that was not ended by a signal may be recorded as -1.
			{Question: 2, Cut: 3, Signal: -1},
		},
	}
}

func fullSpeed() Speed {
	return Speed{Head: fullHead(), Rounds: []Round{{Limit: 512, Run: fullRun()}, {Limit: 1, Run: fullRun()}}}
}

// golden compares what was written with a file in testdata, so that the layout
// cannot change unnoticed.
func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("layout differs from %s, got:\n%s", path, got)
	}
}

func written(t testing.TB, r Record) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Write(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writtenSpeed(t testing.TB, s Speed) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := WriteSpeed(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestWriteThenRead(t *testing.T) {
	empty := Head{Format: 1}
	for name, r := range map[string]Record{
		"full":                    fullRecord(),
		"nothing":                 {Head: empty},
		"no kills":                {Head: fullHead(), Runs: []Run{fullRun()}},
		"no runs":                 {Head: fullHead(), Kills: fullRecord().Kills},
		"run without answers":     {Head: empty, Runs: []Run{{Situation: Alone}}},
		"answer without a token":  {Head: empty, Runs: []Run{{Answers: []Answer{{Question: 1}}}}},
		"kill that got nothing":   {Head: empty, Kills: []Kill{{Question: 1}}},
		"text that looks special": {Head: empty, Runs: []Run{{Problem: `null [] "Answers": [{ \ufffd ` + "\n\u2028\ufffd"}}},
	} {
		got, err := Read(bytes.NewReader(written(t, r)))
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%s: read back %+v, %v; want %+v", name, got, err, r)
		}
	}
	for name, s := range map[string]Speed{"full": fullSpeed(), "no rounds": {Head: empty}} {
		got, err := ReadSpeed(bytes.NewReader(writtenSpeed(t, s)))
		if err != nil || !reflect.DeepEqual(got, s) {
			t.Errorf("speed %s: read back %+v, %v; want %+v", name, got, err, s)
		}
	}
}

func TestLayout(t *testing.T) {
	golden(t, "testdata/record.json", written(t, fullRecord()))
	golden(t, "testdata/speed.json", writtenSpeed(t, fullSpeed()))
}

// Every answer and every kill is one whole line, so that a person can find it.
func TestOneLineEach(t *testing.T) {
	lines := bytes.Split(written(t, fullRecord()), []byte("\n"))
	whole := 0
	for _, line := range lines {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte(`{"Question": `)) && (bytes.HasSuffix(line, []byte("}")) || bytes.HasSuffix(line, []byte("},"))) {
			whole++
		}
	}
	if whole != 5 {
		t.Errorf("%d answers and kills stand on a line of their own, want 5", whole)
	}
}
