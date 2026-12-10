// Package policy handles YAML policy packs: the declarative description of
// principles, roles, contacts, scenarios and rules that `a2h policy apply`
// loads. T1 only ships the embedded default pack as a placeholder.
package policy

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

// FormatVersion is the policy pack format version this binary reads.
const FormatVersion = 1

//go:embed default.yaml
var defaultPack []byte

// DefaultPack returns the embedded default policy pack.
func DefaultPack() []byte { return append([]byte{}, defaultPack...) }

// Hash returns the hex SHA-256 of a pack's bytes.
func Hash(pack []byte) string {
	sum := sha256.Sum256(pack)
	return hex.EncodeToString(sum[:])
}
