package domain

import "testing"

func TestNormalizeIdentity(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"phone:+86 138-0000-0000", "phone:+8613800000000", false},
		{"phone:13800000000", "phone:+8613800000000", false},
		{"phone:0086 138 0000 0000", "phone:+8613800000000", false},
		{"phone:+1 (415) 555-0100", "phone:+14155550100", false},
		{"PHONE:+44 20 7946 0000", "phone:+442079460000", false},
		{"phone:0138000000", "", true},         // no country code
		{"phone:+0123456789", "", true},        // leading 0 after +
		{"phone:+86138000000001234", "", true}, // too long
		{"phone:138x0000", "", true},           // letters
		{"email: Zhang@Example.COM ", "email:zhang@example.com", false},
		{"email:no-at-sign.example.com", "", true},
		{"email:a@b", "", true},
		{"lark_open_id:ou_abc123", "lark_open_id:ou_abc123", false},
		{"lark_union_id:on_xyz", "lark_union_id:on_xyz", false},
		{"lark_union_id:on xyz", "", true},
		{"slack_user_id:u024be7lh", "slack_user_id:U024BE7LH", false},
		{"fax:123", "", true},
		{"phone:", "", true},
		{"no-colon", "", true},
	}
	for _, tc := range cases {
		got, err := ParseIdentity(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q: want error, got %s", tc.in, got)
			}
			continue
		}
		if err != nil || got.String() != tc.want {
			t.Errorf("%q: got %s, %v; want %s", tc.in, got, err, tc.want)
		}
	}
}
