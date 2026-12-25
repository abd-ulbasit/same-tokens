package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const tinyPath = "../../reference/tiny/model.safetensors"

func tinyFile(t testing.TB) []byte {
	t.Helper()
	file, err := os.ReadFile(tinyPath)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func sum(file []byte) string { return fmt.Sprintf("%x", sha256.Sum256(file)) }

// save writes a file of a test's own.
func save(t testing.TB, file []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "model.safetensors")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// made is a tensor of a file that a test puts together.
type made struct {
	Shape  []int
	Values []float32
}

// tinyTensors takes the tiny file apart, so that a test can change one thing.
func tinyTensors(t *testing.T) map[string]made {
	t.Helper()
	file := tinyFile(t)
	end := 8 + binary.LittleEndian.Uint64(file)
	var header map[string]stored
	if err := json.Unmarshal(file[8:end], &header); err != nil {
		t.Fatal(err)
	}
	tensors := map[string]made{}
	for name, x := range header {
		tensors[name] = made{x.Shape, numbers(file[end:][x.Offsets[0]:x.Offsets[1]])}
	}
	return tensors
}

// write makes a safetensors file of bfloat16 tensors. Its header starts with a text
// about the file, as in the real model: the tiny file has none.
func write(t *testing.T, tensors map[string]made) []byte {
	t.Helper()
	header := map[string]any{"__metadata__": map[string]string{"format": "pt"}}
	var data []byte
	for name, x := range tensors {
		begin := len(data)
		for _, v := range x.Values {
			data = binary.LittleEndian.AppendUint16(data, uint16(math.Float32bits(v)>>16))
		}
		header[name] = map[string]any{"dtype": "BF16", "shape": x.Shape, "data_offsets": []int{begin, len(data)}}
	}
	text, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	file := binary.LittleEndian.AppendUint64(nil, uint64(len(text)))
	return append(append(file, text...), data...)
}

func TestLoadRefuses(t *testing.T) {
	const name = "model.layers.1.self_attn.k_proj.weight"
	cases := map[string]struct {
		change func(map[string]made)
		says   string
	}{
		"missing": {func(m map[string]made) { delete(m, name) }, name + " has shape [], want [32 64]"},
		"extra": {func(m map[string]made) { m["lm_head.weight"] = m[name] },
			"extra, the first is lm_head.weight"},
		"another shape": {func(m map[string]made) {
			m[name] = made{Shape: []int{64, 32}, Values: m[name].Values}
		}, name + " has shape [64 32], want [32 64]"},
		"not a number": {func(m map[string]made) { m[name].Values[7] = float32(math.NaN()) },
			"number 7 of tensor " + name + " is NaN"},
		"infinite": {func(m map[string]made) { m[name].Values[2047] = float32(math.Inf(-1)) },
			"number 2047 of tensor " + name + " is -Inf"},
	}
	for what, c := range cases {
		t.Run(what, func(t *testing.T) {
			tensors := tinyTensors(t)
			// Each file is loaded as the one Sizes names: what is left to refuse
			// is a Sizes that does not fit its file.
			load := func() (*Model, error) {
				file, s := write(t, tensors), Tiny
				s.File = sum(file)
				return Load(save(t, file), s)
			}
			if _, err := load(); err != nil {
				t.Fatalf("the unchanged file, written again: %v", err)
			}
			c.change(tensors)
			m, err := load()
			if err == nil || m != nil || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("Load gave %v, want an error with %q", err, c.says)
			}
		})
	}
}

func TestLoadRefusesOtherSizesAndNoFile(t *testing.T) {
	s := SmolLM2
	s.File = Tiny.File
	if _, err := Load(tinyPath, s); err == nil || !strings.Contains(err.Error(), "model.embed_tokens.weight has shape") {
		t.Errorf("the tiny file as SmolLM2: %v", err)
	}
	s = Tiny
	s.File = ""
	if m, err := Load(tinyPath, s); err == nil || m != nil {
		t.Error("sizes that name no file took one")
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := Load(missing, Tiny); err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("a file that is not there: %v", err)
	}
}

