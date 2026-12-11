package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
)

// DefaultJudgeTimeout is how long draft check waits for a judge before it
// answers unjudged.
const DefaultJudgeTimeout = 8

const judgeMetaKey = "judge"

// JudgeSettings configure the judge draft check asks (a2h judge set).
// Only the name of the environment variable holding the key is stored.
type JudgeSettings struct {
	Type           string   `json:"type"`               // llm | decision | command
	Provider       string   `json:"provider,omitempty"` // llm: anthropic | openai; decision: generic | typesafe
	Model          string   `json:"model,omitempty"`
	BaseURL        string   `json:"base_url,omitempty"`
	KeyEnv         string   `json:"key_env,omitempty"`
	Command        []string `json:"command,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	// PassAbove and FailBelow (decision provider typesafe): the probability
	// of "yes" at or above which an item passes and at or below which it
	// fails; in between it is left for a subagent.
	PassAbove *float64 `json:"pass_above,omitempty"`
	FailBelow *float64 `json:"fail_below,omitempty"`
}

// Defaults of the decision provider typesafe.
const (
	TypeSafeBaseURL   = "https://api.typesafe.ai"
	TypeSafeModel     = "jev-1.14.0"
	TypeSafePassAbove = 0.65
	TypeSafeFailBelow = 0.05
)

// JudgeView is the judge configuration as shown: never the key, only
// whether its variable is set.
type JudgeView struct {
	Configured bool `json:"configured"`
	JudgeSettings
	KeyPresent bool     `json:"key_present"`
	JudgedBy   string   `json:"judged_by,omitempty"` // what records will say
	Types      []string `json:"types"`
}

var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// name is what records say about this judge.
func (j JudgeSettings) name() string {
	switch j.Type {
	case "llm":
		return "model:" + j.Model
	case "decision":
		if j.Provider == "typesafe" {
			return "decision:typesafe/" + j.Model
		}
		if j.Model != "" {
			return "decision:" + j.Model
		}
		if u, err := url.Parse(j.BaseURL); err == nil {
			return "decision:" + u.Host
		}
		return "decision"
	case "command":
		if len(j.Command) > 0 {
			return "command:" + commandName(j.Command)
		}
	}
	return "none"
}

// commandName is the program's file name, or the script's when the
// program is an interpreter (python3 my_judge.py → my_judge.py).
func commandName(cmd []string) string {
	name := filepath.Base(cmd[0])
	switch strings.TrimRight(name, "0123456789.") {
	case "python", "node", "sh", "bash", "zsh", "ruby", "perl", "deno", "bun", "php":
		for _, a := range cmd[1:] {
			if !strings.HasPrefix(a, "-") {
				return filepath.Base(a)
			}
		}
	}
	return name
}

func (j JudgeSettings) timeout() time.Duration {
	if j.TimeoutSeconds > 0 {
		return time.Duration(j.TimeoutSeconds) * time.Second
	}
	return DefaultJudgeTimeout * time.Second
}

func (j *JudgeSettings) validate() error {
	bad := func(format string, args ...any) error {
		return Invalid("invalid_judge", "see a2h judge set --help and docs/judge.md", format, args...)
	}
	if _, err := judge.Types.Lookup(j.Type); err != nil {
		return bad("unknown judge type %q; use %s", j.Type, strings.Join(judge.Types.Names(), ", "))
	}
	if (j.PassAbove != nil || j.FailBelow != nil) && !(j.Type == "decision" && j.Provider == "typesafe") {
		return bad("--pass-above and --fail-below apply to --type decision --provider typesafe")
	}
	if j.KeyEnv != "" && !envNameRE.MatchString(j.KeyEnv) {
		return bad("--key-env takes the name of an environment variable (e.g. ANTHROPIC_API_KEY), not the key itself")
	}
	if j.BaseURL != "" {
		u, err := url.Parse(j.BaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
			return bad("--base-url must be an http(s) URL without credentials")
		}
	}
	if j.TimeoutSeconds < 0 || j.TimeoutSeconds > 60 {
		return bad("--timeout is 1 to 60 seconds")
	}
	switch j.Type {
	case "llm":
		if j.Provider != "anthropic" && j.Provider != "openai" {
			return bad("an llm judge needs --provider anthropic or openai")
		}
		if j.Model == "" || j.KeyEnv == "" {
			return bad("an llm judge needs --model and --key-env")
		}
		j.Command = nil
	case "decision":
		if j.Provider == "" {
			j.Provider = "generic"
		}
		if _, err := judge.DecisionProviders.Lookup(j.Provider); err != nil {
			return bad("unknown decision provider %q; use %s", j.Provider, strings.Join(judge.DecisionProviders.Names(), ", "))
		}
		j.Command = nil
		if j.Provider == "typesafe" {
			if j.KeyEnv == "" {
				return bad("a typesafe judge needs --key-env (e.g. TYPESAFE_API_KEY)")
			}
			if j.Model == "" {
				j.Model = TypeSafeModel
			}
			if j.BaseURL == "" {
				j.BaseURL = TypeSafeBaseURL
			}
			if j.PassAbove == nil {
				j.PassAbove = ptrFloat(TypeSafePassAbove)
			}
			if j.FailBelow == nil {
				j.FailBelow = ptrFloat(TypeSafeFailBelow)
			}
			if *j.FailBelow < 0 || *j.PassAbove > 1 || *j.FailBelow >= *j.PassAbove {
				return bad("thresholds need 0 <= --fail-below < --pass-above <= 1")
			}
			break
		}
		if j.BaseURL == "" {
			return bad("a decision judge needs --base-url (its decision endpoint)")
		}
	case "command":
		if len(j.Command) == 0 {
			return bad("a command judge needs --command")
		}
		j.Provider, j.Model, j.BaseURL = "", "", ""
	}
	return nil
}

func ptrFloat(f float64) *float64 { return &f }

// impl is the judge that answers for j: by type, and for decision by
// provider (generic when none is stored, as before providers).
func (j JudgeSettings) impl() (port.Judge, error) {
	if j.Type == "decision" {
		p := j.Provider
		if p == "" {
			p = "generic"
		}
		return judge.DecisionProviders.Lookup(p)
	}
	return judge.Types.Lookup(j.Type)
}

func (j JudgeSettings) config(key string) port.JudgeConfig {
	c := port.JudgeConfig{Type: j.Type, Provider: j.Provider, Model: j.Model, BaseURL: j.BaseURL, APIKey: key, Command: j.Command}
	if j.PassAbove != nil {
		c.PassAbove = *j.PassAbove
	}
	if j.FailBelow != nil {
		c.FailBelow = *j.FailBelow
	}
	return c
}

func (s *Service) getenv(name string) string {
	if s.Getenv == nil || name == "" {
		return ""
	}
	return s.Getenv(name)
}

func (s *Service) judgeSettings() (*JudgeSettings, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	raw, ok, err := st.Meta(context.Background(), judgeMetaKey)
	if err != nil {
		return nil, Internal(err, "")
	}
	if !ok || raw == "" {
		return nil, nil
	}
	var j JudgeSettings
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return nil, nil
	}
	return &j, nil
}

func (s *Service) judgeView(j *JudgeSettings) *JudgeView {
	v := &JudgeView{Types: judge.Types.Names()}
	if j == nil {
		return v
	}
	v.Configured, v.JudgeSettings, v.JudgedBy = true, *j, j.name()
	v.KeyPresent = j.KeyEnv != "" && s.getenv(j.KeyEnv) != ""
	if v.TimeoutSeconds == 0 {
		v.TimeoutSeconds = DefaultJudgeTimeout
	}
	return v
}

// JudgeShow returns the judge configuration.
func (s *Service) JudgeShow() (*JudgeView, error) {
	j, err := s.judgeSettings()
	if err != nil {
		return nil, err
	}
	return s.judgeView(j), nil
}

// JudgeSet stores the judge configuration.
func (s *Service) JudgeSet(j JudgeSettings, dryRun bool) (*JudgeView, error) {
	if err := j.validate(); err != nil {
		return nil, err
	}
	if !dryRun {
		raw, _ := json.Marshal(j)
		if err := s.setMeta(judgeMetaKey, string(raw)); err != nil {
			return nil, err
		}
	}
	return s.judgeView(&j), nil
}

// JudgeClear removes the judge configuration: drafts are then judged by a
// subagent.
func (s *Service) JudgeClear(dryRun bool) (*JudgeView, error) {
	if !dryRun {
		if err := s.setMeta(judgeMetaKey, ""); err != nil {
			return nil, err
		}
	}
	return s.judgeView(nil), nil
}

func (s *Service) setMeta(key, value string) error {
	st, err := s.open()
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.SetMeta(context.Background(), key, value); err != nil {
		return Internal(err, "")
	}
	return nil
}

// JudgeError says why the semantic items were not judged.
type JudgeError struct {
	Code    string `json:"code"` // judge_not_configured | judge_key_missing | judge_timeout | judge_failed | judge_bad_answer | skipped_blocked | judge_deferred
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"` // the variable name, the timeout, or what went wrong (not translated)
}

