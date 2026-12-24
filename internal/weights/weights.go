// Package weights reads a model file in the safetensors format into numbers:
// every tensor by its name, with its shape, as float32. It exists so that the
// engine can load its model without a library, and so that a damaged or hostile
// file is refused before anything is computed with it.
//
// If it were wrong, the engine would compute with other numbers than the model
// has: a wrong value, the bytes of another tensor, or a tensor of another shape.
// Some such mistakes would still give answers that look right.
package weights

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Tensor is one named block of numbers, row after row.
type Tensor struct {
	Shape  []int
	Values []float32
}

// Parse reads a whole safetensors file: 8 bytes that give the header's length,
// the header in JSON, then the numbers. Only bfloat16 numbers are taken. Every
// byte after the header must belong to exactly one tensor.
//
// Numbers that are not finite (infinity, not a number) are passed on as they
// are. The engine's Load refuses them; this package only reads.
func Parse(file []byte) (map[string]Tensor, error) {
	if len(file) < 8 {
		return nil, fmt.Errorf("reading a safetensors file of %d bytes: too short for the 8 bytes of header length", len(file))
	}
	length := binary.LittleEndian.Uint64(file)
	// Compared as uint64: a length near 2^64 would turn negative or wrap as an int.
	if length > uint64(len(file)-8) {
		return nil, fmt.Errorf("reading a safetensors file of %d bytes: header length %d is past its end", len(file), length)
	}
	header, data := file[8:8+length], file[8+length:]
	entries, err := readHeader(header, len(data))
	if err != nil {
		return nil, fmt.Errorf("reading the safetensors header of %d bytes: %w", len(header), err)
	}
	// Numbers are made only now: the whole header has been checked against the
	// bytes that are there, so it cannot ask for more than twice their size.
	tensors := make(map[string]Tensor, len(entries))
	for name, e := range entries {
		tensors[name] = Tensor{Shape: e.shape, Values: numbers(data[e.begin:e.end])}
	}
	return tensors, nil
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
