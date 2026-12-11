// Package llm is the judge type llm: a general model asked with a2h's
// prompt (internal/judge) to answer in JSON, through the Anthropic API
// (provider anthropic, with the official Go SDK) or any OpenAI-compatible
// chat completions API (provider openai, reached with a base URL). Each
// check is one request with no retries; errors never carry the API key.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { judge.Types.Register("llm", Judge{}) }

// Judge picks the provider named in the configuration.
type Judge struct{}

// Judge asks the model and reads its answers.
func (Judge) Judge(ctx context.Context, cfg port.JudgeConfig, req port.JudgeRequest) ([]port.JudgeAnswer, error) {
	var reply string
	var err error
	switch cfg.Provider {
	case "anthropic":
		reply, err = Anthropic{}.Complete(ctx, cfg, judge.System(req.Lang), judge.Input(req))
	case "openai":
		reply, err = OpenAI{}.Complete(ctx, cfg, judge.System(req.Lang), judge.Input(req))
	default:
		return nil, fmt.Errorf("unknown provider %q; use anthropic or openai", cfg.Provider)
	}
	if err != nil {
		return nil, err
	}
	return judge.Parse(reply)
}

// maxReplyTokens bounds the answer JSON.
const maxReplyTokens = 4096

// Anthropic calls the Messages API.
type Anthropic struct{}

// Complete sends system and user as one message and returns the reply text.
func (Anthropic) Complete(ctx context.Context, cfg port.JudgeConfig, system, user string) (string, error) {
	opts := []option.RequestOption{option.WithAPIKey(cfg.APIKey), option.WithMaxRetries(0)}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	client := anthropic.NewClient(opts...)
	msg, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     cfg.Model,
		MaxTokens: maxReplyTokens,
		System:    []anthropic.TextBlockParam{{Text: system}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(user))},
	})
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			return "", fmt.Errorf("the check model answered HTTP %d", apiErr.StatusCode)
		}
		return "", clean(err, cfg.APIKey)
	}
	if msg.StopReason == anthropic.StopReasonRefusal {
		return "", errors.New("the check model declined to answer")
	}
	var out strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			out.WriteString(t.Text)
		}
	}
	return out.String(), nil
}

// OpenAI calls an OpenAI-compatible chat completions endpoint.
type OpenAI struct{}

// DefaultOpenAIBase is used when no base URL is configured.
const DefaultOpenAIBase = "https://api.openai.com/v1"

// Complete posts one chat completion and returns the first choice's text.
func (OpenAI) Complete(ctx context.Context, cfg port.JudgeConfig, system, user string) (string, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultOpenAIBase
	}
	body, _ := json.Marshal(map[string]any{
		"model":      cfg.Model,
		"max_tokens": maxReplyTokens,
		"messages":   []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("the check model's base URL is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", clean(err, cfg.APIKey)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", clean(err, cfg.APIKey)
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the check model answered HTTP %d", res.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 {
		return "", errors.New("the check model's reply is not a chat completion")
	}
	return out.Choices[0].Message.Content, nil
}

// clean turns a transport error into a short message without the key.
func clean(err error, key string) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the check model did not answer in time")
	case errors.Is(err, context.Canceled):
		return errors.New("the check was cancelled")
	}
	msg := err.Error()
	if key != "" {
		msg = strings.ReplaceAll(msg, key, "***")
	}
	return fmt.Errorf("could not reach the check model: %s", msg)
}
