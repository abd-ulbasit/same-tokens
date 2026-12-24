package weights

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// The parts of the header, each read from the decoder's next tokens.

// tensor reads one tensor's three keys and checks that they agree with each
// other and with the size bytes of numbers in the file.
func tensor(d *json.Decoder, size int) (entry, error) {
	var shape, offsets []int
	dtype := false
	err := object(d, func(key string) error {
		var err error
		switch key {
		case "dtype":
			dtype = true
			err = bfloat16(d)
		case "shape":
			shape, err = wholeNumbers(d)
		case "data_offsets":
			offsets, err = wholeNumbers(d)
		default:
			return fmt.Errorf("unknown key %q, expected dtype, shape and data_offsets", key)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		return nil
	})
	switch {
	case err != nil:
		return entry{}, err
	case !dtype || shape == nil || offsets == nil:
		return entry{}, errors.New("a key is missing, expected dtype, shape and data_offsets")
	case len(offsets) != 2:
		return entry{}, fmt.Errorf("data_offsets %v, expected 2 offsets", offsets)
	}
	e := entry{shape: shape, begin: offsets[0], end: offsets[1]}
	return e, check(e, size)
}

func check(e entry, size int) error {
	switch {
	case e.begin > e.end:
		return fmt.Errorf("data_offsets begin at %d, after its end %d", e.begin, e.end)
	case e.end > size:
		return fmt.Errorf("data_offsets end at %d, past the end of the %d bytes of numbers", e.end, size)
	case e.begin%2 != 0 || e.end%2 != 0:
		return fmt.Errorf("data_offsets %d and %d, expected none odd: a number is 2 bytes", e.begin, e.end)
	case len(e.shape) == 0:
		return errors.New("its shape is empty, expected at least one size")
	}
	count := 1
	for _, d := range e.shape {
		if d == 0 {
			return fmt.Errorf("shape %v holds 0", e.shape)
		}
		// Divided, not multiplied, so that the product cannot overflow.
		if d > size/2/count {
			return fmt.Errorf("shape %v asks for more numbers than the %d bytes in the file hold", e.shape, size)
		}
		count *= d
	}
	if e.end-e.begin != 2*count {
		return fmt.Errorf("shape %v expects %d bytes, data_offsets give %d bytes", e.shape, 2*count, e.end-e.begin)
	}
	return nil
}

// bfloat16 reads the number type, which must be the one this package can read.
func bfloat16(d *json.Decoder) error {
	t, err := token(d)
	if err == nil && t != "BF16" {
		err = fmt.Errorf(`got %v, expected "BF16"`, t)
	}
	return err
}

// metadata is free text about the file. It is checked and then dropped.
func metadata(d *json.Decoder) error {
	err := object(d, func(key string) error {
		t, err := token(d)
		if _, text := t.(string); err == nil && !text {
			err = fmt.Errorf("the value of %q is not text", key)
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("__metadata__: %w", err)
	}
	return nil
}

// object reads {...} and calls value once for each key, which must read the
// key's value. A key that is there twice is an error.
func object(d *json.Decoder, value func(key string) error) error {
	if err := delimiter(d, '{'); err != nil {
		return err
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := token(d)
		if err != nil {
			return err
		}
		key, ok := t.(string)
		if !ok {
			return fmt.Errorf("got %v, expected a key", t)
		}
		if seen[key] {
			return fmt.Errorf("%q is there twice", key)
		}
		seen[key] = true
		if err := value(key); err != nil {
			return err
		}
	}
	return delimiter(d, '}')
}

// maxList is the most numbers in a shape or in data_offsets.
const maxList = 8

// wholeNumbers reads a list of numbers written with digits alone: no sign, point
// or exponent. The list is not nil, also when it is empty.
func wholeNumbers(d *json.Decoder) ([]int, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	list := []int{}
	for d.More() {
		t, err := token(d)
		if err != nil {
			return nil, err
		}
		written, ok := t.(json.Number)
		// One bit less than an int has, so the number fits and is not negative.
		n, err := strconv.ParseUint(string(written), 10, strconv.IntSize-1)
		if !ok || err != nil {
			return nil, fmt.Errorf("got %#v, expected a whole number", t)
		}
		// Stopped here, so that a long list cannot make us ask for many times its
		// size. No tensor of a model has nearly as many sizes.
		if len(list) == maxList {
			return nil, fmt.Errorf("a list of more than %d numbers", maxList)
		}
		list = append(list, int(n))
	}
	return list, delimiter(d, ']')
}

func delimiter(d *json.Decoder, want json.Delim) error {
	t, err := token(d)
	if err == nil && t != want {
		err = fmt.Errorf("got %v, want %v", t, want)
	}
	return err
}

func token(d *json.Decoder) (json.Token, error) {
	t, err := d.Token()
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, errors.New("the JSON ends too soon")
	}
	return t, err
}
