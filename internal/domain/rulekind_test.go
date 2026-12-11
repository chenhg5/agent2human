package domain

import "testing"

func TestApplyKindAndInferCheck(t *testing.T) {
	cases := []struct {
		kind, text, check string
		strength, cat     string
		over              bool
	}{
		{"should", "先说结论", "", "should", "content", true},
		{"must", "最多 3 行", "max_lines", "must", "content", false},
		{"should", "At most 200 characters", "max_chars", "should", "content", true},
		{"avoid", "不用表情", "emoji_max", "avoid", "content", true},
		{"avoid", "Never say \"guarantee\" or \"promise\"", "forbid_terms", "avoid", "content", true},
		{"no_topic", "不能谈「融资」", "forbid_terms", "must", "taboo", false},
		{"no_topic", "薪酬", "", "must", "taboo", false},
		{"must", "一定要提「截止时间」", "", "must", "content", false},
		{"must", "不要说「保证」", "forbid_terms", "must", "content", false},
		{"approve", "预算相关先给我看，最多 3 行", "", "must", "approval", false},
		{"avoid", "don't say 'maybe'", "", "avoid", "content", true},
	}
	for _, c := range cases {
		var r Rule
		if err := r.ApplyKind(c.kind, c.text); err != nil {
			t.Fatal(err)
		}
		typ, _ := r.Check["type"].(string)
		if typ != c.check || r.Strength != c.strength || r.Category != c.cat || r.IsOverridable() != c.over || r.Kind() != c.kind {
			t.Errorf("%s %q: check %q strength %s category %s overridable %v kind %s", c.kind, c.text, typ, r.Strength, r.Category, r.IsOverridable(), r.Kind())
		}
		if ps := ValidateCheckSpec("check", r.Check); r.Check != nil && len(ps) > 0 {
			t.Errorf("%q: invalid check %v", c.text, ps)
		}
	}
	var r Rule
	if r.ApplyKind("sometimes", "x") == nil {
		t.Error("unknown kind accepted")
	}
}

func TestCheckTag(t *testing.T) {
	for _, ok := range []string{"大客户", "key_account", "VIP 2026"} {
		if CheckTag(ok) != nil {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", " x", "a:b", "a,b", "a\nb", "一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一"} {
		if CheckTag(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if NormalizeStatement("  Lead  with the Conclusion. ") != NormalizeStatement("lead with the conclusion") {
		t.Error("normalize")
	}
}
