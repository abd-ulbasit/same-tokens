package vllm

// The fields of a reply that are read. A whole answer and an event of a stream
// have the same ones.

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// Pointers tell a field that is missing from one that is 0.
type reply struct {
	Choices []choice        `json:"choices"`
	Error   json.RawMessage `json:"error"`
	Usage   *struct {
		Prompt     *int `json:"prompt_tokens"`
		Completion *int `json:"completion_tokens"`
	} `json:"usage"`
}

type choice struct {
	Index int `json:"index"`
	// Pointers: a null would become token 0 without a word.
	Tokens []*int  `json:"token_ids"`
	Finish *string `json:"finish_reason"`
}

func parseReply(data []byte) (reply, error) {
	var r reply
	if err := json.Unmarshal(data, &r); err != nil {
		return reply{}, fmt.Errorf("not the promised JSON: %w", err)
	}
	switch {
	case r.Error != nil:
		return reply{}, fmt.Errorf("the server says it failed: %s", client.Short(r.Error))
	case r.Choices == nil:
		return reply{}, errors.New("no choices field")
	}
	return r, nil
}

// count is the server's own count of the tokens written so far. A prompt of
// another length than the one sent is not the question that was asked.
func (r reply) count(sent int) (int, error) {
	switch {
	case r.Usage == nil:
		return 0, errors.New("no usage field")
	case r.Usage.Prompt == nil:
		return 0, errors.New("no usage.prompt_tokens field")
	case r.Usage.Completion == nil:
		return 0, errors.New("no usage.completion_tokens field")
	case *r.Usage.Prompt != sent:
		return 0, fmt.Errorf("prompt_tokens is %d, %d were sent", *r.Usage.Prompt, sent)
	case *r.Usage.Completion < 0:
		return 0, errors.New("a negative completion_tokens")
	}
	return *r.Usage.Completion, nil
}

// tokens is the event of a reply with one choice. ignore_eos is asked for and no
// stop word, so "length" is the one reason an answer may end.
func (r reply) tokens(sent int) (client.Event, error) {
	count, err := r.count(sent)
	if err != nil {
		return client.Event{}, err
	}
	if len(r.Choices) != 1 {
		return client.Event{}, fmt.Errorf("%d choices, want 1", len(r.Choices))
	}
	c := r.Choices[0]
	tokens, err := numbers(c.Tokens)
	switch {
	case c.Index != 0:
		err = fmt.Errorf("choice %d, want 0", c.Index)
	case err != nil:
	case c.Finish != nil && *c.Finish != "length":
		err = fmt.Errorf("finish_reason is %s, want \"length\"", client.Short([]byte(*c.Finish)))
	}
	if err != nil {
		return client.Event{}, err
	}
	return client.Event{Tokens: tokens, Count: count, Final: c.Finish != nil}, nil
}

// numbers are the tokens of a reply, each of which must be a number of 0 or more.
func numbers(written []*int) ([]int, error) {
	if written == nil {
		return nil, errors.New("no token_ids field")
	}
	tokens := make([]int, len(written))
	for i, token := range written {
		switch {
		case token == nil:
			return nil, errors.New("a token that is null")
		case *token < 0:
			return nil, errors.New("a negative token")
		}
		tokens[i] = *token
	}
	return tokens, nil
}

// counted holds the server's own count against the tokens that came. vLLM leaves
// no token out, so another count is a reply that does not add up.
func counted(count, tokens int) error {
	if count != tokens {
		return fmt.Errorf("completion_tokens is %d after %d tokens", count, tokens)
	}
	return nil
}
