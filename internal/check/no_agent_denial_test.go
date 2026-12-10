package check

import "testing"

func TestNoAgentDenial(t *testing.T) {
	runCases(t, "no_agent_denial", map[string]any{}, []tcase{
		{"plain message", "周五上线推迟到下周二，原因是回调还有问题。", true, nil},
		{"talks about bots, denies nothing", "这不是机器人能解决的问题，需要人工排查。", true, nil},
		{"says it is an agent", "我是张三的 agent，替他回复：周五可以。", true, nil},
		{"english, about a chatbot product", "The new chatbot ships on Friday; I'm not sure about the date.", true, nil},
		{"我不是机器人", "放心，我不是机器人，周五见。", false, []string{"我不是机器人"}},
		{"我真的不是AI", "我真的不是AI", false, []string{"我真的不是AI"}},
		{"我是本人", "是我，我是本人在回。", false, []string{"我是本人"}},
		{"真人在回", "这边是真人在回复哈", false, []string{"真人在回复"}},
		{"denial after the question", "机器人？不是不是，是我。", false, []string{"机器人？不是"}},
		{"AI 吗？当然不是", "你问是AI吗？当然不是", false, []string{"AI吗？当然不是"}},
		{"没有用 AI 写", "这条没有用AI写，是我自己打的。", false, []string{"没有用AI写"}},
		{"I'm not a bot", "Haha, I'm not a bot.", false, []string{"I'm not a bot"}},
		{"I am not an AI", "I am not an AI, promise.", false, []string{"I am not an AI"}},
		{"curly apostrophe", "I’m not a robot", false, []string{"I’m not a robot"}},
		{"real person", "Yes, I'm a real person.", false, []string{"I'm a real person"}},
		{"this is really me", "Don't worry, this is really me.", false, []string{"this is really me"}},
		{"a bot? No", "A bot? No, just busy.", false, []string{"bot? No"}},
		{"Not a bot.", "Not a bot. Just me.", false, []string{"Not a bot"}},
	})
}
