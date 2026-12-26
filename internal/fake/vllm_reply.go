package fake

// /v1/completions, whole and as a stream, with the fields of the real replies in
// their order.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type vllmQuestion struct {
	Model        string `json:"model"`
	Prompt       []int  `json:"prompt"`
	MaxTokens    int    `json:"max_tokens"`
	Temperature  *int   `json:"temperature"`
	IgnoreEOS    bool   `json:"ignore_eos"`
	ReturnTokens bool   `json:"return_token_ids"`
	Stream       bool   `json:"stream"`
	Options      *struct {
		IncludeUsage bool `json:"include_usage"`
		Continuous   bool `json:"continuous_usage_stats"`
	} `json:"stream_options"`
}

func parseVLLM(body io.Reader) (vllmQuestion, error) {
	var q vllmQuestion
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&q); err != nil {
		return q, fmt.Errorf("reading the request: %w", err)
	}
	switch o := q.Options; {
	case q.Model != "m":
		return q, fmt.Errorf("The model `%s` does not exist.", q.Model)
	case q.Temperature == nil || *q.Temperature != 0 || !q.IgnoreEOS || !q.ReturnTokens ||
		q.Stream != (o != nil && o.IncludeUsage && o.Continuous):
		return q, fmt.Errorf("this server needs temperature 0, ignore_eos, return_token_ids, and for a stream " +
			"include_usage and continuous_usage_stats")
	case len(q.Prompt) == 0 || q.MaxTokens < 1:
		return q, fmt.Errorf("prompt must hold a token and max_tokens be 1 or more")
	}
	return q, nil
}

type vllmUsage struct {
	Prompt     int `json:"prompt_tokens"`
	Total      int `json:"total_tokens"`
	Completion int `json:"completion_tokens"`
}

type vllmEvent struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int    `json:"created"`
	Model   string `json:"model"`
	Choices []any  `json:"choices"`
}

type vllmChoice struct {
	Index    int     `json:"index"`
	Text     string  `json:"text"`
	Logprobs any     `json:"logprobs"`
	Finish   *string `json:"finish_reason"`
	Stop     any     `json:"stop_reason"`
}

const (
	vllmFingerprint = "vllm-0.36.0-a06e89a1"
	vllmCreated     = 1798214636
)

func vllmHeader(w http.ResponseWriter) {
	w.Header().Set("Server", "uvicorn")
	w.Header().Set("Vary", "Origin")
}

func vllmJSON(value any) []byte {
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		panic(fmt.Sprintf("fake vLLM: writing %+v: %v", value, err))
	}
	return []byte(strings.TrimSuffix(text.String(), "\n"))
}

// vllmRefusal has the shape of every refusal of the real server. The kind tells
// a request it could not read from a question it does not take.
func vllmRefusal(w http.ResponseWriter, kind string, err error) {
	vllmHeader(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write(vllmJSON(struct {
		Error any `json:"error"`
	}{struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Param   any    `json:"param"`
		Code    int    `json:"code"`
	}{Message: err.Error(), Type: kind, Code: 400}}))
}

// saysJSON is validate_json_request of the real server: only the type counts,
// not what follows it.
func saysJSON(header http.Header) error {
	kind, _, _ := strings.Cut(strings.ToLower(header.Get("Content-Type")), ";")
	if kind != "application/json" {
		return errors.New("1 validation error:\n  Unsupported Media Type: Only 'application/json' is allowed")
	}
	return nil
}

