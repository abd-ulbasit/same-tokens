package report

import (
	"bytes"
	"io"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	sha    = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	print1 = "858aadf5f0978ed9"
)

// hard are the numbers most likely to come back changed.
var hard = []float32{
	0, float32(math.Copysign(0, -1)), math.SmallestNonzeroFloat32, -math.SmallestNonzeroFloat32,
	math.MaxFloat32, -math.MaxFloat32, 0x1p-126, -1.32153555e-05, // needs 9 digits
	1.0 / 3, 0x1.fffffep-1, 16777217, 1e21, 1e-7,
}

func fullRun() Run {
	return Run{SHA256: sha, Threads: 4, LargestStep: 7, Load: 1.25,
		Answers: []Answer{
			{Tokens: []int{9, 0}, Fingerprints: []string{print1, "0000000000000000"}, First: 0.5, Last: 2},
			{Tokens: []int{3}, Fingerprints: []string{print1}, First: 1, Last: 1},
		},
		Values: []Values{
			{Question: 1, Part: "embed", Layer: -1, Every: 1, Largest: 2, Numbers: []float32{-2, 0.5}},
			{Question: 2, Position: 3, Part: "layer", Layer: 29, Every: 1, Largest: 1, Numbers: []float32{1}},
		},
	}
}

func fullAsk() Ask {
	return Ask{Length: 64, Questions: [][]int{{19556}, {1, 2}}, Watch: []Place{{Question: 1}, {Question: 2, Position: 1}}}
}

func writtenRun(t testing.TB, r Run) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := WriteRun(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writtenAsk(t testing.TB, a Ask) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := WriteAsk(&b, a); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The layout is part of the form, so it cannot change unnoticed.
func TestLayout(t *testing.T) {
	run := `{"sha256":"` + sha + `",
"threads":4,
"largest_step":7,
"load":1.25,
"answers":[
{"tokens":[9,0],"fingerprints":["858aadf5f0978ed9","0000000000000000"],"first":0.5,"last":2},
{"tokens":[3],"fingerprints":["858aadf5f0978ed9"],"first":1,"last":1}],
"values":[
{"question":1,"position":0,"part":"embed","layer":-1,"every":1,"largest":2,"numbers":[-2,0.5]},
{"question":2,"position":3,"part":"layer","layer":29,"every":1,"largest":1,"numbers":[1]}]}
`
	ask := `{"length":64,
"questions":[
[19556],
[1,2]],
"watch":[
{"question":1,"position":0},
{"question":2,"position":1}]}
`
	if got := string(writtenRun(t, fullRun())); got != run {
		t.Errorf("run:\n%s", got)
	}
	if got := string(writtenAsk(t, fullAsk())); got != ask {
		t.Errorf("ask:\n%s", got)
	}
}

func TestReadGivesWhatWasWritten(t *testing.T) {
	r, err := ReadRun(bytes.NewReader(writtenRun(t, fullRun())))
	if err != nil || !reflect.DeepEqual(r, fullRun()) {
		t.Errorf("run: %+v, %v", r, err)
	}
	a, err := ReadAsk(bytes.NewReader(writtenAsk(t, fullAsk())))
	if err != nil || !reflect.DeepEqual(a, fullAsk()) {
		t.Errorf("ask: %+v, %v", a, err)
	}
}

// Equal values are not enough: -0 equals 0.
func TestNumbersComeBackBitForBit(t *testing.T) {
	r := fullRun()
	r.Values[0].Numbers = hard
	r.Values[0].Largest = math.SmallestNonzeroFloat32
	r.Values[1].Largest = float32(math.Copysign(0, -1))
	r.Load, r.Answers[0].First = math.SmallestNonzeroFloat64, math.MaxFloat64
	got, err := ReadRun(bytes.NewReader(writtenRun(t, r)))
	if err != nil {
		t.Fatal(err)
	}
	bits := func(x []float32) (b []uint32) {
		for _, v := range x {
			b = append(b, math.Float32bits(v))
		}
		return b
	}
	for i, v := range r.Values {
		if !slices.Equal(bits(got.Values[i].Numbers), bits(v.Numbers)) ||
			math.Float32bits(got.Values[i].Largest) != math.Float32bits(v.Largest) {
			t.Errorf("values %d: wrote %v, read %v", i, v, got.Values[i])
		}
	}
	if got.Load != r.Load || got.Answers[0].First != r.Answers[0].First {
		t.Errorf("seconds: %v %v", got.Load, got.Answers[0].First)
	}
}

// Few float32 need all nine digits, so chosen numbers are not enough.
func TestRandomNumbersComeBackBitForBit(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	var want []uint32
	var numbers []float32
	for len(want) < 20000 {
		bits := random.Uint32()
		x := math.Float32frombits(bits)
		if !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) {
			want, numbers = append(want, bits), append(numbers, x)
		}
	}
	r := fullRun()
	r.Values[0].Numbers = numbers
	got, err := ReadRun(bytes.NewReader(writtenRun(t, r)))
	if err != nil || len(got.Values[0].Numbers) != len(want) {
		t.Fatalf("seed %d: %v", seed, err)
	}
	for i, x := range got.Values[0].Numbers {
		if math.Float32bits(x) != want[i] {
			t.Fatalf("seed %d: number %d: wrote bits %08x, read %08x", seed, i, want[i], math.Float32bits(x))
		}
	}
}

// Other packages go by these names and this order.
func TestParts(t *testing.T) {
	want := []string{"embed", "normalize 1", "query", "key", "value", "attention",
		"normalize 2", "think", "layer", "normalize 3", "scores"}
	if !slices.Equal(Parts, want) {
		t.Errorf("Parts is %q", Parts)
	}
}

// A list with nothing in it may be nil in the program. In the file it is [].
func TestEmptyLists(t *testing.T) {
	got := string(writtenRun(t, Run{SHA256: sha}))
	if strings.Contains(got, "null") || !strings.Contains(got, `"values":[]`) {
		t.Errorf("%s", got)
	}
	if _, err := ReadRun(strings.NewReader(got)); err != nil {
		t.Error(err)
	}
	ask := writtenAsk(t, Ask{Questions: [][]int{nil, {}, nil}})
	if _, err := ReadAsk(bytes.NewReader(ask)); err != nil || strings.Contains(string(ask), "null") {
		t.Errorf("%s: %v", ask, err)
	}
}

// 16 answers of 64 tokens: each answer has one line, and the head stays short.
func TestAThousandFingerprints(t *testing.T) {
	r := Run{SHA256: sha}
	for range 16 {
		a := Answer{Tokens: make([]int, 64)}
		for range 64 {
			a.Fingerprints = append(a.Fingerprints, print1)
		}
		r.Answers = append(r.Answers, a)
	}
	text := writtenRun(t, r)
	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	answers := 0
	for _, line := range lines {
		if strings.HasPrefix(line, `{"tokens":`) {
			answers++
		}
	}
	if answers != 16 || len(lines) != 16+6 {
		t.Errorf("%d answer lines of %d", answers, len(lines))
	}
	if !bytes.Equal(text, writtenRun(t, r)) {
		t.Error("two writes differ")
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

func TestFailingWriter(t *testing.T) {
	if err := WriteRun(fullDisk{}, fullRun()); err == nil || !strings.Contains(err.Error(), "writing the run file") {
		t.Errorf("run: %v", err)
	}
	if err := WriteAsk(fullDisk{}, fullAsk()); err == nil || !strings.Contains(err.Error(), "writing the ask file") {
		t.Errorf("ask: %v", err)
	}
}