// localize fills in Message in lang.
func (e *JudgeError) localize(lang string) *JudgeError {
	if e != nil {
		e.Message = i18n.T(lang, "judge_err."+e.Code, e.Detail)
	}
	return e
}

// askJudge runs the configured judge once with its timeout and checks
// the answers. It never blocks longer than the timeout and never retries.
func (s *Service) askJudge(st port.Store, j *JudgeSettings, req port.JudgeRequest, policyVersion string) ([]port.JudgeAnswer, string, *JudgeError) {
	answers, by, _, jerr := s.callJudge(st, j, req, policyVersion, true)
	return answers, by, jerr
}

// callJudge is askJudge, with or without the cache, also returning the
// usage the judge reported.
func (s *Service) callJudge(st port.Store, j *JudgeSettings, req port.JudgeRequest, policyVersion string, useCache bool) ([]port.JudgeAnswer, string, *port.JudgeUsage, *JudgeError) {
	if j == nil {
		return nil, "none", nil, &JudgeError{Code: "judge_not_configured"}
	}
	impl, err := j.impl()
	if err != nil {
		return nil, "none", nil, &JudgeError{Code: "judge_failed", Detail: err.Error()}
	}
	key := s.getenv(j.KeyEnv)
	if j.KeyEnv != "" && key == "" {
		return nil, "none", nil, &JudgeError{Code: "judge_key_missing", Detail: j.KeyEnv}
	}
	by := j.name()
	cacheKey := judgeCacheKey(*j, policyVersion, req)
	ctx := context.Background()
	if useCache {
		if cachedBy, items, err := st.JudgeCache(ctx, cacheKey); err == nil && items != nil {
			return answersOf(items), cachedBy, nil, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, j.timeout())
	defer cancel()
	var answers []port.JudgeAnswer
	var usage *port.JudgeUsage
	if m, ok := impl.(port.MeteredJudge); ok {
		answers, usage, err = m.JudgeMetered(ctx, j.config(key), req)
	} else {
		answers, err = impl.Judge(ctx, j.config(key), req)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, "none", nil, &JudgeError{Code: "judge_timeout", Detail: j.timeout().String()}
		}
		msg := err.Error()
		if key != "" {
			msg = strings.ReplaceAll(msg, key, "***")
		}
		return nil, "none", nil, &JudgeError{Code: "judge_failed", Detail: msg}
	}
	if ps := judge.Check(answers, req.Questions, req.Draft, true); len(ps) > 0 {
		return nil, "none", usage, &JudgeError{Code: "judge_bad_answer", Detail: ps[0].ID + ": " + ps[0].Message}
	}
	if useCache {
		_ = st.SaveJudgeCache(context.Background(), cacheKey, by, records(req.Questions, answers))
	}
	return answers, by, usage, nil
}

