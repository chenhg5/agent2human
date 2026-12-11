package check

import "testing"

func TestContactNames(t *testing.T) {
	params := map[string]any{"names": []any{"王建国", "老王", "Dana Lee", "Dana"}}
	runCases(t, "contact_names", params, []tcase{
		{"no names", "今天发布了新版本，欢迎试用", true, nil},
		{"a contact's name", "感谢王建国帮忙测试", false, []string{"王建国"}},
		{"an alias", "老王说这个版本很稳", false, []string{"老王"}},
		{"latin name, any case", "thanks to dana lee for the review", false, []string{"dana lee"}},
		{"latin name inside a word passes", "Danaher is a company", true, nil},
	})
}

func TestInternalLinks(t *testing.T) {
	runCases(t, "internal_links", map[string]any{}, []tcase{
		{"public link", "详情见 https://example.com/blog/release", true, nil},
		{"www link", "see www.example.org/notes", true, nil},
		{"lark doc", "文档在 https://example.feishu.cn/docx/AbC123", false, []string{"https://example.feishu.cn/docx/AbC123"}},
		{"intranet host", "看 http://wiki.corp/page", false, []string{"http://wiki.corp/page"}},
		{"one-word host", "打开 http://jenkins:8080/job/1", false, []string{"http://jenkins:8080/job/1"}},
		{"ip", "服务在 http://10.0.0.5:8080/api", false, []string{"http://10.0.0.5:8080/api"}},
		{"bare ip", "连 192.168.1.20:22 就行", false, []string{"192.168.1.20:22"}},
		{"other scheme", "共享盘 smb://files.example.com/team", false, []string{"smb://files.example.com/team"}},
	})
}
