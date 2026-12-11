package cli

import "github.com/chenhg5/agent2human/internal/app"

// FlagType is the value type of a flag.
type FlagType string

const (
	FlagString FlagType = "string"
	FlagBool   FlagType = "bool"
	FlagInt    FlagType = "int"
)

// Flag is a long flag (--name). Short flags are not supported.
type Flag struct {
	Name        string   `json:"name"`
	Type        FlagType `json:"type"`
	Required    bool     `json:"required"`
	Default     any      `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Env         string   `json:"env,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`  // value is masked as *** when errors echo the input
	Repeatable  bool     `json:"repeatable,omitempty"` // may be given several times; values collect in order
	Identity    bool     `json:"identity,omitempty"`   // value is kind:value; echoed masked (phone/email values hidden)
	Description string   `json:"description"`
	// Hidden flags are still accepted but left out of help and a2h schema
	// (kept for older agents).
	Hidden bool `json:"-"`
}

// scenarioFlag is accepted from older agents and ignored (scenarios were
// removed in v0.11); the result carries the warning scenario_ignored.
var scenarioFlag = Flag{Name: "scenario", Type: FlagString, Hidden: true, Description: "Ignored: scenarios were removed in v0.11 (warning scenario_ignored)"}

// Arg is an optional positional argument. Only a few commands take one
// (e.g. `a2h schema [command]`); everything else uses long flags.
type Arg struct {
	Name        string `json:"name"`
	Variadic    bool   `json:"variadic"`
	Description string `json:"description"`
}

// Example is one usage example; help shows examples first.
type Example struct {
	Command string `json:"command"`
	Comment string `json:"comment,omitempty"`
}

// Command is the single source of truth for a command: help text and
// `a2h schema` are both generated from it.
type Command struct {
	Name     string    `json:"name"` // full path, e.g. "init" or "policy apply"
	Summary  string    `json:"summary"`
	Examples []Example `json:"examples"`
	Flags    []Flag    `json:"flags"`
	Arg      *Arg      `json:"arg,omitempty"`
	Mutates  bool      `json:"mutates"` // has side effects; gets --dry-run
	// Decides records a decision of the user (an approval, a confirmed
	// setup): it gets --via and --said, as does every command with --yes.
	Decides   bool                        `json:"decides,omitempty"`
	ExitCodes []int                       `json:"exit_codes"`
	Output    string                      `json:"output"`
	Run       func(*Context) (any, error) `json:"-"`
	// Hidden commands still run but are left out of help, a2h schema and
	// suggestions (kept for older agents).
	Hidden bool `json:"-"`
}

var dryRunFlag = Flag{
	Name:        "dry-run",
	Type:        FlagBool,
	Default:     false,
	Description: "Preview the changes as a structured diff and write nothing; exits 10",
}

// GlobalFlags apply to every command.
var GlobalFlags = []Flag{
	{Name: "format", Type: FlagString, Default: "auto", Enum: []string{"auto", "json", "text"}, Env: "A2H_FORMAT",
		Description: "Output format; auto = text on a terminal, JSON otherwise"},
	{Name: "help", Type: FlagBool, Default: false, Description: "Show help for the command (also -h, or a2h help <command>)"},
}

// decisionFlags say where the user made a decision and what they said;
// commands that record one (Decides, or a --yes confirmation) get them.
var decisionFlags = []Flag{
	{Name: "via", Type: FlagString, Enum: []string{"cli", "web", "chat"}, Description: "Where the user decided: chat (in the conversation with you), web or cli (default)"},
	{Name: "said", Type: FlagString, Sensitive: true, Description: "The user's own words when they agreed in the conversation (kept with the record)"},
}

// AllFlags returns the command's own flags plus --dry-run when it mutates
// and --via and --said when it records a decision.
func (c *Command) AllFlags() []Flag {
	flags := append([]Flag{}, c.Flags...)
	if c.Mutates {
		flags = append(flags, dryRunFlag)
	}
	if c.decides() {
		flags = append(flags, decisionFlags...)
	}
	return flags
}

func (c *Command) decides() bool {
	if c.Decides {
		return true
	}
	for _, f := range c.Flags {
		if f.Name == "yes" {
			return true
		}
	}
	return false
}

// DryRun is returned by a mutating command run with --dry-run. The CLI exits 10.
type DryRun struct {
	DryRun  bool     `json:"dry_run"`
	Command string   `json:"command"`
	Changes []Change `json:"changes"`
	Details any      `json:"details,omitempty"` // command-specific preview, e.g. merge conflicts
}

// Change is one entry of a structured diff.
type Change = app.Change

// Raw is output written to stdout as-is, ignoring --format (e.g. a YAML export).
type Raw []byte
