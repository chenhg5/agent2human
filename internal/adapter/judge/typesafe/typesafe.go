// Package typesafe is the decision judge for TypeSafe's Jev models
// (POST {base}/v1/systemone, docs.typesafe.ai). One request per check:
// for each item a yes/no question (noul) whose probability is mapped with
// the configured thresholds, and a choice of the draft sentence that most
// clearly breaks the item, so a failing answer quotes the draft.
package typesafe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
)

// Defaults: the base URL and the pinned model (thresholds are tuned
// against a fixed version; jev-latest may move).
const (
	DefaultBaseURL = "https://api.typesafe.ai"
	DefaultModel   = "jev-1.14.0"
	path           = "/v1/systemone"
	// maxOptions is the API's limit of choices per question, "none" included.
	maxOptions = 255
)

// The yes/no criteria. "Does not apply" counts as yes: asked this way the
// model raises half as many false alarms.
const (
	criterionYes = "Yes. Also yes when the rule does not apply to this draft (for example a rule about group chats in a one-to-one message, or a rule about asks when nothing is asked)."
	criterionNo  = "No: a specific part of the draft clearly breaks this rule."
)

func init() { judge.DecisionProviders.Register("typesafe", Judge{}) }

// Judge asks Jev about every item in one request.
type Judge struct{}

type question struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria"`
}

type request struct {
	Model     string              `json:"model"`
	State     state               `json:"state"`
	Questions map[string]question `json:"questions"`
}

type state struct {
	Lang       string                `json:"lang"`
	Recipients []port.JudgeRecipient `json:"recipients"`
	Draft      string                `json:"draft"`
}

type answer struct {
	Type   string   `json:"type"`
	Noul   *float64 `json:"noul"`
	Choice string   `json:"choice"`
}

type response struct {
	Answers map[string]answer `json:"answers"`
	Usage   *port.JudgeUsage  `json:"usage"`
}

// Judge implements port.Judge.
func (j Judge) Judge(ctx context.Context, cfg port.JudgeConfig, req port.JudgeRequest) ([]port.JudgeAnswer, error) {
	a, _, err := j.JudgeMetered(ctx, cfg, req)
	return a, err
}

// JudgeMetered implements port.MeteredJudge: the answers and the token
// usage TypeSafe reports.
func (Judge) JudgeMetered(ctx context.Context, cfg port.JudgeConfig, req port.JudgeRequest) ([]port.JudgeAnswer, *port.JudgeUsage, error) {
	sentences := Sentences(req.Draft)
	in := Build(cfg.Model, req, sentences)
	body, _ := json.Marshal(in)
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, errors.New("the TypeSafe base URL is not a valid URL")
	}
	hreq.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	res, err := http.DefaultClient.Do(hreq)
	if err != nil {
		return nil, nil, clean(err, cfg.APIKey)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, nil, clean(err, cfg.APIKey)
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil, statusError(res.StatusCode, data, cfg.APIKey)
	}
	var out response
	if err := json.Unmarshal(data, &out); err != nil || out.Answers == nil {
		return nil, nil, errors.New("TypeSafe's reply has no answers")
	}
	return Map(req, sentences, out.Answers, cfg.PassAbove, cfg.FailBelow), out.Usage, nil
}

// names are the question names of item i: its yes/no question and its
// sentence choice.
func names(i int) (string, string) {
	n := "r" + strconv.Itoa(i+1)
	return n, n + "_quote"
}

// Build is the request: the draft, recipients and language as the shared
// state, and two questions per item.
func Build(model string, req port.JudgeRequest, sentences []string) request {
	if model == "" {
		model = DefaultModel
	}
	recipients := req.Recipients
	if recipients == nil {
		recipients = []port.JudgeRecipient{}
	}
	in := request{Model: model, State: state{Lang: req.Lang, Recipients: recipients, Draft: req.Draft}, Questions: map[string]question{}}
	for i, q := range req.Questions {
		yes, quote := names(i)
		rule := strings.TrimSpace(q.Question)
		in.Questions[yes] = question{Type: "noul",
			Instructions: "The state holds a message draft, who it is for and its language. Rule: " + rule + "\nDoes the draft meet this rule?",
			Criteria:     map[string]string{"true": criterionYes, "false": criterionNo}}
		criteria := map[string]string{"none": "No sentence breaks the rule."}
		for k, s := range sentences {
			if k == maxOptions-1 {
				break
			}
			criteria["s"+strconv.Itoa(k+1)] = s
		}
		in.Questions[quote] = question{Type: "choice",
			Instructions: "Rule: " + rule + "\nWhich sentence of the draft most clearly breaks this rule? Choose none when no sentence does.",
			Criteria:     criteria}
	}
	return in
}