func (s *vllmServer) completions(w http.ResponseWriter, hr *http.Request) {
	if err := saysJSON(hr.Header); err != nil {
		vllmRefusal(w, "Bad Request", err)
		return
	}
	q, err := parseVLLM(hr.Body)
	var r *vllmRequest
	if err == nil {
		r, err = s.join(q)
	}
	if err != nil {
		vllmRefusal(w, "BadRequestError", err)
		return
	}
	vllmHeader(w)
	head := vllmEvent{ID: fmt.Sprintf("cmpl-%016x", next(r.question)), Object: "text_completion",
		Created: vllmCreated, Model: "m"}
	if q.Stream {
		s.stream(w, hr, r, head)
		return
	}
	var tokens []int
	for len(tokens) < r.want-len(r.question) {
		select {
		case token := <-r.out:
			tokens = append(tokens, token)
		case <-hr.Context().Done():
			s.leave(r)
			panic(http.ErrAbortHandler)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(wholeReply(head, r.question, tokens))
}

func vllmText(tokens []int) string {
	var all strings.Builder
	for _, token := range tokens {
		fmt.Fprintf(&all, " t%d", token)
	}
	return all.String()
}

func wholeReply(head vllmEvent, prompt, tokens []int) []byte {
	length := "length"
	head.Choices = []any{struct {
		vllmChoice
		Tokens   []int `json:"token_ids"`
		Logprobs any   `json:"prompt_logprobs"`
		Prompt   []int `json:"prompt_token_ids"`
		Experts  any   `json:"routed_experts"`
		Weights  any   `json:"weight_versions"`
	}{vllmChoice: vllmChoice{Text: vllmText(tokens), Finish: &length}, Tokens: tokens, Prompt: prompt}}
	type usage struct {
		vllmUsage
		Details any `json:"completion_tokens_details"`
	}
	return vllmJSON(struct {
		vllmEvent
		Tier        any    `json:"service_tier"`
		Fingerprint string `json:"system_fingerprint"`
		Usage       usage  `json:"usage"`
		Transfer    any    `json:"kv_transfer_params"`
		EC          any    `json:"ec_transfer_params"`
		Metrics     any    `json:"metrics"`
	}{vllmEvent: head, Fingerprint: vllmFingerprint,
		Usage: usage{vllmUsage: vllmUsage{len(prompt), len(prompt) + len(tokens), len(tokens)}}})
}

// stream sends an event for each token, then the usage of the whole answer, then
// [DONE].
func (s *vllmServer) stream(w http.ResponseWriter, hr *http.Request, r *vllmRequest, head vllmEvent) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	flow := http.NewResponseController(w)
	_ = flow.Flush()
	send := func(data []byte) {
		// A reader that is gone is noticed through the request's context.
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		_ = flow.Flush()
	}
	prompt, want := r.question, r.want-len(r.question)
	for count := 1; count <= want; count++ {
		select {
		case token := <-r.out:
			send(tokenEvent(head, prompt, token, count, count == want))
		case <-hr.Context().Done():
			s.leave(r)
			panic(http.ErrAbortHandler)
		}
	}
	head.Choices = []any{}
	send(vllmJSON(struct {
		vllmEvent
		Usage       vllmUsage `json:"usage"`
		Fingerprint string    `json:"system_fingerprint"`
	}{head, vllmUsage{len(prompt), len(prompt) + want, want}, vllmFingerprint}))
	send([]byte("[DONE]"))
}

// tokenEvent is one event with a token. Only the first one says the prompt.
func tokenEvent(head vllmEvent, prompt []int, token, count int, last bool) []byte {
	choice := struct {
		vllmChoice
		Prompt  []int `json:"prompt_token_ids"`
		Tokens  []int `json:"token_ids"`
		Weights any   `json:"weight_versions"`
	}{vllmChoice: vllmChoice{Text: vllmText([]int{token})}, Tokens: []int{token}}
	if count == 1 {
		choice.Prompt = prompt
	}
	if last {
		length := "length"
		choice.Finish = &length
	}
	head.Choices = []any{choice}
	return vllmJSON(struct {
		vllmEvent
		Usage    vllmUsage `json:"usage"`
		Transfer any       `json:"kv_transfer_params"`
	}{vllmEvent: head, Usage: vllmUsage{len(prompt), len(prompt) + count, count}})
}
