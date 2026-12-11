// Package decision is the judge type decision with provider generic: a
// decision model gets each question with its options and picks one, with
// evidence and a reason, over a2h's generic decision protocol
// (docs/judge.md). Services with an API of their own have their own
// adapter (internal/adapter/judge/typesafe).
package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() {
	judge.Types.Register("decision", Judge{})
	judge.DecisionProviders.Register("generic", Judge{})
}

// Judge posts one decision request to the configured endpoint.
type Judge struct{}

type decisionItem struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Strength string   `json:"strength"`
	Options  []string `json:"options"`
}

type request struct {
	Model     string         `json:"model,omitempty"`
	Lang      string         `json:"lang"`
	Draft     string         `json:"draft"`
	Context   any            `json:"context"`
	Decisions []decisionItem `json:"decisions"`
}

type response struct {
	Decisions []struct {
		ID       string `json:"id"`
		Choice   string `json:"choice"` // yes | no | cannot_judge
		Evidence string `json:"evidence"`
		Reason   string `json:"reason"`
	} `json:"decisions"`
}

// Judge sends every question with the options yes, no and cannot_judge.
func (Judge) Judge(ctx context.Context, cfg port.JudgeConfig, req port.JudgeRequest) ([]port.JudgeAnswer, error) {
	if cfg.BaseURL == "" {
		return nil, errors.New("a decision judge needs --base-url")
	}
	in := request{Model: cfg.Model, Lang: req.Lang, Draft: req.Draft, Context: map[string]any{"recipients": req.Recipients}}
	for _, q := range req.Questions {
		in.Decisions = append(in.Decisions, decisionItem{ID: q.ID, Question: q.Question, Strength: q.Strength, Options: []string{"yes", "no", "cannot_judge"}})
	}
	body, _ := json.Marshal(in)
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("the decision endpoint is not a valid URL")
	}
	hreq.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	res, err := http.DefaultClient.Do(hreq)
	if err != nil {
		return nil, clean(err, cfg.APIKey)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, clean(err, cfg.APIKey)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the decision model answered HTTP %d", res.StatusCode)
	}
	var out response
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, errors.New("the decision model's reply is not decision JSON")
	}
	answers := make([]port.JudgeAnswer, 0, len(out.Decisions))
	for _, d := range out.Decisions {
		a := port.JudgeAnswer{ID: d.ID, Quote: d.Evidence, Reason: d.Reason}
		switch d.Choice {
		case "yes":
			a.OK = ptr(true)
		case "no":
			a.OK = ptr(false)
		}
		answers = append(answers, a)
	}
	return answers, nil
}

func ptr(b bool) *bool { return &b }

func clean(err error, key string) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the decision model did not answer in time")
	case errors.Is(err, context.Canceled):
		return errors.New("the check was cancelled")
	}
	msg := err.Error()
	if key != "" {
		msg = strings.ReplaceAll(msg, key, "***")
	}
	return fmt.Errorf("could not reach the decision model: %s", msg)
}
