package llm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/judgetest"
)

// fake serves the provider's wire format; text is the model's reply.
func fake(t *testing.T, b judgetest.Behaviour, provider string) (port.JudgeConfig, func() int) {
	var calls atomic.Int32
	reply, _ := json.Marshal(map[string]any{"answers": b.Answers})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if b.Slow {
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
			return
		}
		if b.Fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		switch provider {
		case "anthropic":
			if r.URL.Path != "/v1/messages" {
				t.Errorf("path %s", r.URL.Path)
			}
			var body struct {
				Model     string `json:"model"`
				MaxTokens int    `json:"max_tokens"`
				System    []struct{ Text string }
				Messages  []struct{ Role string }
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.Model != "test-model" || body.MaxTokens == 0 || len(body.System) != 1 || len(body.Messages) != 1 {
				t.Errorf("body %+v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "model": "test-model",
				"stop_reason": "end_turn", "content": []map[string]any{{"type": "text", "text": "```json\n" + string(reply) + "\n```"}},
				"usage": map[string]any{"input_tokens": 1, "output_tokens": 1}})
		case "openai":
			if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer "+judgetest.Key {
				t.Errorf("request %s", r.URL.Path)
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": string(reply)}}}})
		}
	}))
	t.Cleanup(srv.Close)
	return port.JudgeConfig{Type: "llm", Provider: provider, Model: "test-model", BaseURL: srv.URL, APIKey: judgetest.Key}, func() int { return int(calls.Load()) }
}

func TestAnthropicContract(t *testing.T) {
	judgetest.Run(t, Judge{}, func(t *testing.T, b judgetest.Behaviour) (port.JudgeConfig, func() int) {
		return fake(t, b, "anthropic")
	})
}

func TestOpenAIContract(t *testing.T) {
	judgetest.Run(t, Judge{}, func(t *testing.T, b judgetest.Behaviour) (port.JudgeConfig, func() int) { return fake(t, b, "openai") })
}