// pending is req with only the questions answers leave open (no answer,
// or ok null): what a subagent still has to judge.
func pending(req port.JudgeRequest, answers []port.JudgeAnswer) port.JudgeRequest {
	done := map[string]bool{}
	for _, a := range answers {
		if a.OK != nil {
			done[a.ID] = true
		}
	}
	out := req
	out.Questions = []port.JudgeQuestion{}
	for _, q := range req.Questions {
		if !done[q.ID] {
			out.Questions = append(out.Questions, q)
		}
	}
	return out
}

// judgeCacheKey identifies an answer: the whole judge configuration (type,
// provider, model, URL, command, key variable name), the policy version and
// the request.
func judgeCacheKey(j JudgeSettings, policyVersion string, req port.JudgeRequest) string {
	j.TimeoutSeconds = 0
	conf, _ := json.Marshal(j)
	raw, _ := json.Marshal(req)
	sum := sha256.Sum256([]byte(string(conf) + "\n" + policyVersion + "\n" + string(raw)))
	return hex.EncodeToString(sum[:])
}

// records pairs questions with their answers for storage.
func records(qs []port.JudgeQuestion, answers []port.JudgeAnswer) []domain.JudgeRecord {
	byID := map[string]port.JudgeAnswer{}
	for _, a := range answers {
		byID[a.ID] = a
	}
	out := make([]domain.JudgeRecord, 0, len(qs))
	for _, q := range qs {
		r := domain.JudgeRecord{RuleID: q.ID, Question: q.Question, Strength: q.Strength}
		if a, ok := byID[q.ID]; ok {
			r.OK, r.Quote, r.Reason = a.OK, a.Quote, a.Reason
		}
		out = append(out, r)
	}
	return out
}

