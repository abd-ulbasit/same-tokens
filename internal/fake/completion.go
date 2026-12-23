package fake

// GET /health and POST /completion, in the form llama.cpp gives them.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
)

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	io.WriteString(w, `{"status":"ok"}`)
}

// question is the body of POST /completion. The pointers tell a field that was
// left out from one that was sent.
type question struct {
	Prompt          []int    `json:"prompt"`
	Predict         int      `json:"n_predict"`
	Temperature     *float64 `json:"temperature"`
	IgnoreEOS       bool     `json:"ignore_eos"`
	ReturnTokens    bool     `json:"return_tokens"`
	CachePrompt     *bool    `json:"cache_prompt"`
	Stream          bool     `json:"stream"`
	TimingsPerToken bool     `json:"timings_per_token"`
}

// reply is a whole answer, and also one event of a stream.
type reply struct {
	Index     int     `json:"index"`
	Content   string  `json:"content"`
	Tokens    []int   `json:"tokens"`
	Stop      bool    `json:"stop"`
	Predicted int     `json:"tokens_predicted"`
	Evaluated int     `json:"tokens_evaluated"`
	Timings   timings `json:"timings"`
}

type timings struct {
	CacheN     int `json:"cache_n"`
	PromptN    int `json:"prompt_n"`
	PredictedN int `json:"predicted_n"`
}

// parse reads a request. llama.cpp passes over much that this server refuses: it
// can only answer in one way, and a client that asks for another has a mistake.
func parse(body io.Reader, memory int) (question, error) {
	var q question
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&q); err != nil {
		return q, fmt.Errorf("reading the request: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return q, errors.New("reading the request: there is something after it")
	}
	outside := func(t int) bool { return t < 0 || t >= vocabulary }
	switch {
	case q.Temperature == nil || *q.Temperature != 0 || !q.IgnoreEOS || !q.ReturnTokens ||
		q.CachePrompt == nil || *q.CachePrompt || !q.TimingsPerToken:
		return q, errors.New("this server needs temperature 0, ignore_eos, return_tokens, " +
			"timings_per_token and cache_prompt false")
	case len(q.Prompt) == 0 || q.Predict < 1 || slices.ContainsFunc(q.Prompt, outside):
		return q, fmt.Errorf("prompt must be tokens from 0 to %d and n_predict 1 or more", vocabulary-1)
	case q.Predict > memory-len(q.Prompt):
		return q, fmt.Errorf("a prompt of %d and %d more tokens do not fit in a memory of %d",
			len(q.Prompt), q.Predict, memory)
	}
	return q, nil
}

func (s *server) completion(w http.ResponseWriter, hr *http.Request) {
	q, err := parse(hr.Body, s.options.Memory)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]map[string]any{
			"error": {"code": 400, "message": err.Error(), "type": "invalid_request_error"},
		})
		return
	}
	r := newRequest(q.Prompt, q.Predict)
	r.stream = q.Stream
	s.submit(r)
	defer s.cancel(r) // does nothing when the answer is complete
	if q.Stream {
		s.stream(w, hr, r)
		return
	}
	tokens := make([]int, 0, r.want)
	for len(tokens) < r.want {
		select {
		case token := <-r.out:
			tokens = append(tokens, token)
		case <-hr.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(finished(r, tokens, len(tokens)))
}

// stream sends one event for each token, and a final one without tokens.
func (s *server) stream(w http.ResponseWriter, hr *http.Request, r *request) {
	w.Header().Set("Content-Type", "text/event-stream")
	for count := 0; count < r.want; {
		select {
		case token := <-r.out:
			count++
			e := finished(r, []int{token}, count)
			e.Stop = false
			send(w, e)
		case <-hr.Context().Done():
			return
		}
	}
	send(w, finished(r, []int{}, r.want))
}

// finished is the reply that carries tokens when count tokens have been written.
func finished(r *request, tokens []int, count int) reply {
	content := ""
	for _, t := range tokens {
		content += text(t)
	}
	return reply{
		Content: content, Tokens: tokens, Stop: true,
		Predicted: count, Evaluated: r.question,
		Timings: timings{PromptN: r.question, PredictedN: count},
	}
}

// text is what a token looks like to a reader.
func text(token int) string { return fmt.Sprintf(" t%d", token) }

func send(w http.ResponseWriter, e reply) {
	data, err := json.Marshal(e)
	if err != nil {
		panic(fmt.Sprintf("fake server: writing an event: %v", err))
	}
	// A client that has gone is noticed through the request's context.
	fmt.Fprintf(w, "data: %s\n\n", data)
	_ = http.NewResponseController(w).Flush()
}
