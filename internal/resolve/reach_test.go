package resolve

import (
	"errors"
	"reflect"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func TestReachFor(t *testing.T) {
	s := func(v string) *string { return &v }
	p := &domain.Policy{
		Locale: "zh-CN",
		Knobs:  &domain.Knobs{Timing: &domain.Timing{Timezone: s("Asia/Shanghai"), QuietHours: s("22:00-09:00")}},
		Roles:  []domain.Role{{ID: "boss", Name: "老板", Knobs: &domain.Knobs{Honorific: s("老板")}}},
		Contacts: []domain.Contact{
			{ID: "c_zhang", Name: "张总", Roles: []domain.ContactRole{{Role: "boss", Primary: true}},
				Knobs: &domain.Knobs{Honorific: s("张总"), Timing: &domain.Timing{QuietHours: s("21:00-10:00")}},
				Accounts: domain.Accounts{
					{Platform: "lark", Fields: map[string]string{"open_id": "ou_zhang"}},
					{Platform: "wechat", Fields: map[string]string{"wxid": "wxid_work"}, Label: "work"},
					{Platform: "wechat", Primary: true, Fields: map[string]string{"wxid": "wxid_zhang"}},
				}},
			{ID: "c_new", Name: "新人"},
		},
	}
	r, err := ReachFor(p, "c_zhang", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Honorific != "张总" || r.QuietHours != "21:00-10:00" || r.Timezone != "Asia/Shanghai" || r.Locale != "zh-CN" || r.PrimaryPlatform != "wechat" {
		t.Errorf("reach: %+v", r)
	}
	if !reflect.DeepEqual(r.Platforms, []string{"wechat", "lark"}) || r.Accounts[0].Fields["wxid"] != "wxid_zhang" || len(r.Accounts) != 3 {
		t.Errorf("accounts: %v %+v", r.Platforms, r.Accounts)
	}
	r, err = ReachFor(p, "c_zhang", "WeChat")
	if err != nil || len(r.Accounts) != 2 || !r.Accounts[0].Primary || r.Accounts[1].Label != "work" {
		t.Errorf("wechat only: %+v %v", r, err)
	}
	if r, err := ReachFor(p, "c_zhang", "feishu"); err != nil || r.Accounts[0].Platform != "lark" {
		t.Errorf("alias: %+v %v", r, err)
	}
	var na *NoAccountError
	if _, err := ReachFor(p, "c_zhang", "slack"); !errors.As(err, &na) || !reflect.DeepEqual(na.Platforms, []string{"wechat", "lark"}) {
		t.Errorf("no slack account: %v", err)
	}
	if r, err := ReachFor(p, "c_new", ""); err != nil || len(r.Accounts) != 0 || len(r.Platforms) != 0 || r.QuietHours != "22:00-09:00" {
		t.Errorf("no accounts: %+v %v", r, err)
	}
	var nf *NotFoundError
	if _, err := ReachFor(p, "c_nobody", ""); !errors.As(err, &nf) {
		t.Errorf("unknown contact: %v", err)
	}
}
