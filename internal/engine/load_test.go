package engine

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/weights"
)

func tinyFile(t testing.TB) []byte {
	t.Helper()
	file, err := os.ReadFile("../../reference/tiny/model.safetensors")
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// write makes a safetensors file of bfloat16 tensors, the reverse of Parse for
// numbers that came out of it.
func write(t *testing.T, tensors map[string]weights.Tensor) []byte {
	t.Helper()
	header := map[string]any{}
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
		change func(map[string]weights.Tensor)
		says   string
	}{
		"missing": {func(m map[string]weights.Tensor) { delete(m, name) }, name + " is missing"},
		"extra": {func(m map[string]weights.Tensor) { m["lm_head.weight"] = m[name] },
			"extra, the first is lm_head.weight"},
		"another shape": {func(m map[string]weights.Tensor) {
			m[name] = weights.Tensor{Shape: []int{64, 32}, Values: m[name].Values}
		}, name + " has shape [64 32], want [32 64]"},
		"not a number": {func(m map[string]weights.Tensor) { m[name].Values[7] = float32(math.NaN()) },
			"number 7 of tensor " + name + " is NaN"},
		"infinite": {func(m map[string]weights.Tensor) { m[name].Values[2047] = float32(math.Inf(-1)) },
			"number 2047 of tensor " + name + " is -Inf"},
	}
	for what, c := range cases {
		t.Run(what, func(t *testing.T) {
			tensors, err := weights.Parse(tinyFile(t))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(write(t, tensors), Tiny); err != nil {
				t.Fatalf("the unchanged file, written again: %v", err)
			}
			c.change(tensors)
			m, err := Load(write(t, tensors), Tiny)
			if err == nil || m != nil || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("Load gave %v, want an error with %q", err, c.says)
			}
		})
	}
}

func TestLoadRefusesOtherSizesAndOtherFiles(t *testing.T) {
	if _, err := Load(tinyFile(t), SmolLM2); err == nil || !strings.Contains(err.Error(), "model.embed_tokens.weight has shape") {
		t.Errorf("the tiny file as SmolLM2: %v", err)
	}
	if _, err := Load([]byte("no model"), Tiny); err == nil {
		t.Error("eight bytes of text were taken for a model")
	}
}

// FuzzLoad: whatever the bytes are, Load gives a model or an error, never both
// and never a panic.
func FuzzLoad(f *testing.F) {
	f.Add(tinyFile(f))
	f.Add([]byte("\x02\x00\x00\x00\x00\x00\x00\x00{}"))
	f.Fuzz(func(t *testing.T, file []byte) {
		if m, err := Load(file, Tiny); (m == nil) == (err == nil) {
			t.Fatalf("model %v and error %v", m != nil, err)
		}
	})
}
