package gate

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestEnginePins(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../questions/48-apart.json")
	if err != nil {
		t.Fatal(err)
	}
	var asked []record.Answer
	for q, tokens := range apartQuestions() {
		asked = append(asked, record.Answer{Question: q + 1, Sent: tokens})
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != engineAsks.sum || got != apartSum {
		t.Errorf("questions/48-apart.json has sha256 %s, the gate expects %s", got, engineAsks.sum)
	}
	if got := sentSum(asked); got != engineAsks.sent {
		t.Errorf("the questions as sent have sum %s, the gate expects %s", got, engineAsks.sent)
	}
	for _, path := range []string{"../../reference/tokens.json", "../../reference/fingerprints.json", "../engine/sizes.go"} {
		if text, err := os.ReadFile(path); err != nil || !strings.Contains(string(text), `"`+engineModelSHA256+`"`) {
			t.Errorf("%s does not name the model %s: %v", path, engineModelSHA256, err)
		}
	}
	if engineMemory != 256 || engineLowMemory != 80 {
		t.Errorf("the memory is %d and %d", engineMemory, engineLowMemory)
	}
	if len(reference()) != 7 {
		t.Errorf("the reference has %d of the seven questions", len(reference()))
	}
}

// honestEngine are the files of one folder, made once: a record is big.
func honestEngine(folder string) engineResults {
	files := engineResults{}
	for name, r := range map[string]record.Record{
		"safe": engineRecord(folder, "", []int{32, 64, 96}), "fast": engineRecord(folder, "rule 1", []int{64}),
	} {
		files[name] = &engineResult{path: folder + "/" + name + ".json", head: r.Head, record: r}
	}
	p := enginePrice(folder)
	files["price"] = &engineResult{path: folder + "/price.json", head: p.Head, price: p}
	return files
}

// sharedReference is read once for all cases. The gate only reads it.
var sharedReference = sync.OnceValue(func() outside {
	var p problems
	ref := readReference("../../reference", &p)
	if len(p) > 0 {
		panic(join(p))
	}
	return ref
})

// decided is what the gate says about the files of one folder.
func decided(t *testing.T, folder string, files engineResults) ([]string, error) {
	t.Helper()
	var p problems
	notes := decideEngine(folder, files, sharedReference(), &p)
	return notes, join(p)
}

func TestEngineHonest(t *testing.T) {
	t.Parallel()
	for _, folder := range []string{"engine-mac", "engine-runner"} {
		notes, err := decided(t, folder, honestEngine(folder))
		problemsAre(t, err, nil)
		// Without a reference that was read, nothing is held against it.
		var p problems
		decideEngine(folder, honestEngine(folder), nil, &p)
		problemsAre(t, join(p), nil)
		// The rows of the fast path that the gate asks nothing of are printed.
		want := folder + `/fast.json: the row "alone, again": 0 of 48 changed, 0 with other scores`
		cut := folder + `/fast.json: the row "killed", cut 64: 0 of 48 changed, 0 with other scores`
		if len(notes) != 4 || notes[0] != want || notes[3] != cut {
			t.Errorf("%s: notes %q", folder, notes)
		}
	}
}

// inHead plants the same in the head of every file named.
func inHead(plant func(h *record.Head), names ...string) func(engineResults) {
	return func(files engineResults) {
		for _, name := range names {
			f := files[name]
			plant(&f.head)
			f.record.Head, f.price.Head = f.head, f.head
		}
	}
}

func everyServer(plant func(s *record.Server), names ...string) func(engineResults) {
	return inHead(func(h *record.Head) {
		for i := range h.Servers {
			plant(&h.Servers[i])
		}
	}, names...)
}

type enginePlant struct {
	name, folder string
	plant        func(engineResults)
	want         []string
}

// madeOnly asks what is fixed in advance, without the judge: a table of 144 kills
// takes it a while, and its refusals would hide whether a rule of the gate works.
func madeOnly(t *testing.T, folder string, files engineResults) error {
	t.Helper()
	var p problems
	f, _ := findEngineFolder(folder)
	for _, d := range engineDesign {
		if files[d.name] != nil {
			engineMade(files[d.name], d, f, &p)
		}
	}
	oneProgram(files, &p)
	return join(p)
}

// outsideOnly is point 5 alone.
func outsideOnly(t *testing.T, folder string, files engineResults) error {
	t.Helper()
	var p problems
	f, _ := findEngineFolder(folder)
	sharedReference().hold(files["safe"], f, &p)
	return join(p)
}

func all5(t *testing.T, folder string, files engineResults) error {
	t.Helper()
	_, err := decided(t, folder, files)
	return err
}

// runEngine holds each case to its problems, in order. Only problems that hold the
// words are looked at, when words is given: a plant often trips the judge too.
func runEngine(t *testing.T, check func(*testing.T, string, engineResults) error, words string, cases []enginePlant) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := honestEngine(c.folder)
			c.plant(files)
			err := check(t, c.folder, files)
			var p problems
			if err != nil {
				for _, one := range err.(interface{ Unwrap() []error }).Unwrap() {
					if strings.Contains(one.Error(), words) {
						p = append(p, one)
					}
				}
			}
			problemsAre(t, join(p), c.want)
		})
	}
}

const (
	msafe  = "engine-mac/safe.json: "
	mfast  = "engine-mac/fast.json: "
	mprice = "engine-mac/price.json: "
)

