package llama

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Event is one piece of a streamed answer.
type Event struct {
	Tokens []int
	// Count is the server's own count of tokens written so far. It can be more
	// than the tokens received: b13647 leaves out of a stream the tokens that
	// end in the middle of a character.
	Count, Cached int
	Final         bool
}

// Ask sends token numbers and returns the new ones, and how many of the sent
// tokens the server says it took from its cache. Too few or too many tokens
// are returned as they came.
func (c Client) Ask(ctx context.Context, send []int, length int) (tokens []int, cached int, err error) {
	answer, err := c.ask(ctx, send, length)
	if err != nil {
		return nil, 0, fmt.Errorf("asking for %d tokens after %d tokens: %w", length, len(send), err)
	}
	return answer.Tokens, answer.Cached, nil
}

func (c Client) ask(ctx context.Context, send []int, length int) (Event, error) {
	response, err := c.complete(ctx, send, length, false)
	if err != nil {
		return Event{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return Event{}, fmt.Errorf("the reply was cut off: %w, after %s", err, short(body))
	}
	answer, err := parseEvent(body)
	if err == nil && !answer.Final {
		err = fmt.Errorf("stop is false in a whole answer: %s", short(body))
	}
	return answer, err
}

// Stream asks the same and calls each for every event, in order, as it arrives.
//
// nil means that a final event arrived and the reply then ended in order. An
// error means anything else: no request, a line that the API does not promise,
// or an end without a final event. The events given to each before an error
// did arrive. The way a stream ends is no evidence of what happened to the
// server: a killed one can look like a normal end. With real kills at the final
// event the error was nil once in three times, so nil does not show that the
// server lived. nil does not say that every token arrived either; see
// Event.Count.
func (c Client) Stream(ctx context.Context, send []int, length int, each func(Event)) error {
	response, err := c.complete(ctx, send, length, true)
	if err == nil {
		defer response.Body.Close()
		err = readEvents(response.Body, each)
	}
	if err != nil {
		return fmt.Errorf("streaming %d tokens after %d tokens: %w", length, len(send), err)
	}
	return nil
}

// readEvents reads server-sent events, one "data: {...}" line each. Empty lines
// and comment lines, which keep a connection alive, are passed over.
func readEvents(stream io.Reader, each func(Event)) error {
	lines := bufio.NewReader(stream) // a line may be of any length
	events, final := 0, false
	for {
		line, err := lines.ReadString('\n')
		switch {
		case errors.Is(err, io.EOF) && line != "":
			return fmt.Errorf("cut off after %d events, in the line %s", events, short([]byte(line)))
		case errors.Is(err, io.EOF) && !final:
			return fmt.Errorf("ended after %d events without a final one", events)
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return fmt.Errorf("reading after %d events: %w", events, err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		data, found := strings.CutPrefix(line, "data: ")
		if !found || final {
			return fmt.Errorf("unexpected line after %d events: %s", events, short([]byte(line)))
		}
		event, err := parseEvent([]byte(data))
		if err != nil {
			return fmt.Errorf("event %d: %w", events+1, err)
		}
		events, final = events+1, event.Final
		each(event)
	}
}

// parseEvent reads one event, or a whole answer, which has the same fields.
// Pointers tell a field that is missing from one that is 0.
func parseEvent(data []byte) (Event, error) {
	var reply struct {
		Tokens  []int `json:"tokens"`
		Count   *int  `json:"tokens_predicted"`
		Stop    *bool `json:"stop"`
		Timings struct {
			Cached *int `json:"cache_n"`
		} `json:"timings"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return Event{}, fmt.Errorf("not the promised JSON: %w, in %s", err, short(data))
	}
	for name, missing := range map[string]bool{
		"tokens":           reply.Tokens == nil,
		"tokens_predicted": reply.Count == nil,
		"stop":             reply.Stop == nil,
		"timings.cache_n":  reply.Timings.Cached == nil,
	} {
		if missing {
			return Event{}, fmt.Errorf("no %s field in %s", name, short(data))
		}
	}
	if *reply.Count < 0 || *reply.Timings.Cached < 0 || slices.ContainsFunc(reply.Tokens, negative) {
		return Event{}, fmt.Errorf("a negative number in %s", short(data))
	}
	return Event{Tokens: reply.Tokens, Count: *reply.Count, Cached: *reply.Timings.Cached, Final: *reply.Stop}, nil
}

func negative(token int) bool { return token < 0 }
