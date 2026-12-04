// Package llm asks a vision model on a local server (Ollama, LM Studio,
// llama.cpp and the like) for a first opinion on a photo: a 1-5 rating and
// whether it is worth keeping. It speaks the OpenAI-compatible chat API that
// all of those servers offer, using only the standard library.
package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultURL is Ollama's OpenAI-compatible API on its default port.
const DefaultURL = "http://localhost:11434/v1"

// Verdict is the model's opinion of one photo.
type Verdict struct {
	Rating int    // 1-5
	Keep   bool   // false: the photo is worth removing
	Reason string // a few words on why
}

// Client talks to one model on one server. It is safe for concurrent use.
type Client struct {
	BaseURL  string // API root, e.g. DefaultURL or http://localhost:1234/v1
	Model    string
	Guidance string // the photographer's notes for this shoot, added to the prompt
	HTTP     *http.Client

	mu       sync.Mutex
	noSchema bool // the server rejected response_format; prompt-only JSON from now on
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) url(path string) string {
	return strings.TrimRight(strings.TrimSpace(c.BaseURL), "/") + path
}

// Models lists the models the server offers.
func (c *Client) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url("/models"), nil)
	if err != nil {
		return nil, err
	}
	body, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("unexpected reply from %s: %w", c.BaseURL, err)
	}
	var ids []string
	for _, m := range resp.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// visionHints are fragments of the names of popular open vision models.
var visionHints = []string{"vl", "vision", "llava", "gemma3", "gemma-3", "minicpm-v",
	"pixtral", "moondream", "llama4", "mistral-small3", "granite3.2-vision", "bakllava"}

// GuessVisionModel picks the first model whose name suggests it can see
// images, or "" when none does. The OpenAI-style model list doesn't say.
func GuessVisionModel(models []string) string {
	for _, m := range models {
		name := strings.ToLower(m)
		for _, h := range visionHints {
			if strings.Contains(name, h) {
				return m
			}
		}
	}
	return ""
}

const systemPrompt = `You are an experienced photo editor helping a photographer cull a shoot. You are shown one photo at a time and give a first opinion on it.

Judge the photo on:
- Technical quality: is the main subject in focus (the eyes, for people and animals)? Motion blur or camera shake? Blown highlights or crushed shadows? Heavy noise?
- Moment and expression: closed eyes, awkward expressions, missed timing.
- Composition: framing, tilted horizons, distracting elements, cut-off subjects.

Rating scale:
1 = a failure: badly out of focus, an accidental shot, or a wildly wrong exposure
2 = clear flaws; not worth keeping
3 = acceptable and usable
4 = good; one of the better shots
5 = excellent; portfolio-worthy

Set "keep" to false for photos the photographer should delete, which normally means ratings 1 and 2. Judge each photo on its own merits: an ordinary subject is not a flaw.

Reply with JSON only, in this form:
{"rating": 3, "keep": true, "reason": "at most 12 words on what decided it"}`

const userPrompt = "Review this photo."

// Prompt returns the system prompt, including the photographer's guidance.
func (c *Client) Prompt() string {
	g := strings.TrimSpace(c.Guidance)
	if g == "" {
		return systemPrompt
	}
	return systemPrompt + "\n\nThe photographer's notes for this shoot (follow them):\n" + g
}

var responseSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"rating": map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
		"keep":   map[string]any{"type": "boolean"},
		"reason": map[string]any{"type": "string"},
	},
	"required":             []string{"rating", "keep", "reason"},
	"additionalProperties": false,
}

// Review sends a JPEG to the model and returns its verdict.
func (c *Client) Review(ctx context.Context, jpeg []byte) (Verdict, error) {
	c.mu.Lock()
	noSchema := c.noSchema
	c.mu.Unlock()

	v, err := c.review(ctx, jpeg, !noSchema)
	var se *statusError
	if !noSchema && errors.As(err, &se) && se.code == http.StatusBadRequest && ctx.Err() == nil {
		// Some servers don't support structured output; the prompt asks for
		// JSON anyway, so try again without it.
		if v, err2 := c.review(ctx, jpeg, false); err2 == nil {
			c.mu.Lock()
			c.noSchema = true
			c.mu.Unlock()
			return v, nil
		}
	}
	return v, err
}

