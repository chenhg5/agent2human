package resolve

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func aboutPolicy() *domain.Policy {
	return &domain.Policy{
		Contacts: []domain.Contact{
			{ID: "c_zhang", Name: "张总", Aliases: []string{"老张"}},
			{ID: "c_li", Name: "李工", ReportsTo: "c_zhang", Responsibilities: []string{"支付接口"}},
			{ID: "c_chen", Name: "陈工", ReportsTo: "c_li", Responsibilities: []string{"运维"}},
			{ID: "c_wu", Name: "吴工", Title: "运维工程师", Notes: "周末负责值班"},
			{ID: "c_ann", Name: "Ann", Org: "Acme", Responsibilities: []string{"ops", "on-call"}, Attrs: map[string]string{"region": "华东"}},
			{ID: "c_bob", Name: "Bob", Title: "Developer", Notes: "knows ops tooling"},
		},
		Attributes: []domain.AttributeDef{{Name: "region", Type: "text", Description: "区域", Searchable: true}},
		Groups: []domain.Group{
			{ID: "g_pay", Name: "支付项目", Kind: "project", Purpose: "支付接口重构，12 月底上线", Aliases: []string{"payments"},
				Members: []domain.GroupMember{{Contact: "c_chen", Role: "运维"}, {Contact: "c_li", Role: "后端负责人"}}, Links: []string{"g_pay_chat"}},
			{ID: "g_pay_chat", Name: "支付对接群", Kind: "chat", Members: []domain.GroupMember{{Contact: "c_zhang", Key: true}}},
		},
	}
}

func TestAbout(t *testing.T) {
	cases := []struct {
		name, q string
		want    string // contact:score in order
		groups  string
	}{
		{"group role beats title", "支付项目今晚要发版，需要运维值守", "c_chen:160 c_wu:25", "g_pay[g_pay_chat]"},
		{"group named, no role: all members", "支付项目的进度怎么样", "c_chen:30 c_li:30", "g_pay[g_pay_chat]"},
		{"purpose phrase names the group", "支付接口重构还要多久", "c_li:90 c_chen:30", "g_pay[g_pay_chat]"},
		{"responsibility only", "支付接口报错了找谁", "c_li:60", ""},
		{"alias", "问一下老张", "c_zhang:15", ""},
		{"english words, not substrings", "who handles ops for payments?", "c_ann:60 c_chen:30 c_li:30 c_bob:5", "g_pay[g_pay_chat]"},
		{"no partial english word", "shops and developers", "", ""},
		{"searchable attribute and org", "华东的 Acme 客户", "c_ann:30", ""},
		{"chat by name", "在支付对接群里说一声", "c_zhang:30", "g_pay_chat[g_pay_chat]"},
		{"nothing", "周末团建", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := About(aboutPolicy(), c.q)
			var got []string
			for _, m := range r.Matches {
				got = append(got, m.Contact+":"+itoa(m.Score))
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("matches %v, want %s\n%+v", got, c.want, r.Matches)
			}
			var gs []string
			for _, g := range r.Groups {
				gs = append(gs, g.ID+"["+strings.Join(g.Chats, ",")+"]")
			}
			if strings.Join(gs, " ") != c.groups {
				t.Errorf("groups %v, want %s", gs, c.groups)
			}
		})
	}
}

func TestAboutFallbackAndReasons(t *testing.T) {
	r := About(aboutPolicy(), "支付项目今晚要发版，需要运维值守")
	m := r.Matches[0]
	if len(m.Fallback) != 1 || m.Fallback[0].Contact != "c_li" {
		t.Errorf("fallback %+v", m.Fallback)
	}
	if m.Reasons[0].Kind != "group_role" || m.Reasons[0].Group != "g_pay" || m.Reasons[0].Term != "运维" || m.Reasons[1].Kind != "responsibility" {
		t.Errorf("reasons %+v", m.Reasons)
	}
	if r.Matches[1].Contact != "c_wu" || r.Matches[1].Fallback != nil {
		t.Errorf("no fallback without reports_to: %+v", r.Matches[1])
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
