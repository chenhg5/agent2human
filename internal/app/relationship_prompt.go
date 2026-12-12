package app

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
)

func relationshipMemoryPrompt(lang, direction, text string, kinds []domain.MemoryKind, source string) string {
	ks := make([]domain.MemoryKind, len(kinds))
	copy(ks, kinds)
	for i := range ks {
		if i18n.Has(lang, "memory.kind."+ks[i].Name+".name") {
			ks[i].DisplayName = i18n.T(lang, "memory.kind."+ks[i].Name+".name")
		}
		if strings.HasPrefix(ks[i].About, "memory.kind.") {
			ks[i].About = i18n.T(lang, ks[i].About)
		}
	}
	encoded, _ := json.Marshal(ks)
	body, _ := json.Marshal(text)
	if direction == "out" {
		return i18n.T(lang, "relationship.memory.out", string(encoded), source, string(body), source, source)
	}
	return i18n.T(lang, "relationship.memory.in", string(encoded), source, string(body), source)
}

func relationshipOutcomePrompt(lang, incoming, outgoing, messageID string) string {
	in, _ := json.Marshal(incoming)
	out, _ := json.Marshal(outgoing)
	return i18n.T(lang, "relationship.outcome", messageID, string(out), string(in), messageID)
}

func replyLatency(out, in string) int64 {
	a, e1 := time.Parse(time.RFC3339, out)
	b, e2 := time.Parse(time.RFC3339, in)
	if e1 != nil || e2 != nil || b.Before(a) {
		return 0
	}
	return int64(b.Sub(a).Seconds())
}