func (c *Client) review(ctx context.Context, jpeg []byte, withSchema bool) (Verdict, error) {
	req := map[string]any{
		"model":       c.Model,
		"temperature": 0,
		"stream":      false,
		"messages": []any{
			map[string]any{"role": "system", "content": c.Prompt()},
			map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "text", "text": userPrompt},
				map[string]any{"type": "image_url", "image_url": map[string]any{
					"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg),
				}},
			}},
		},
	}
	if withSchema {
		req["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "photo_review",
				"strict": true,
				"schema": responseSchema,
			},
		}
	}
	data, err := json.Marshal(req)
	if err != nil {
		return Verdict{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url("/chat/completions"), bytes.NewReader(data))
	if err != nil {
		return Verdict{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	body, err := c.do(hreq)
	if err != nil {
		return Verdict{}, err
	}

	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return Verdict{}, fmt.Errorf("unexpected reply from the server: %w", err)
	}
	if len(resp.Choices) == 0 {
		return Verdict{}, errors.New("the model returned no answer")
	}
	return ParseVerdict(resp.Choices[0].Message.Content)
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string {
	if e.msg == "" {
		return fmt.Sprintf("server replied %d %s", e.code, http.StatusText(e.code))
	}
	return fmt.Sprintf("server replied %d: %s", e.code, e.msg)
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	resp, err := c.httpClient().Do(req)
	if err != nil {
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Op == "dial" {
			return nil, fmt.Errorf("can't reach %s. Is Ollama or LM Studio running?", c.BaseURL)
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &statusError{code: resp.StatusCode, msg: errorMessage(body)}
	}
	return body, nil
}

// errorMessage pulls the message out of an OpenAI-style error reply.
func errorMessage(body []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && len(e.Error) > 0 {
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			return s
		}
		var obj struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &obj) == nil && obj.Message != "" {
			return obj.Message
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

// ParseVerdict reads the model's reply. Small local models are not always
// tidy, so it skips reasoning blocks and code fences, takes the first JSON
// object it finds, and accepts a few spellings of the fields.
func ParseVerdict(content string) (Verdict, error) {
	if i := strings.LastIndex(content, "</think>"); i >= 0 {
		content = content[i+len("</think>"):]
	}
	var fields map[string]any
	for i := 0; i < len(content); i++ {
		if content[i] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(content[i:]))
		dec.UseNumber()
		if dec.Decode(&fields) == nil {
			break
		}
		fields = nil
	}
	if fields == nil {
		return Verdict{}, fmt.Errorf("the model's answer wasn't JSON: %q", shorten(content, 120))
	}
	lower := map[string]any{}
	for k, v := range fields {
		lower[strings.ToLower(k)] = v
	}

	rating, ok := number(lower["rating"])
	if !ok {
		rating, ok = number(lower["score"])
	}
	if !ok {
		return Verdict{}, fmt.Errorf("the model's answer has no rating: %q", shorten(content, 120))
	}
	v := Verdict{Rating: max(1, min(5, int(rating+0.5)))}

	keep, ok := boolean(lower["keep"])
	if !ok {
		keep, ok = boolean(lower["decision"])
	}
	if !ok {
		keep = v.Rating >= 3
	}
	v.Keep = keep
	if s, ok := lower["reason"].(string); ok {
		v.Reason = shorten(strings.TrimSpace(s), 140)
	}
	return v, nil
}

func number(x any) (float64, bool) {
	switch n := x.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	}
	return 0, false
}

func boolean(x any) (bool, bool) {
	switch b := x.(type) {
	case bool:
		return b, true
	case string:
		switch strings.ToLower(strings.TrimSpace(b)) {
		case "true", "yes", "keep", "pick":
			return true, true
		case "false", "no", "remove", "delete", "reject", "discard":
			return false, true
		}
	}
	return false, false
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
