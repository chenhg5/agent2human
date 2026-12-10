package domain

import (
	"reflect"
	"testing"
)

func TestTextHash(t *testing.T) {
	same := []string{"a\nb", "a\r\nb", "\n\na  \nb\t\n", "a\rb"}
	for _, s := range same {
		if TextHash(s) != TextHash("a\nb") {
			t.Errorf("TextHash(%q) differs", s)
		}
	}
	for _, s := range []string{"a b", "ab", "a\n\nb", " a\nb"} {
		if TextHash(s) == TextHash("a\nb") {
			t.Errorf("TextHash(%q) should differ", s)
		}
	}
}

func TestParseSeq(t *testing.T) {
	if n, ok := ParseSeq("ck", "ck_0042"); !ok || n != 42 || CheckID(42) != "ck_0042" {
		t.Errorf("ck_0042: %d %v", n, ok)
	}
	if n, ok := ParseSeq("ml", "ml_12345"); !ok || n != 12345 || MessageID(n) != "ml_12345" {
		t.Errorf("ml_12345: %d %v", n, ok)
	}
	for _, bad := range []string{"ck_42", "ck_0000", "ml_0001", "ck_-001", "", "ck_00a1"} {
		if _, ok := ParseSeq("ck", bad); ok {
			t.Errorf("ParseSeq(ck, %q) should fail", bad)
		}
	}
}

func TestMessageFlags(t *testing.T) {
	h := TextHash("final")
	cases := []struct {
		name  string
		m     MessageRecord
		ck    *CheckRecord
		flags []string
	}{
		{"checked", MessageRecord{TextSHA256: h}, &CheckRecord{TextSHA256: h, Approval: "none"}, nil},
		{"changed", MessageRecord{TextSHA256: TextHash("other")}, &CheckRecord{TextSHA256: h, Approval: "none"}, []string{"text_changed_after_check"}},
		{"unchecked", MessageRecord{TextSHA256: h}, nil, []string{"unchecked"}},
		{"approval missing", MessageRecord{TextSHA256: h}, &CheckRecord{TextSHA256: h, Approval: "required"}, []string{"approval_missing"}},
		{"approved", MessageRecord{TextSHA256: h, ApprovedBy: "本人"}, &CheckRecord{TextSHA256: h, Approval: "required"}, nil},
		{"blank approver", MessageRecord{TextSHA256: h, ApprovedBy: "  "}, &CheckRecord{TextSHA256: h, Approval: "required"}, []string{"approval_missing"}},
		{"all three causes but no check", MessageRecord{TextSHA256: h, Approval: "required"}, nil, []string{"unchecked", "approval_missing"}},
		{"changed and unapproved", MessageRecord{TextSHA256: "x"}, &CheckRecord{TextSHA256: h, Approval: "required"}, []string{"text_changed_after_check", "approval_missing"}},
	}
	for _, c := range cases {
		m := c.m
		m.SetFlags(c.ck)
		if got := m.Flags(); !reflect.DeepEqual(got, c.flags) {
			t.Errorf("%s: flags %v, want %v", c.name, got, c.flags)
		}
		if m.Approval != "none" && m.Approval != "required" {
			t.Errorf("%s: approval %q", c.name, m.Approval)
		}
	}
}
