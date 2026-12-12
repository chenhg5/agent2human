// Package policy reads, writes and compares YAML policy packs: the
// declarative description of knobs, roles, scenarios, platforms, contacts and
// rules that `a2h policy apply` loads. The format is documented in
// docs/policy.md.
package policy

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"gopkg.in/yaml.v3"
)

// FormatVersion is the policy pack format version this binary reads.
const FormatVersion = domain.PolicyFormat

//go:embed default.yaml
var defaultPackZH []byte

//go:embed default.en.yaml
var defaultPackEN []byte

// DefaultLanguages are the languages a default pack exists for.
var DefaultLanguages = []string{"zh", "en"}

// DefaultPack returns the embedded Chinese default policy pack.
func DefaultPack() []byte { return DefaultPackFor("zh") }

// DefaultPackFor returns the embedded default pack for a language ("zh" or
// "en"; anything else gives the Chinese pack).
func DefaultPackFor(lang string) []byte {
	if lang == "en" {
		return append([]byte{}, defaultPackEN...)
	}
	return append([]byte{}, defaultPackZH...)
}

// Hash returns the hex SHA-256 of b.
func Hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Problem is a validation failure with its location in the YAML source.
type Problem struct {
	Path    string `json:"path,omitempty"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

func (p Problem) String() string {
	var b strings.Builder
	if p.Line > 0 {
		fmt.Fprintf(&b, "line %d: ", p.Line)
	}
	if p.Path != "" {
		b.WriteString(p.Path + ": ")
	}
	b.WriteString(p.Message)
	return b.String()
}

// InvalidError lists everything wrong with a pack.
type InvalidError struct {
	Problems []Problem
}

func (e *InvalidError) Error() string {
	msg := e.Problems[0].String()
	if n := len(e.Problems) - 1; n > 0 {
		msg += fmt.Sprintf(" (and %d more)", n)
	}
	return msg
}

// Pack is a parsed policy pack with its source for locating problems.
type Pack struct {
	Policy *domain.Policy
	root   *yaml.Node
	// ScenarioNote says what became of the pack's scenarios (removed in
	// v0.11), or "" when it has none.
	ScenarioNote string
}

var lineRE = regexp.MustCompile(`line (\d+): (.*)`)

// Parse decodes and validates a pack. Unknown fields, type errors and
// invalid values are reported together, each with its line and field path.
// The returned policy is normalized (defaults filled, sorted by id).
func Parse(data []byte) (*Pack, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, &InvalidError{[]Problem{{Message: "the policy pack is empty"}}}
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, &InvalidError{yamlProblems(err)}
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, &InvalidError{[]Problem{{Line: 1, Message: "the policy pack must be a YAML mapping with version, roles, rules, ..."}}}
	}
	var p domain.Policy
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		return nil, &InvalidError{yamlProblems(err)}
	}
	pack := &Pack{Policy: &p, root: root.Content[0]}
	if ps := p.Validate(); len(ps) > 0 {
		return nil, pack.invalid(ps)
	}
	if p.Version != 0 && p.Version < 3 {
		// Format 1 and 2 had no clearance: the default packs' roles get
		// theirs, as the database migration (0008) does.
		p.ApplyDefaultRoleClearance()
	}
	p.Normalize()
	pack.ScenarioNote = RetireScenarios(&p)
	return pack, nil
}

// Locate converts domain problems to located problems using the pack's
// source. Paths may index lists by position ("roles[2]") or id ("roles[boss]").
func (pk *Pack) Locate(ps []domain.Problem) []Problem {
	out := make([]Problem, 0, len(ps))
	for _, p := range ps {
		lp := Problem{Path: p.Path, Message: p.Message}
		if pk != nil && pk.root != nil {
			if n := lookup(pk.root, p.Path); n != nil {
				lp.Line, lp.Column = n.Line, n.Column
			}
		}
		out = append(out, lp)
	}
	return out
}

func (pk *Pack) invalid(ps []domain.Problem) *InvalidError {
	return &InvalidError{pk.Locate(ps)}
}

func yamlProblems(err error) []Problem {
	var ps []Problem
	for _, m := range lineRE.FindAllStringSubmatch(err.Error(), -1) {
		n, _ := strconv.Atoi(m[1])
		msg := strings.ReplaceAll(m[2], "domain.", "")
		ps = append(ps, Problem{Line: n, Message: msg})
	}
	if len(ps) == 0 {
		ps = append(ps, Problem{Message: strings.TrimPrefix(err.Error(), "yaml: ")})
	}
	return ps
}

var segRE = regexp.MustCompile(`([^.\[\]]+)|\[([^\]]+)\]`)

// lookup walks a field path ("rules[3].check.type", "roles[boss].extends")
// and returns the deepest node it reaches.
func lookup(node *yaml.Node, path string) *yaml.Node {
	cur, found := node, node
	for _, m := range segRE.FindAllStringSubmatch(path, -1) {
		if cur == nil {
			break
		}
		switch {
		case m[1] != "" && cur.Kind == yaml.MappingNode:
			var next *yaml.Node
			for i := 0; i+1 < len(cur.Content); i += 2 {
				if cur.Content[i].Value == m[1] {
					next = cur.Content[i+1]
				}
			}
			cur = next
		case m[2] != "" && cur.Kind == yaml.SequenceNode:
			var next *yaml.Node
			if i, err := strconv.Atoi(m[2]); err == nil {
				if i >= 0 && i < len(cur.Content) {
					next = cur.Content[i]
				}
			} else {
				for _, item := range cur.Content {
					if v := lookup(item, "id"); v != nil && v != item && v.Value == m[2] {
						next = item
					}
				}
			}
			cur = next
		default:
			cur = nil
		}
		if cur != nil {
			found = cur
		}
	}
	return found
}

// Marshal writes a policy as a YAML pack.
func Marshal(p *domain.Policy) ([]byte, error) {
	cp := Clone(p)
	cp.Version = cp.ExportFormat()
	for i := range cp.Rules {
		cp.Rules[i].Version = 0
	}
	cp.Scenarios = nil // removed in v0.11: never exported
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(cp); err != nil {
		return nil, err
	}
	enc.Close()
	return b.Bytes(), nil
}

// Clone deep-copies a policy.
func Clone(p *domain.Policy) *domain.Policy {
	raw, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	var cp domain.Policy
	if err := json.Unmarshal(raw, &cp); err != nil {
		panic(err)
	}
	return &cp
}

// Snapshot returns the canonical JSON of a policy and its hash; the hash
// identifies a policy version.
func Snapshot(p *domain.Policy) ([]byte, string) {
	cp := *p // empty and nil lists must hash the same
	if cp.Roles == nil {
		cp.Roles = []domain.Role{}
	}
	if cp.Scenarios == nil {
		cp.Scenarios = []domain.Scenario{}
	}
	if cp.Contacts == nil {
		cp.Contacts = []domain.Contact{}
	}
	if cp.Rules == nil {
		cp.Rules = []domain.Rule{}
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		panic(err)
	}
	return raw, Hash(raw)
}
