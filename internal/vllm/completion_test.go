package vllm

// The replies the server really gave are in testdata, see its README.md. Those
// made here by hand are lies and broken ones, which no server gives.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/client"
)

const handmadeHead = `data: {"id":"cmpl-1","object":"text_completion","created":1,"model":"m",`

// chunk is one event of a stream for a question of 2 tokens.
func handmadeChunk(tokens string, count int, reason string) string {
	return fmt.Sprintf(handmadeHead+`"choices":[{"index":0,"text":"x","logprobs":null,"finish_reason":%s,`+
		`"token_ids":%s}],"usage":{"prompt_tokens":2,"total_tokens":%d,"completion_tokens":%d}}`+"\n\n",
		reason, tokens, 2+count, count)
}

func handmadeUsage(sent, count int) string {
	return fmt.Sprintf(handmadeHead+`"choices":[],"usage":{"prompt_tokens":%d,"total_tokens":%d,"completion_tokens":%d}}`+"\n\n",
		sent, sent+count, count)
}

const done = "data: [DONE]\n\n"

var handmade = handmadeChunk("[11]", 1, "null") + handmadeChunk("[12]", 2, "null") + handmadeChunk("[13]", 3, `"length"`) + handmadeUsage(2, 3) + done

func stream(t *testing.T, reply string) ([]client.Event, error) {
	var events []client.Event
	err := serve(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, reply) }).
		Stream(context.Background(), []int{7, 8}, 3, func(e client.Event) { events = append(events, e) })
	return events, err
}

