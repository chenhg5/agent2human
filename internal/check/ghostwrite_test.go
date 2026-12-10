package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func TestGhostwriteRisks(t *testing.T) {
	cats := []domain.Sensitivity{{ID: "roadmap", Terms: []string{"路线图"}}}
	for _, tc := range []struct{ text, want string }{
		{"好的，收到", ""},
		{"周五一定能上线", "commitment"},
		{"不能保证周五上线", ""},
		{"路线图下周发你", "sensitive:roadmap"},
		{"报价我晚点发", "money"},
		{"他下个月离职", "personnel"},
		{"I guarantee the invoice goes out today", "commitment,money"},
	} {
		if got := strings.Join(GhostwriteRisks(tc.text, "zh-CN", cats), ","); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
}