func answersOf(items []domain.JudgeRecord) []port.JudgeAnswer {
	out := make([]port.JudgeAnswer, 0, len(items))
	for _, it := range items {
		out = append(out, port.JudgeAnswer{ID: it.RuleID, OK: it.OK, Quote: it.Quote, Reason: it.Reason})
	}
	return out
}

func questionsOf(items []domain.JudgeRecord) []port.JudgeQuestion {
	out := make([]port.JudgeQuestion, 0, len(items))
	for _, it := range items {
		out = append(out, port.JudgeQuestion{ID: it.RuleID, Question: it.Question, Strength: it.Strength})
	}
	return out
}

// JudgeTestResult is what a2h judge test reports.
type JudgeTestResult struct {
	OK        bool               `json:"ok"`
	JudgedBy  string             `json:"judged_by"`
	LatencyMS int64              `json:"latency_ms"`
	Answers   []port.JudgeAnswer `json:"answers,omitempty"`
	Error     *JudgeError        `json:"error,omitempty"`
}

// JudgeTest asks the configured judge about a synthetic draft, bypassing
// the cache.
func (s *Service) JudgeTest(lang string) (*JudgeTestResult, error) {
	j, err := s.judgeSettings()
	if err != nil {
		return nil, err
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	p, err := st.LoadPolicy(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	req := port.JudgeRequest{Lang: lang, Recipients: []port.JudgeRecipient{{Address: "张总", Relation: "老板"}}}
	if lang == "en" {
		req.Draft = "Dana, the API ships Thursday, not Tuesday: the callback signatures failed in testing. The fix lands today."
		req.Recipients = []port.JudgeRecipient{{Address: "Dana", Relation: "Manager"}}
	} else {
		req.Draft = "张总，接口要延期到周四，原因是联调发现回调签名问题，今天修完。"
	}
	// The policy's own insults rule, when it has one, and a fixed question.
	if r := p.Rule("no_insults"); r != nil {
		req.Questions = append(req.Questions, port.JudgeQuestion{ID: r.ID, Question: i18n.T(lang, "judge.q."+r.Kind(), r.Statement), Strength: r.Strength})
	}
	if lang == "en" {
		req.Questions = append(req.Questions, port.JudgeQuestion{ID: "conclusion_first", Question: "Does the draft lead with the conclusion?", Strength: "should"})
	} else {
		req.Questions = append(req.Questions, port.JudgeQuestion{ID: "conclusion_first", Question: "草稿是否先说结论？", Strength: "should"})
	}
	start := time.Now()
	// A fresh policy version in the cache key makes every test a real call.
	answers, by, jerr := s.askJudge(st, j, req, "test:"+start.Format(time.RFC3339Nano))
	return &JudgeTestResult{OK: jerr == nil, JudgedBy: by, LatencyMS: time.Since(start).Milliseconds(), Answers: answers, Error: jerr.localize(lang)}, nil
}
