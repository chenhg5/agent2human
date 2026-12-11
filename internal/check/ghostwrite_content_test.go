package check

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// contentCases: what a ghostwritten message says by content. want lists
// the content kinds; "" means no content risk. Money, promise and
// personnel words are left out of these sentences on purpose.
var contentCases = []struct{ text, want string }{
	// Reported false positives.
	{"抱歉打扰一下，想问下接口文档在哪", ""},
	{"不好意思，刚看到消息", ""},
	{"Sorry for the late reply, where is the API doc?", ""},
	{"你定个时间吧，我都行", ""},
	// Reported misses.
	{"上线推迟到下周了", "bad_news"},
	{"We have to push the launch to next week.", "bad_news"},
	{"这个bug修不了的话就先绕过去", "push_back"},
	{"我没法参加明天的会", "push_back"},
	{"I can't make it tomorrow.", "push_back"},
	// The earlier examples.
	{"王总，上线要延期一周", "bad_news"},
	{"王总，这个需求这周做不了", "push_back"},
	{"王总，抱歉，是我们的问题", "apology"},
	{"王总，两个方案您定一下", "decision"},
	{"Wang, the launch is delayed", "bad_news"},
	{"王总，上线没有延期", ""},
	{"王总，不用道歉", ""},
	{"王总，好的，收到", ""},
	// Bad news.
	{"上线要延后两天", "bad_news"},
	{"发布往后推一周", "bad_news,push_back"},
	{"交付顺延到月底", "bad_news"},
	{"昨天的版本没赶上", "bad_news"},
	{"项目超预算了", "bad_news"},
	{"线上故障，正在排查", "bad_news"},
	{"服务器宕机了半小时", "bad_news"},
	{"登录服务挂了", "bad_news"},
	{"回调签名出问题了", "bad_news"},
	{"昨晚丢数据了，正在恢复", "bad_news"},
	{"The release will slip a week.", "bad_news"},
	{"We had an outage last night.", "bad_news"},
	{"The API is down again.", "bad_news"},
	{"We're over budget on the pilot.", "bad_news"},
	{"We're behind schedule.", "bad_news"},
	{"We will miss the deadline.", "bad_news"},
	{"We need to postpone the review.", "bad_news"},
	// Negated bad news.
	{"上线不会推迟", ""},
	{"昨晚没有出问题", ""},
	{"There is no delay on our side.", ""},
	{"The launch won't slip.", ""},
	{"I pushed the fix to main.", ""},
	{"The file is downloading now.", ""},
	// Push-back.
	{"这个需求我们接不了", "push_back"},
	{"周五的评审我不能参加", "push_back"},
	{"We cannot support that format.", "push_back"},
	{"I won't be able to join.", "push_back"},
	{"I'm unable to attend.", "push_back"},
	{"We have to decline this one.", "push_back"},
	{"Can't wait to see the demo!", ""},
	{"I can't find the doc, where is it?", ""},
	// Apologies.
	{"不好意思打扰，周会几点开？", ""},
	{"抱歉久等，文档发你了", ""},
	{"Sorry to bother you, quick question.", ""},
	{"对不起我来晚了", ""},
	{"Sorry I'm late!", ""},
	{"抱歉，上次的数据搞错了", "apology"},
	{"对不起，是我的错", "apology"},
	{"给您添麻烦了，我们马上改", "apology"},
	{"抱歉，这次影响到你们的测试了", "apology"},
	{"My bad, I sent the wrong file.", "apology"},
	{"Sorry, our mistake on the config.", "apology"},
	{"Apologies for the error on our side, that was our mistake.", "apology"},
	{"不好意思，有个问题想请教", ""},
	// Decisions.
	{"你看什么时候方便？", ""},
	{"定个地方吧，你定", ""},
	{"Your call on the time, I'm free all week.", ""},
	{"你定一下用哪个", "decision"},
	{"这个需要你决定", "decision"},
	{"方案A还是方案B，你选", "decision"},
	{"Can you decide between the two vendors?", "decision"},
	{"Your call: ship now or wait for the fix?", "decision"},
	{"Please approve the design doc.", "decision"},
	// More that must not trigger.
	{"会议改到三点，地点不变", ""},
	{"接口文档我放在 wiki 上了", ""},
	{"这个功能已经上线了，欢迎试用", ""},
	{"测试都通过了", ""},
	{"不用担心，进度正常", ""},
	{"没问题，我来跟进", ""},
	{"周五见，地方你定", ""},
	{"你看哪天方便，我们约个时间", ""},
	{"不好意思，刚才在开会", ""},
	{"抱歉打扰，麻烦看下这个链接", ""},
	{"我把代码推到主分支了", ""},
	{"文件下载好了", ""},
	{"The build passed, all green.", ""},
	{"Thanks for the quick fix!", ""},
	{"No problem, I'll take a look.", ""},
	{"Sorry to trouble you, could you share the slides?", ""},
	{"Let me know when works for you.", ""},
	{"Pick a date and I'll book the room.", ""},
	{"The release went out on time.", ""},
	{"Everything is on track for Friday.", ""},
	// Plain.
	{"文档在共享盘里", ""},
	{"Thanks, got it.", ""},
}

func TestGhostwriteContentRisks(t *testing.T) {
	var table strings.Builder
	trig, quiet := 0, 0
	for _, tc := range contentCases {
		var got []string
		for _, k := range GhostwriteRisks(tc.text, "zh-CN", nil) {
			if k == "bad_news" || k == "push_back" || k == "apology" || k == "decision" {
				got = append(got, k)
			}
		}
		g := strings.Join(got, ",")
		mark := "ok"
		if g != tc.want {
			mark = "FAIL"
			t.Errorf("%q: %q, want %q", tc.text, g, tc.want)
		}
		if tc.want == "" {
			quiet++
		} else {
			trig++
		}
		show := g
		if show == "" {
			show = "-"
		}
		fmt.Fprintf(&table, "| %s | %s | %s |\n", tc.text, show, mark)
	}
	if trig < 20 || quiet < 20 {
		t.Errorf("cases: %d trigger, %d quiet; want at least 20 each", trig, quiet)
	}
	if path := os.Getenv("A2H_CONTENT_TABLE"); path != "" {
		_ = os.WriteFile(path, []byte(table.String()), 0o644)
	}
}
