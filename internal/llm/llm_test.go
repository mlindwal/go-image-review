package llm

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseVerdict(t *testing.T) {
	tests := []struct {
		in   string
		want Verdict
	}{
		{`{"rating": 4, "keep": true, "reason": "Sharp eyes, nice light"}`, Verdict{4, true, "Sharp eyes, nice light"}},
		{"```json\n{\"rating\": 2, \"keep\": false, \"reason\": \"blurry\"}\n```", Verdict{2, false, "blurry"}},
		{`<think>is {this} sharp? no</think>{"rating":1,"keep":false,"reason":"out of focus"}`, Verdict{1, false, "out of focus"}},
		{`Sure! {"Rating": "5", "Decision": "keep", "Reason": "stunning"}`, Verdict{5, true, "stunning"}},
		{`{"rating": 3.6, "reason": "fine"}`, Verdict{4, true, "fine"}},
		{`{"score": 9, "keep": "no"}`, Verdict{5, false, ""}},
		{`{"rating": 0, "keep": false}`, Verdict{1, false, ""}},
	}
	for _, tt := range tests {
		got, err := ParseVerdict(tt.in)
		if err != nil {
			t.Errorf("ParseVerdict(%q): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseVerdict(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
	for _, bad := range []string{"", "I think it's a 4.", `{"keep": true}`} {
		if _, err := ParseVerdict(bad); err == nil {
			t.Errorf("ParseVerdict(%q) succeeded, want an error", bad)
		}
	}
}

func TestReviewSendsImageAndSchema(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"rating\":4,\"keep\":true,\"reason\":\"good\"}"}}]}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/v1/", Model: "gemma3", Guidance: "Prefer open eyes."}
	v, err := c.Review(context.Background(), []byte("fake jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	if v != (Verdict{4, true, "good"}) {
		t.Errorf("verdict = %+v", v)
	}
	if got["model"] != "gemma3" || got["response_format"] == nil {
		t.Errorf("request = %v", got)
	}
	data, _ := json.Marshal(got["messages"])
	if !strings.Contains(string(data), "data:image/jpeg;base64,ZmFrZSBqcGVn") {
		t.Error("request does not carry the image")
	}
	if !strings.Contains(string(data), "Prefer open eyes.") {
		t.Error("request does not carry the guidance")
	}
}

func TestReviewFallsBackWithoutSchema(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		if req["response_format"] != nil {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":{"message":"response_format not supported"}}`))
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"rating\":2,\"keep\":false,\"reason\":\"tilted\"}"}}]}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, Model: "m"}
	for range 2 {
		if v, err := c.Review(context.Background(), []byte("x")); err != nil || v.Rating != 2 {
			t.Fatalf("Review = %+v, %v", v, err)
		}
	}
	if calls != 3 { // one rejected, then straight to the plain request
		t.Errorf("server called %d times, want 3", calls)
	}
}

func TestReviewReportsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"model \"nope\" not found, try pulling it first"}`))
	}))
	defer srv.Close()

	_, err := (&Client{BaseURL: srv.URL, Model: "nope"}).Review(context.Background(), []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "try pulling it first") {
		t.Errorf("err = %v", err)
	}
}

func TestModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"object":"list","data":[{"id":"llama3.1:8b"},{"id":"qwen2.5vl:7b"}]}`))
	}))
	defer srv.Close()

	models, err := (&Client{BaseURL: srv.URL}).Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || GuessVisionModel(models) != "qwen2.5vl:7b" {
		t.Errorf("models = %v, guess = %q", models, GuessVisionModel(models))
	}
	if GuessVisionModel([]string{"llama3.1:8b"}) != "" {
		t.Error("guessed a vision model among text-only ones")
	}
}

func TestUnreachableServer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close() // nothing listens here now

	_, err = (&Client{BaseURL: "http://" + addr}).Models(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Is Ollama or LM Studio running?") {
		t.Errorf("err = %v", err)
	}
}