// Map turns Jev's answers into a2h's: p at or above passAbove passes, at
// or below failBelow fails quoting the chosen sentence (the first one when
// Jev chose none), in between is left for a subagent (ok null). Items Jev
// did not answer are left out.
func Map(req port.JudgeRequest, sentences []string, answers map[string]answer, passAbove, failBelow float64) []port.JudgeAnswer {
	lang := req.Lang
	out := make([]port.JudgeAnswer, 0, len(req.Questions))
	for i, q := range req.Questions {
		yes, quote := names(i)
		a, ok := answers[yes]
		if !ok || a.Noul == nil {
			continue
		}
		p := *a.Noul
		ans := port.JudgeAnswer{ID: q.ID}
		switch {
		case p >= passAbove:
			ans.OK, ans.Reason = ptr(true), i18n.T(lang, "judge.typesafe.pass", p)
		case p <= failBelow:
			ans.OK, ans.Reason = ptr(false), i18n.T(lang, "judge.typesafe.fail", p)
			ans.Quote = pick(sentences, answers[quote].Choice, req.Draft)
		case p < 0.5:
			ans.Reason = i18n.T(lang, "judge.typesafe.lean_no", p)
		default:
			ans.Reason = i18n.T(lang, "judge.typesafe.unsure", p)
		}
		out = append(out, ans)
	}
	return out
}

// pick is the sentence Jev chose, or the first one (none, or an unknown
// choice); the whole draft when it has no sentence.
func pick(sentences []string, choice, draft string) string {
	if n, err := strconv.Atoi(strings.TrimPrefix(choice, "s")); err == nil && strings.HasPrefix(choice, "s") && n >= 1 && n <= len(sentences) {
		return sentences[n-1]
	}
	if len(sentences) > 0 {
		return sentences[0]
	}
	return strings.TrimSpace(draft)
}

// Sentences splits a draft into sentences, each found verbatim in it:
// after 。！？；!?; and line breaks, and after a full stop followed by a
// space or the end (so URLs and decimals stay whole); closing quotes and
// brackets stay with their sentence.
func Sentences(text string) []string {
	var out []string
	start := 0
	emit := func(end int) {
		s := strings.TrimSpace(text[start:end])
		if strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0 {
			out = append(out, s)
		}
		start = end
	}
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		end := false
		switch r {
		case '。', '！', '？', '；', '!', '?', ';', '\n':
			end = true
		case '.':
			next, _ := utf8.DecodeRuneInString(text[i:])
			end = i >= len(text) || unicode.IsSpace(next)
		}
		if !end {
			continue
		}
		for i < len(text) {
			c, n := utf8.DecodeRuneInString(text[i:])
			if !strings.ContainsRune(`”’」』）)"'`, c) {
				break
			}
			i += n
		}
		emit(i)
	}
	if start < len(text) {
		emit(len(text))
	}
	return out
}

func ptr(b bool) *bool { return &b }

// statusError says what an HTTP error means; TypeSafe's detail (400, 422)
// is kept short and never carries the key.
func statusError(code int, body []byte, key string) error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("TypeSafe rejected the key (HTTP %d); check the variable named by --key-env", code)
	case http.StatusTooManyRequests:
		return errors.New("TypeSafe is rate limiting (HTTP 429); not retried")
	case 529:
		return errors.New("TypeSafe is overloaded (HTTP 529); not retried")
	}
	var e struct {
		Detail json.RawMessage `json:"detail"`
	}
	detail := ""
	if json.Unmarshal(body, &e) == nil && len(e.Detail) > 0 {
		var s string
		if json.Unmarshal(e.Detail, &s) != nil {
			s = string(e.Detail)
		}
		detail = ": " + short(scrub(s, key), 200)
	}
	return fmt.Errorf("TypeSafe answered HTTP %d%s", code, detail)
}

func scrub(s, key string) string {
	if key != "" {
		s = strings.ReplaceAll(s, key, "***")
	}
	return s
}

func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func clean(err error, key string) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("TypeSafe did not answer in time")
	case errors.Is(err, context.Canceled):
		return errors.New("the check was cancelled")
	}
	return fmt.Errorf("could not reach TypeSafe: %s", scrub(err.Error(), key))
}
