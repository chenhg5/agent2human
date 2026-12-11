package port

import "context"

// JudgeConfig selects and reaches a judge. APIKey is read from the
// environment variable the user named; a2h never stores it, prints it or
// puts it in an error.
type JudgeConfig struct {
	Type     string   // llm | decision | command
	Provider string   // llm: anthropic | openai (any OpenAI-compatible API); decision: generic | typesafe
	Model    string   // llm and decision: the model id
	BaseURL  string   // llm: "" for the provider's default; decision: the endpoint
	APIKey   string   // from the environment
	Command  []string // command: the program and its arguments
	// PassAbove and FailBelow map a probability that the draft meets an
	// item (decision judges that give one): at or above PassAbove it
	// passes, at or below FailBelow it fails, in between it is left for a
	// subagent (ok null).
	PassAbove float64
	FailBelow float64
}

// JudgeQuestion is one semantic item; yes (ok) means the draft meets it.
type JudgeQuestion struct {
	ID       string `json:"id"` // the rule id
	Question string `json:"question"`
	Strength string `json:"strength"` // must | should | avoid
}

// JudgeRecipient is all a judge learns about who the draft is for.
type JudgeRecipient struct {
	Address  string `json:"address"`  // how the draft addresses them
	Relation string `json:"relation"` // their role, e.g. 老板
}

// JudgeRequest is the uniform input of every judge.
type JudgeRequest struct {
	Lang       string           `json:"lang"` // zh | en: the language reasons are written in
	Draft      string           `json:"draft"`
	Recipients []JudgeRecipient `json:"recipients"`
	Questions  []JudgeQuestion  `json:"questions"`
}

// JudgeAnswer is the uniform answer to one question. OK nil means the
// judge could not tell (cannot_judge).
type JudgeAnswer struct {
	ID     string `json:"rule_id"`
	OK     *bool  `json:"ok"`
	Quote  string `json:"quote"`
	Reason string `json:"reason"`
}

// Judge answers the questions about a draft. Implementations make one
// attempt, honour ctx (a2h gives them a few seconds), never retry, and
// never put the key in an error.
type Judge interface {
	Judge(ctx context.Context, cfg JudgeConfig, req JudgeRequest) ([]JudgeAnswer, error)
}

// JudgeUsage is what one call to a judge consumed, when it says so.
type JudgeUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// MeteredJudge is a judge that also reports its usage (a2h judge eval
// adds it up).
type MeteredJudge interface {
	Judge
	JudgeMetered(ctx context.Context, cfg JudgeConfig, req JudgeRequest) ([]JudgeAnswer, *JudgeUsage, error)
}
