package main

// The questions file, in the form reference/reference.py writes.

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// questions is the content of one file, and the sum of the bytes it came from.
type questions struct {
	tokens [][]int
	sha256 string
}

// readQuestions reads the file once: the bytes that are hashed are the bytes
// that are parsed, so the sum in the results is that of what was asked.
func readQuestions(path string) (questions, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return questions{}, fmt.Errorf("reading the questions: %w", err)
	}
	tokens, err := parseQuestions(data)
	if err != nil {
		return questions{}, fmt.Errorf("reading the questions in %s: %w", path, err)
	}
	return questions{tokens, fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}

func parseQuestions(data []byte) ([][]int, error) {
	file, err := object(data, "model", "commit", "questions")
	if err != nil {
		return nil, err
	}
	var list []json.RawMessage
	if err := json.Unmarshal(file["questions"], &list); err != nil || len(list) == 0 {
		return nil, errors.New("\"questions\" must be a list with at least one question")
	}
	all := make([][]int, len(list))
	for i, one := range list {
		if all[i], err = parseQuestion(one, i+1); err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
	}
	return all, nil
}

func parseQuestion(data []byte, number int) ([]int, error) {
	fields, err := object(data, "number", "text", "tokens")
	if err != nil {
		return nil, err
	}
	var (
		given  int
		text   string
		tokens []*int // pointers, or a null would be read as token 0
	)
	if json.Unmarshal(fields["number"], &given) != nil || given != number {
		return nil, fmt.Errorf("\"number\" is %s, want %d: they count from 1, in order", fields["number"], number)
	}
	if json.Unmarshal(fields["text"], &text) != nil || text == "" {
		return nil, errors.New("\"text\" must be a text, not an empty one")
	}
	if json.Unmarshal(fields["tokens"], &tokens) != nil || len(tokens) == 0 {
		return nil, errors.New("\"tokens\" must be a list of whole numbers, not an empty one")
	}
	plain := make([]int, len(tokens))
	for i, token := range tokens {
		if token == nil || *token < 0 {
			return nil, fmt.Errorf("token %d is not a number from 0", i+1)
		}
		plain[i] = *token
	}
	return plain, nil
}

// object reads a JSON object with exactly these keys. Reading into a struct
// would not do: it takes "Tokens" for "tokens" and passes over unknown keys, so
// something other than what the file shows could be asked.
func object(data []byte, keys ...string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	for _, key := range keys {
		if _, found := fields[key]; !found {
			return nil, fmt.Errorf("the key %q is missing", key)
		}
	}
	if len(fields) != len(keys) {
		return nil, fmt.Errorf("there are keys besides %q", keys)
	}
	return fields, nil
}
