package report

import (
	"bytes"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// togetherRun is fullRun with what a run of several requests at once adds. The
// second step is empty: nobody had a row in it.
func togetherRun() Run {
	r := fullRun()
	r.Broken, r.Together, r.Blocks = "rule 1", 8, 32
	r.Counted = Counted{Steps: 2, Rows: 34}
	r.Steps = [][][3]int{{{1, 0, 16}, {2, 0, 16}}, {}, {{2, 16, 1}, {1, 16, 1}}}
	return r
}

func togetherAsk() Ask {
	a := fullAsk()
	a.Arrives = []int{0, 2}
	return a
}

// The end of a run: the new keys, and one step on a line.
const togetherEnd = `"numbers":[1]}],
"broken":"rule 1",
"together":8,
"blocks":32,
"counted":{"steps":2,"rows":34},
"steps":[
[[1,0,16],[2,0,16]],
[],
[[2,16,1],[1,16,1]]]}
`

func TestLayoutTogether(t *testing.T) {
	if got := string(writtenRun(t, togetherRun())); !strings.HasSuffix(got, togetherEnd) {
		t.Errorf("run:\n%s", got)
	}
	ask := `{"length":64,
"questions":[
[19556],
[1,2]],
"watch":[
{"question":1,"position":0},
{"question":2,"position":1}],
"arrives":[0,2]}
`
	if got := string(writtenAsk(t, togetherAsk())); got != ask {
		t.Errorf("ask:\n%s", got)
	}
}

func TestReadGivesTheNewFields(t *testing.T) {
	r, err := ReadRun(bytes.NewReader(writtenRun(t, togetherRun())))
	if err != nil || !reflect.DeepEqual(r, togetherRun()) {
		t.Errorf("run: %+v, %v", r, err)
	}
	a, err := ReadAsk(bytes.NewReader(writtenAsk(t, togetherAsk())))
	if err != nil || !reflect.DeepEqual(a, togetherAsk()) {
		t.Errorf("ask: %+v, %v", a, err)
	}
}

// No steps at all and an empty list of steps are the same to the program: the
// file then has no key. A step with nothing in it is a step, and stays.
func TestEmptySteps(t *testing.T) {
	r := fullRun()
	r.Steps = [][][3]int{}
	if got := writtenRun(t, r); !bytes.Equal(got, writtenRun(t, fullRun())) {
		t.Errorf("an empty list of steps: %s", got)
	}
	for _, step := range [][][3]int{nil, {}} {
		r.Steps = [][][3]int{step}
		text := writtenRun(t, r)
		got, err := ReadRun(bytes.NewReader(text))
		if !bytes.HasSuffix(text, []byte("\"steps\":[\n[]]}\n")) || err != nil || len(got.Steps) != 1 {
			t.Errorf("one empty step: %s %v %v", text, got.Steps, err)
		}
	}
}

func TestReadRunRefusesTheNewFields(t *testing.T) {
	read := func(s string) error { _, err := ReadRun(strings.NewReader(s)); return err }
	refuses(t, writtenRun(t, togetherRun()), read, []broken{
		{"empty broken", `"rule 1"`, `""`, "line 11, byte"},
		{"unknown broken", `"rule 1"`, `"rule 2"`, `broken is "rule 2"`},
		{"together 0", `"together":8`, `"together":0`, "line 12, byte 2"},
		{"blocks null", `"blocks":32`, `"blocks":null`, "line 13, byte 2"},
		{"wrong order", "\"together\":8,\n\"blocks\":32", "\"blocks\":32,\n\"together\":8", "line 12, byte 2"},
		{"counted empty", `{"steps":2,"rows":34}`, `{"steps":0,"rows":0}`, "line 14, byte"},
		{"counted without rows", `,"rows":34`, ``, "line 14, byte"},
		{"misspelled key", `"steps":[`, `"Steps":[`, "line 15, byte 2"},
		{"doubled key", `"steps":[`, `"steps":[],"steps":[`, "line 15, byte"},
		{"two parts", `[2,0,16]`, `[2,0]`, "line 16, byte"},
		{"four parts", `[2,0,16]`, `[2,0,16,1]`, "line 16, byte"},
		{"no parts", `[2,0,16]`, `[]`, "line 16, byte"},
		{"null number in a step", `[2,0,16]`, `[2,null,16]`, "line 16, byte"},
		{"null step", "[],\n", "null,\n", "line 17, byte 1"},
		{"empty step left out of its line", "[],\n", "[],", "line 17, byte"},
		{"too large", `[2,0,16]`, `[2,0,1e30]`, "cannot unmarshal number 1e30 into"},
	})
	empty := strings.TrimSuffix(string(writtenRun(t, fullRun())), "}\n")
	for name, c := range map[string]string{"empty steps": `[]`, "null steps": `null`} {
		err := read(empty + ",\n\"steps\":" + c + "}\n")
		if err == nil || !strings.Contains(err.Error(), "line 10, byte") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReadAskRefusesArrives(t *testing.T) {
	read := func(s string) error { _, err := ReadAsk(strings.NewReader(s)); return err }
	refuses(t, writtenAsk(t, togetherAsk()), read, []broken{
		{"empty", `[0,2]`, `[]`, "line 7, byte"},
		{"null", `[0,2]`, `null`, "line 7, byte"},
		{"null step number", `[0,2]`, `[0,null]`, "line 8, byte"},
		{"misspelled", `"arrives"`, `"arrive"`, "line 7, byte"},
	})
}

func TestWriteRefusesBroken(t *testing.T) {
	r := fullRun()
	r.Broken = `rule 1","threads`
	var b bytes.Buffer
	if err := WriteRun(&b, r); err == nil || !strings.Contains(err.Error(), "broken is") || b.Len() != 0 {
		t.Errorf("got %v and %d bytes", err, b.Len())
	}
}

// The runs kept in the repository were written before the new fields.
func TestKeptRunsAreWrittenBackByteForByte(t *testing.T) {
	files, err := filepath.Glob("../../docs/evidence/*/*.json")
	// The prices and the tables of vLLM there are files of internal/record, and its test reads them.
	files = slices.DeleteFunc(files, func(name string) bool {
		folder := filepath.Base(filepath.Dir(name))
		return folder == "price" || folder == "vllm"
	})
	if err != nil || len(files) < 9 {
		t.Fatalf("found %d kept runs: %v", len(files), err)
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ReadRun(bytes.NewReader(data))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !bytes.Equal(writtenRun(t, r), data) {
			t.Errorf("%s: written back differently", name)
		}
	}
}

// Lists are as reading gives them: without omitempty never nil, with it nil when
// there is nothing in them.
func randomRun(random *rand.Rand) Run {
	r := Run{SHA256: sha, Threads: random.IntN(9), LargestStep: random.IntN(99), Load: random.Float64(),
		Answers: []Answer{}, Values: []Values{}}
	for range random.IntN(3) {
		r.Answers = append(r.Answers, Answer{Tokens: []int{random.IntN(9)}, Fingerprints: []string{print1}})
	}
	if random.IntN(2) == 0 {
		r.Broken = "rule 1"
	}
	r.Together, r.Blocks = random.IntN(3), random.IntN(3)
	r.Counted = Counted{Steps: random.IntN(2), Rows: random.IntN(2)}
	for range random.IntN(6) {
		step := [][3]int{}
		for range random.IntN(4) {
			step = append(step, [3]int{random.IntN(99) - 1, random.IntN(99), random.IntN(17)})
		}
		r.Steps = append(r.Steps, step)
	}
	return r
}

func TestRandomRunsComeBack(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	for i := range 2000 {
		want := randomRun(random)
		text := writtenRun(t, want)
		got, err := ReadRun(bytes.NewReader(text))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d, run %d: %+v became %+v, %v\n%s", seed, i, want, got, err, text)
		}
		ask := togetherAsk()
		ask.Arrives = nil
		for range random.IntN(4) {
			ask.Arrives = append(ask.Arrives, random.IntN(99))
		}
		a, err := ReadAsk(bytes.NewReader(writtenAsk(t, ask)))
		if err != nil || !reflect.DeepEqual(a, ask) {
			t.Fatalf("seed %d, ask %d: %+v became %+v, %v", seed, i, ask, a, err)
		}
	}
}

// A real log has hundreds of steps and several requests in one, far more than
// the small examples above. A log that was cut short would still look right.
func TestALogOfRealSizeComesBack(t *testing.T) {
	r := togetherRun()
	r.Steps = nil
	for i := range 1000 {
		step := [][3]int{}
		for q := range i % 9 { // 0 to 8 entries
			step = append(step, [3]int{q + 1, i, q + 1})
		}
		r.Steps = append(r.Steps, step)
	}
	got, err := ReadRun(bytes.NewReader(writtenRun(t, r)))
	if err != nil || !reflect.DeepEqual(got, r) {
		t.Errorf("wrote %d steps, read %d, %v", len(r.Steps), len(got.Steps), err)
	}
}