// Every token of a chunk arrived, also when it holds two.
func TestHandmadeChunkWithTwoTokens(t *testing.T) {
	got, err := stream(t, handmadeChunk("[11,12]", 2, "null")+handmadeChunk("[13]", 3, `"length"`)+handmadeUsage(2, 3)+done)
	if err != nil || len(got) != 2 || !reflect.DeepEqual(got[0].Tokens, []int{11, 12}) || got[0].Count != 2 {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestHandmadeStreamThatIsNotAsPromised(t *testing.T) {
	first := handmadeChunk("[11]", 1, "null")
	last := handmadeChunk("[13]", 2, `"length"`)
	change := func(old, new string) string { return strings.Replace(handmade, old, new, 1) }
	for name, c := range map[string]struct{ reply, says string }{
		"nothing":            {"", "without [DONE]"},
		"cut in a line":      {handmade[:len(handmade)-20], "cut off"},
		"cut after a token":  {first, "after 1 events without [DONE]"},
		"no [DONE]":          {strings.TrimSuffix(handmade, done), "without [DONE]"},
		"[DONE] too early":   {first + done, "[DONE] before"},
		"no usage at end":    {first + last + done, "[DONE] before"},
		"usage too early":    {first + handmadeUsage(2, 1) + last + done, "event 2: the usage"},
		"usage twice":        {first + last + handmadeUsage(2, 2) + handmadeUsage(2, 2) + done, "event 4: a second"},
		"a token after":      {first + last + handmadeChunk("[14]", 3, "null") + handmadeUsage(2, 2) + done, "after the final"},
		"a line after":       {handmade + first, "after [DONE]"},
		"another prompt":     {change(`"prompt_tokens":2`, `"prompt_tokens":3`), "event 1: prompt_tokens is 3, 2 were sent"},
		"another at the end": {first + last + handmadeUsage(5, 3) + done, "prompt_tokens is 5"},
		"another count":      {first + last + handmadeUsage(2, 4) + done, "completion_tokens is 4 at the end"},
		"a count ahead":      {change(`"completion_tokens":1}`, `"completion_tokens":2}`), "completion_tokens is 2 after 1 tokens"},
		"a null token":       {change("[11]", "[null]"), "a token that is null"},
		"no token_ids":       {change(`"token_ids":[11]`, `"token_ids":null`), "no token_ids"},
		"a negative token":   {change("[11]", "[-11]"), "negative"},
		"a negative count":   {change(`"completion_tokens":1}`, `"completion_tokens":-1}`), "negative"},
		"no count":           {change(`,"completion_tokens":1}`, "}"), "no usage.completion_tokens"},
		"no prompt_tokens":   {change(`"prompt_tokens":2,`, ""), "no usage.prompt_tokens"},
		"no usage":           {change(`,"usage":{"prompt_tokens":2,"total_tokens":3,"completion_tokens":1}`, ""), "no usage"},
		"no choices":         {handmadeHead + `"usage":{}}` + "\n\n" + done, "no choices"},
		"two choices":        {change(`"choices":[{`, `"choices":[{"index":1},{`), "2 choices"},
		"another choice":     {change(`"index":0`, `"index":1`), "choice 1"},
		"another end":        {change(`"length"`, `"abort"`), `finish_reason is "abort"`},
		"an error":           {`data: {"error":{"message":"it broke","code":500}}` + "\n\n" + done, "it broke"},
		"not JSON":           {"data: {\n\n" + done, "event 1: not the promised JSON"},
		"not data":           {"event: x\n" + handmade, "unexpected line"},
	} {
		_, err := stream(t, c.reply)
		if err == nil || !strings.Contains(err.Error(), c.says) ||
			!strings.Contains(err.Error(), "streaming 3 tokens after 2 tokens") {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}

const handmadeWhole = `{"id":"cmpl-1","object":"text_completion","created":1,"model":"m","choices":[{"index":0,` +
	`"text":"xyz","logprobs":null,"finish_reason":"length","token_ids":[11,12,13]}],` +
	`"usage":{"prompt_tokens":2,"total_tokens":5,"completion_tokens":3}}`

func ask(t *testing.T, reply string) (client.Event, error) {
	return serve(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, reply) }).
		Ask(context.Background(), []int{7, 8}, 3)
}

func TestHandmadeReplyThatIsNotAsPromised(t *testing.T) {
	change := func(old, new string) string { return strings.Replace(handmadeWhole, old, new, 1) }
	for name, c := range map[string]struct{ reply, says string }{
		"cut":            {handmadeWhole[:50], "not the promised JSON"},
		"another prompt": {change(`"prompt_tokens":2`, `"prompt_tokens":1`), "prompt_tokens is 1, 2 were sent"},
		"not ended":      {change(`"length"`, "null"), "finish_reason is missing"},
		"no token_ids":   {change(`"token_ids"`, `"tokens"`), "no token_ids"},
		"no usage":       {change(`"usage"`, `"used"`), "no usage"},
		"another count":  {change(`"completion_tokens":3`, `"completion_tokens":2`), "completion_tokens is 2 after 3 tokens"},
		"a null token":   {change("[11,12,13]", "[11,null,13]"), "a token that is null"},
	} {
		got, err := ask(t, c.reply)
		if err == nil || !strings.Contains(err.Error(), c.says) || !reflect.DeepEqual(got, client.Event{}) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestStreamThatCannotBeRead(t *testing.T) {
	broken := errors.New("broken")
	err := readEvents(io.MultiReader(strings.NewReader(handmadeChunk("[11]", 1, "null")), &failing{broken}), 2, 3,
		func(client.Event) {})
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "after 1 events") {
		t.Error(err)
	}
}

type failing struct{ err error }

func (f *failing) Read([]byte) (int, error) { return 0, f.err }

// Whatever is read without an error ends with one final event, and no token in
// any event is negative.
func FuzzReadEvents(f *testing.F) {
	f.Add(handmade)
	f.Add(handmadeChunk("[11,12]", 2, `"length"`) + handmadeUsage(2, 2) + done)
	f.Add(readFile(f, "completion-stream.reply"))
	f.Fuzz(func(t *testing.T, reply string) {
		var events []client.Event
		err := readEvents(strings.NewReader(reply), 2, 3, func(e client.Event) { events = append(events, e) })
		for i, e := range events {
			if e.Count < 0 || e.Cached != 0 || e.Scores != nil || e.Start != "" || e.Final && i != len(events)-1 {
				t.Errorf("event %d: %+v", i, e)
			}
			for _, token := range e.Tokens {
				if token < 0 {
					t.Errorf("event %d: token %d", i, token)
				}
			}
		}
		tokens := 0
		for _, e := range events {
			tokens += len(e.Tokens)
		}
		if err == nil && (len(events) == 0 || !events[len(events)-1].Final || tokens != 3) {
			t.Errorf("%q: %d tokens of 3, and no error", reply, tokens)
		}
	})
}