// Every changed, missing or added byte is refused, wherever it is.
func TestLoadTakesOneFileOnly(t *testing.T) {
	good := tinyFile(t)
	if _, err := Load(tinyPath, Tiny); err != nil {
		t.Fatal(err)
	}
	bad := map[string][]byte{"one byte more": append(slices.Clone(good), 0)}
	// 100 places from the first byte to the last: header and tensors.
	for i := range 100 {
		at := i * (len(good) - 1) / 99
		changed := slices.Clone(good)
		changed[at] ^= 1
		bad[fmt.Sprintf("byte %d changed", at)] = changed
	}
	header := 8 + int(binary.LittleEndian.Uint64(good))
	for _, n := range []int{0, 1, 7, 8, 9, header - 1, header, header + 1, len(good) / 2, len(good) - 1} {
		bad[fmt.Sprintf("cut off after %d bytes", n)] = good[:n]
	}
	path := save(t, good)
	for what, file := range bad {
		if err := os.WriteFile(path, file, 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := Load(path, Tiny)
		want := "model file " + path + " has sha256 " + sum(file) + ", want " + Tiny.File
		if m != nil || err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%s: model %v, error %v, want %q", what, m != nil, err, want)
		}
	}
}

// The path holds a pipe, which gives its bytes once. Before they come, another
// file is put at the path: a Load that opens the path again gets that one.
func TestLoadUsesTheBytesItChecked(t *testing.T) {
	good := tinyFile(t)
	other := slices.Clone(good)
	clear(other[8+binary.LittleEndian.Uint64(good):]) // every number 0
	path, second := filepath.Join(t.TempDir(), "pipe"), save(t, other)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		// Opening waits until Load has opened the pipe to read it.
		pipe, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err == nil {
			err = os.Rename(second, path)
			if err == nil {
				_, err = pipe.Write(good)
			}
			if closed := pipe.Close(); err == nil {
				err = closed
			}
		}
		written <- err
	}()
	m, err := Load(path, Tiny)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	want, err := Load(tinyPath, Tiny)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.tokens, want.tokens) {
		t.Fatal("the model is not made from the bytes that were checked")
	}
}

// The sums in sizes.go are those of the reference's files. The real model is not
// needed: reference/tokens.json says which file answered.
func TestSizesNameTheReferenceFiles(t *testing.T) {
	if got := sum(tinyFile(t)); Tiny.File != got {
		t.Errorf("Tiny.File is %s, the file in reference/tiny has %s", Tiny.File, got)
	}
	var reference struct {
		SHA256 string `json:"sha256"`
	}
	readJSON(t, "../../reference/tokens.json", &reference)
	if SmolLM2.File != reference.SHA256 {
		t.Errorf("SmolLM2.File is %s, reference/tokens.json names %q", SmolLM2.File, reference.SHA256)
	}
}

// testdata holds the header of SmolLM2-135M's model.safetensors, without the
// numbers: https://huggingface.co/HuggingFaceTB/SmolLM2-135M, Apache 2.0, at
// commit 93efa2f097d58c2a74874c7e644dbc9b0cee75a2, as in reference/reference.py.
// It shows without the model that SmolLM2 asks for what that file holds.
func TestSmolLM2AsksForTheRealHeader(t *testing.T) {
	text, err := os.ReadFile("testdata/smollm2-135m.header")
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]stored
	if err := json.Unmarshal(text, &header); err != nil {
		t.Fatal(err)
	}
	delete(header, "__metadata__")
	wanted := SmolLM2.tensors(&Model{layers: make([]layer, SmolLM2.Layers)})
	if len(header) != len(wanted) {
		t.Errorf("%d tensors in the header, SmolLM2 asks for %d", len(header), len(wanted))
	}
	for _, w := range wanted {
		if got := header[w.name+".weight"].Shape; !slices.Equal(got, w.shape) {
			t.Errorf("%s: shape %v in the header, SmolLM2 asks for %v", w.name, got, w.shape)
		}
	}
}

// FuzzLoad: whatever the file holds, Load gives a model for the one file and an
// error for every other, and never panics.
func FuzzLoad(f *testing.F) {
	f.Add(tinyFile(f))
	f.Add([]byte("\x02\x00\x00\x00\x00\x00\x00\x00{}"))
	path := filepath.Join(f.TempDir(), "model.safetensors")
	f.Fuzz(func(t *testing.T, file []byte) {
		if err := os.WriteFile(path, file, 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := Load(path, Tiny)
		if (m == nil) == (err == nil) || (err == nil) != (sum(file) == Tiny.File) {
			t.Fatalf("model %v and error %v", m != nil, err)
		}
	})
}
