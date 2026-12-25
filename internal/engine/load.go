// Package engine turns rows into scores: it loads a model and takes any number
// of tokens, each with its position and the blocks of its own beginning, through
// the model in one step. It exists so that there is one way to do each sum,
// whatever tokens are calculated together, unless somebody sets BreakRule1: see
// "How a score is made" in docs/milestones/2.md, which this code follows step by
// step.
//
// If it were wrong, the answers would be another model's, and many would still
// look right. Or the scores would depend on who else is in the step, which is
// what this project is built to prevent.
package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/sums"
)

// Model is a loaded model. It is used by one goroutine at a time; Step starts its
// own.
type Model struct {
	// BreakRule1 makes the engine break its own rule on purpose. Rule 1 of
	// docs/PRD.md says that each sum is added in one order, whatever tokens are
	// calculated together. With this set, every multiplication by the model's
	// weights goes through sums.MultiplyFast, where that order depends on how many
	// rows are in the step and on a row's place, not on which rows they are. (For
	// the scores it is the rows that ask for them.) So the bits of one request may
	// depend on who else is in the step. It is here so that the checks have
	// something that they must catch. It is false unless somebody sets it, and is
	// not to be changed while a step runs.
	BreakRule1 bool
	// Steps and Rows are what Step has calculated since Load: the calls, and the
	// rows in them. A call of no rows, one that is refused and one that panics
	// are not counted. The engine counts itself because the judge holds these
	// against the log of steps: an engine that calculates each request in a call
	// of its own would otherwise look like one that works on several at once.
	Steps, Rows int

	sizes    Sizes
	tokens   []float32 // one stored row per token, also what the scores are made with
	last     []float32 // weights of the last normalize
	layers   []layer
	cos, sin []float32 // HeadWidth/2 numbers per position, to turn queries and keys
	divisor  float32   // the square root of HeadWidth
}

// layer holds the weights of one layer.
type layer struct {
	first, query, key, value, out []float32 // the half that looks back
	second, gate, up, down        []float32 // the half that thinks
}

// stored is what the header of a safetensors file says about one tensor.
type stored struct {
	Shape   []int  `json:"shape"`
	Offsets [2]int `json:"data_offsets"` // bytes, counted from the end of the header
}

// Load reads the model file at path, which must be the one whose sha256 s.File
// names, and takes exactly the tensors that s asks for. A tensor that is missing,
// extra, of another shape or not finite is refused.
func Load(path string, s Sizes) (*Model, error) {
	file, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("engine: reading the model: %w", err)
	}
	// Before a single byte is used: what follows trusts the file, and does not
	// check its offsets or its number type. These very bytes are then used; the
	// file is not opened again, so nobody can exchange it in between.
	if sum := fmt.Sprintf("%x", sha256.Sum256(file)); sum != s.File {
		return nil, fmt.Errorf("engine: model file %s has sha256 %s, want %s", path, sum, s.File)
	}
	// 8 bytes give the length of the header in JSON, then come the numbers.
	end := 8 + binary.LittleEndian.Uint64(file)
	var found map[string]stored
	if err := json.Unmarshal(file[8:end], &found); err != nil {
		return nil, fmt.Errorf("engine: reading the header of %s: %w", path, err)
	}
	delete(found, "__metadata__") // free text about the file, not a tensor
	data := file[end:]
	m := &Model{sizes: s, layers: make([]layer, s.Layers)}
	for _, want := range s.tensors(m) {
		name := want.name + ".weight"
		got, ok := found[name]
		if !ok {
			return nil, fmt.Errorf("engine: loading a model: tensor %s is missing", name)
		}
		if !slices.Equal(got.Shape, want.shape) {
			return nil, fmt.Errorf("engine: loading a model: tensor %s has shape %v, want %v", name, got.Shape, want.shape)
		}
		values := numbers(data[got.Offsets[0]:got.Offsets[1]])
		if i := notFinite(values); i >= 0 {
			return nil, fmt.Errorf("engine: loading a model: number %d of tensor %s is %v", i, name, values[i])
		}
		*want.into = values
		delete(found, name)
	}
	if len(found) > 0 {
		extra := slices.Sorted(maps.Keys(found))
		return nil, fmt.Errorf("engine: loading a model: %d tensors are extra, the first is %s", len(extra), extra[0])
	}
	m.cos, m.sin = sums.Angles(s.Positions, s.HeadWidth/2, s.AngleBase)
	m.divisor = float32(math.Sqrt(float64(s.HeadWidth)))
	return m, nil
}

// numbers turns bfloat16 numbers, lowest byte first, into float32. A bfloat16
// is the top half of a float32, so this is exact.
func numbers(data []byte) []float32 {
	out := make([]float32, len(data)/2)
	for i := range out {
		out[i] = math.Float32frombits(uint32(binary.LittleEndian.Uint16(data[2*i:])) << 16)
	}
	return out
}

// notFinite gives the place of the first infinity or NaN, or -1.
func notFinite(numbers []float32) int {
	// x - x is 0 for every finite x, and NaN for the others.
	return slices.IndexFunc(numbers, func(x float32) bool { return x-x != 0 })
}
