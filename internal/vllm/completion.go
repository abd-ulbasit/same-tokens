package vllm

// Asking for tokens and reading the replies of /v1/completions, as serving.py of
// v0.36.0 writes them.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

// model is the name the command must serve the model under:
// --served-model-name m.
const model = "m"

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
	Continuous   bool `json:"continuous_usage_stats"`
}

// complete asks for length tokens after the tokens in send. For a stream the
// server is asked to say its own count in every event.
func (c Client) complete(ctx context.Context, send []int, length int, stream bool) (*http.Response, error) {
	question := struct {
		Model        string         `json:"model"`
		Prompt       []int          `json:"prompt"`
		MaxTokens    int            `json:"max_tokens"`
		Temperature  int            `json:"temperature"`
		IgnoreEOS    bool           `json:"ignore_eos"`
		ReturnTokens bool           `json:"return_token_ids"`
		Stream       bool           `json:"stream,omitempty"`
		Options      *streamOptions `json:"stream_options,omitempty"`
	}{Model: model, Prompt: send, MaxTokens: length, IgnoreEOS: true, ReturnTokens: true, Stream: stream}
	if stream {
		question.Options = &streamOptions{true, true}
	}
	body, err := json.Marshal(question)
	if err != nil {
		return nil, err
	}
	return c.send(ctx, http.MethodPost, "/v1/completions", body)
}

// Ask returns the whole answer as one event. An answer of another length than
// asked for is an error.
func (c Client) Ask(ctx context.Context, send []int, length int) (client.Event, error) {
	answer, err := c.ask(ctx, send, length)
	if err != nil {
		return client.Event{}, fmt.Errorf("asking for %d tokens after %d tokens: %w", length, len(send), err)
	}
	return answer, nil
}

func (c Client) ask(ctx context.Context, send []int, length int) (client.Event, error) {
	response, err := c.complete(ctx, send, length, false)
	if err != nil {
		return client.Event{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return client.Event{}, fmt.Errorf("the reply was cut off: %w, after %s", err, client.Short(body))
	}
	r, err := parseReply(body)
	if err == nil {
		var event client.Event
		if event, err = r.tokens(len(send)); err == nil && !event.Final {
			err = errors.New("finish_reason is missing in a whole answer")
		}
		if err == nil {
			err = counted(event.Count, len(event.Tokens))
		}
		if err == nil {
			err = wholeLength(len(event.Tokens), length)
		}
		if err == nil {
			return event, nil
		}
	}
	return client.Event{}, fmt.Errorf("%w, in %s", err, client.Short(body))
}

// wholeLength refuses an answer that is not as long as asked for. A question
// that does not fit --max-model-len with its answer gets 200, fewer tokens and
// "length" as the reason, as if all were well.
func wholeLength(got, asked int) error {
	if got != asked {
		return fmt.Errorf("the answer has %d tokens, %d were asked for", got, asked)
	}
	return nil
}

// Stream calls each for every event with tokens, in order, as it arrives. nil
// means that a final event arrived, then the usage of the whole answer, then
// [DONE], and nothing after it, and that the events held length tokens. An
// answer of another length is an error after its events were given to each.
func (c Client) Stream(ctx context.Context, send []int, length int, each func(client.Event)) error {
	response, err := c.complete(ctx, send, length, true)
	if err == nil {
		defer response.Body.Close()
		err = readEvents(response.Body, len(send), length, each)
	}
	if err != nil {
		return fmt.Errorf("streaming %d tokens after %d tokens: %w", length, len(send), err)
	}
	return nil
}

// answer is where a stream stands.
type answer struct {
	sent, events, count int
	tokens              int // in the events so far
	final, usage, done  bool
}

// readEvents reads server-sent events, one "data: ..." line each. Empty lines
// are passed over.
func readEvents(stream io.Reader, sent, length int, each func(client.Event)) error {
	lines := bufio.NewReader(stream)
	a := answer{sent: sent}
	for {
		line, err := lines.ReadString('\n')
		switch {
		case errors.Is(err, io.EOF) && line != "":
			return fmt.Errorf("cut off after %d events, in the line %s", a.events, client.Short([]byte(line)))
		case errors.Is(err, io.EOF) && !a.done:
			return fmt.Errorf("ended after %d events without [DONE]", a.events)
		case errors.Is(err, io.EOF):
			return wholeLength(a.tokens, length)
		case err != nil:
			return fmt.Errorf("reading after %d events: %w", a.events, err)
		}
		if line = strings.TrimRight(line, "\r\n"); line == "" {
			continue
		}
		data, found := strings.CutPrefix(line, "data: ")
		switch {
		case a.done:
			return fmt.Errorf("a line after [DONE]: %s", client.Short([]byte(line)))
		case !found:
			return fmt.Errorf("unexpected line after %d events: %s", a.events, client.Short([]byte(line)))
		case data == "[DONE]":
			if !a.final || !a.usage {
				return fmt.Errorf("[DONE] before the final event and the usage, after %d events", a.events)
			}
			a.done = true
		default:
			if err := a.next([]byte(data), each); err != nil {
				return fmt.Errorf("event %d: %w, in %s", a.events+1, err, client.Short([]byte(data)))
			}
		}
	}
}

// next takes one event: tokens, or after the final one the usage of the whole
// answer, which has no choices.
func (a *answer) next(data []byte, each func(client.Event)) error {
	r, err := parseReply(data)
	if err != nil {
		return err
	}
	if len(r.Choices) == 0 {
		return a.total(r)
	}
	if a.final {
		return errors.New("tokens after the final event")
	}
	event, err := r.tokens(a.sent)
	if err != nil {
		return err
	}
	if err := counted(event.Count, a.tokens+len(event.Tokens)); err != nil {
		return err
	}
	a.events, a.count, a.final = a.events+1, event.Count, event.Final
	a.tokens += len(event.Tokens)
	each(event)
	return nil
}

// total is the last event before [DONE]. It must say what the final event said.
func (a *answer) total(r reply) error {
	switch {
	case !a.final:
		return errors.New("the usage of the whole answer before the final event")
	case a.usage:
		return errors.New("a second usage of the whole answer")
	}
	count, err := r.count(a.sent)
	if err == nil && count != a.count {
		err = fmt.Errorf("completion_tokens is %d at the end and %d in the final event", count, a.count)
	}
	a.events, a.usage = a.events+1, true
	return err
}
