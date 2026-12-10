package i18n

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func TestCatalogsMatch(t *testing.T) {
	zh, en := strings.Join(Keys(ZH), "\n"), strings.Join(Keys(EN), "\n")
	if zh != en {
		t.Fatalf("zh and en catalogs have different keys:\nzh:\n%s\n\nen:\n%s", zh, en)
	}
}

func TestEnglishCatalogHasNoCJK(t *testing.T) {
	for _, k := range Keys(EN) {
		for _, r := range catalog[EN][k] {
			if r >= 0x2E80 && r <= 0x9FFF || r >= 0xFF00 && r <= 0xFFEF {
				t.Errorf("en %s contains %q", k, r)
			}
		}
	}
}

func TestForBrief(t *testing.T) {
	cases := []struct {
		locale string
		lang   any
		want   string
	}{{"en-US", "zh", "en"}, {"en-GB", nil, "en"}, {"zh-CN", "en", "zh"}, {"ja-JP", "en", "en"}, {"ja-JP", "zh", "zh"}, {"", nil, "zh"}}
	for _, tc := range cases {
		if got := ForBrief(tc.locale, tc.lang); got != tc.want {
			t.Errorf("ForBrief(%q, %v) = %s, want %s", tc.locale, tc.lang, got, tc.want)
		}
	}
}

func TestRender(t *testing.T) {
	cases := []struct {
		lang, want string
		msg        domain.Message
	}{
		{"zh", "去掉全部表情（现在 2 个）", domain.Msg("emoji.none", 2)},
		{"en", "Remove all emoji (now 2)", domain.Msg("emoji.none", 2)},
		{"mixed", "去掉全部表情（现在 2 个）", domain.Msg("emoji.none", 2)},
		{"zh", "删除或改写「a」、「b」", domain.Msg("terms.suggest", []string{"a", "b"})},
		{"en", `Remove or reword "a", "b"`, domain.Msg("terms.suggest", []string{"a", "b"})},
		{"en", "Write in English; proper nouns can stay as they are", domain.Msg("language.suggest", domain.Msg("language.en"))},
		{"en", "[missing:nope]", domain.Msg("nope")},
		{"en", "", domain.Message{}},
	}
	for _, tc := range cases {
		if got := Render(tc.lang, tc.msg); got != tc.want {
			t.Errorf("%s %v: %q, want %q", tc.lang, tc.msg, got, tc.want)
		}
	}
}
