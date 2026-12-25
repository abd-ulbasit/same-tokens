package own

// Asking a question and reading the lines of its answer.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/listen"
	"github.com/abd-ulbasit/same-tokens/internal/wire"
)

// Ask returns the whole answer as one event. The engine only streams, so it is
// the lines of Stream put together.
func (c Client) Ask(ctx context.Context, send []int, length int) (client.Event, error) {
	whole := client.Event{Tokens: []int{}, Scores: []string{}, Final: true}
	err := c.answer(ctx, send, length, func(e client.Event) {
		whole.Tokens = append(whole.Tokens, e.Tokens...)
		whole.Scores = append(whole.Scores, e.Scores...)
		whole.Start, whole.Count = e.Start, e.Count
	})
	if err != nil {
		return client.Event{}, fmt.Errorf("asking for %d tokens after %s: %w", length, named(send), err)
	}
	return whole, nil
}

// Stream calls each with one event for each line, as it arrives. nil means that
// as many lines arrived as were asked for, in order, and nothing behind them.
func (c Client) Stream(ctx context.Context, send []int, length int, each func(client.Event)) error {
	if err := c.answer(ctx, send, length, each); err != nil {
		return fmt.Errorf("streaming %d tokens after %s: %w", length, named(send), err)
	}
	return nil
}

// named tells a question from the others in an error.
func named(send []int) string {
	return fmt.Sprintf("the %d tokens of a question that begins %v", len(send), send[:min(len(send), 6)])
}

// answer asks at temperature 0 with seed 0: every question the same way, so that
// only the situation differs.
func (c Client) answer(ctx context.Context, send []int, length int, each func(client.Event)) error {
	body, err := json.Marshal(wire.Question{Tokens: send, Length: length})
	if err != nil {
		return err
	}
	response, err := client.Send(ctx, c.Port, http.MethodPost, "/answer", body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return readLines(response.Body, len(send), length, each)
}

// readLines reads the answer to a question of sent tokens. The positions must
// follow it one by one and all lines carry one engine's mark.
func readLines(answer io.Reader, sent, length int, each func(client.Event)) error {
	lines := bufio.NewReader(answer)
	mark := ""
	for n := 0; ; n++ {
		line, err := lines.ReadBytes('\n')
		switch {
		case errors.Is(err, io.EOF) && len(line) == 0:
			if n != length { // also when fewer than none were asked for
				return fmt.Errorf("the answer ended early, after %d of %d lines", n, length)
			}
			return nil
		case err != nil && !errors.Is(err, io.EOF):
			return fmt.Errorf("reading after %d of %d lines: %w", n, length, err)
		case n >= length:
			return fmt.Errorf("a line too many after the %d asked for: %s", length, client.Short(line))
		}
		token, err := listen.ReadToken(line)
		switch {
		case err != nil:
			return fmt.Errorf("line %d: %w", n+1, err)
		case token.Position != sent+n:
			return fmt.Errorf("line %d is out of order: position %d, want %d", n+1, token.Position, sent+n)
		case n == 0:
			mark = token.Engine
		case token.Engine != mark:
			return fmt.Errorf("line %d: two marks in one answer, %s and then %s",
				n+1, client.Short([]byte(mark)), client.Short([]byte(token.Engine)))
		}
		each(client.Event{Tokens: []int{token.Token}, Scores: []string{token.Fingerprint},
			Start: token.Engine, Count: token.Position - sent + 1, Final: n+1 == length})
	}
}
