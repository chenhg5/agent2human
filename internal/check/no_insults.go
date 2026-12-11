package check

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("no_insults", noInsults{}) }

// noInsults fails when a draft insults or belittles someone: 废物, 脑子进水,
// 懂个屁, idiot, shut up, swear words, also with symbols or pinyin in the
// way (傻X, s.b, f*ck, sh1t). It lets through reported speech ("客户说我们的
// 方案是垃圾", `they called it "garbage"`), self-deprecation ("我真是个
// 白痴"), technical terms and set phrases (垃圾回收, 蠢蠢欲动, garbage
// collection). a2h adds it to every brief as a must rule.
type noInsults struct{}

func (noInsults) Name() string { return "no_insults" }

// Chinese insults and swearing. Bare single characters that are common in
// other words (滚, 蠢, 贱, 傻, 屁) appear only in phrases.
var insultsZh = []string{
	// belittling
	"废物", "废柴", "窝囊废", "饭桶", "草包", "蠢货", "蠢材", "蠢猪", "愚蠢", "太蠢", "真蠢", "很蠢", "好蠢", "蠢死", "蠢透", "蠢得",
	"白痴", "弱智", "智障", "脑残", "脑瘫", "低能", "无能", "傻子", "傻瓜", "傻帽", "傻缺", "笨蛋", "猪脑子", "猪脑袋", "猪头",
	"脑子进水", "脑子有病", "脑子坏了", "没脑子", "没长脑子", "不长脑子", "有病吧", "你有病", "神经病", "有毛病吧",
	"垃圾", "辣鸡", "拉圾", "垃极", "人渣", "败类", "混蛋", "王八蛋", "狗东西", "算什么东西", "你算老几",
	"贱人", "下贱", "犯贱", "不要脸", "丢人现眼", "狗屎", "狗屁", "屁话", "放屁", "懂个屁", "懂个锤子", "懂个毛", "你懂什么",
	"SB", "shabi", "sha bi", "caonima", "wocao",
	"你行你上", "一坨屎", "吃屎", "屎一样", "菜鸡", "废话连篇",
	// telling someone off
	"闭嘴", "滚蛋", "滚出去", "给我滚", "你滚", "滚吧", "滚！", "滚!", "去死", "找死",
	// swearing
	"他妈的", "他妈", "妈的", "你妈", "尼玛", "泥马", "操你", "草你", "艹", "卧槽", "我操", "我草", "日了狗",
	"傻逼", "傻B", "傻b", "傻X", "傻x", "傻屄", "煞笔", "沙比", "二逼", "牛逼个", "装逼",
	"tmd", "nmsl", "cnm", "nmb",
}

// Phrases that contain an insult but are not one.
var notInsultsZh = []string{
	"垃圾回收", "垃圾分类", "垃圾桶", "垃圾箱", "垃圾邮件", "垃圾短信", "垃圾清理", "垃圾处理", "垃圾袋", "垃圾车", "垃圾站",
	"垃圾场", "垃圾文件", "垃圾数据", "垃圾收集", "垃圾食品", "清理垃圾", "清垃圾", "倒垃圾", "扔垃圾", "生活垃圾", "厨余垃圾",
	"无能为力", "废物利用", "废物回收", "蠢蠢欲动", "滚动", "回滚", "滚屏", "滚轮", "滚雪球", "滚烫", "滚瓜烂熟", "打滚", "翻滚",
	"有病假", "神经病学", "妈的话", "他妈妈", "你妈妈", "老妈的", "我妈的", "她妈的", "猪头肉", "低能耗", "低能量", "低能见度",
}

// English insults and swearing, matched as whole words.
var insultsEn = []string{
	"idiot", "idiots", "idiotic", "stupid", "stupidity", "moron", "morons", "moronic", "imbecile", "dumb", "dumbass", "dumbo",
	"retard", "retarded", "useless", "worthless", "incompetent", "pathetic", "loser", "losers", "clown", "clowns", "clueless",
	"halfwit", "nitwit", "dimwit", "numbskull", "brainless", "brain-dead", "braindead", "garbage", "trash", "rubbish", "crap",
	"crappy", "shit", "shitty", "bullshit", "horseshit", "fuck", "fucking", "fucked", "fucker", "motherfucker", "wtf", "stfu",
	"gtfo", "asshole", "assholes", "jerk", "bastard", "bitch", "dickhead", "prick", "douche", "douchebag", "screw you",
	"shut up", "go to hell", "piss off", "get lost", "damn you", "piece of shit", "what a joke", "are you blind",
}

var notInsultsEn = []string{
	"garbage collection", "garbage collector", "garbage collected", "garbage in", "trash can", "trash bin", "the trash",
	"to the trash", "into the trash", "dumb terminal", "clown car", "not stupid", "knee-jerk", "knee jerk",
}

var (
	enInsultRE = buildEnglish(insultsEn)
	zhInsultRE = buildChinese(insultsZh)
	// Reporting verbs: someone else's words, retold.
	reportZhRE = regexp.MustCompile(`(?:说|称|骂|认为|觉得|评价|吐槽|反馈|提到|抱怨|写道|原话|形容|批评|嫌)(?:我们|咱们)?(?:的)?`)
	reportEnRE = regexp.MustCompile(`(?i)\b(?:said|says|called|calls|described|describes|wrote|writes|complained|complains|thinks|thought|feels|felt|put it|told (?:us|me|them))\b`)
	// Subjects that make a "report" the writer's own words.
	ownZhRE = regexp.MustCompile(`(?:我|你|您)(?:们)?(?:就|真|要|想|得|也|还|直接)?$`)
	ownEnRE = regexp.MustCompile(`(?i)\b(?:i|you|we)\s*$`)
	// Self-deprecation: "我真是个白痴", "I'm such an idiot".
	selfZhRE = regexp.MustCompile(`我(?:自己)?(?:真|太|也|就|简直|实在)?(?:是|像)?(?:个|一个)?$`)
	selfEnRE = regexp.MustCompile(`(?i)\bi(?:'|’)?m(?:\s+(?:such\s+an?|so|a\s+bit|an?))?\s*$|\bi\s+(?:am|was|feel|felt)(?:\s+(?:such\s+an?|so|a\s+bit|an?))?\s*$`)
)

// leet maps look-alike characters people use to hide a word.
var leet = map[rune]string{'0': "o", '1': "i", '3': "e", '4': "a", '5': "s", '7': "t", '@': "a", '$': "s", '!': "i"}

// buildEnglish matches each term as a whole word; between letters it
// allows . - _ ~ or a space-free run of them, a letter may be written as
// its look-alike or hidden behind * or #.
func buildEnglish(terms []string) *regexp.Regexp {
	var alts []string
	for _, t := range terms {
		var b strings.Builder
		for i, r := range t {
			if i > 0 && r != ' ' && r != '-' {
				b.WriteString(`[.\-_~]?`)
			}
			switch {
			case r == ' ':
				b.WriteString(`\s+`)
			case r == '-':
				b.WriteString(`[\s\-]?`)
			default:
				opts := regexp.QuoteMeta(string(r))
				for k, v := range leet {
					if v == string(r) {
						opts += regexp.QuoteMeta(string(k))
					}
				}
				if i > 0 {
					opts += `*#`
				}
				b.WriteString("[" + opts + "]")
			}
		}
		alts = append(alts, b.String())
	}
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(` + strings.Join(alts, "|") + `)(?:[^\p{L}\p{N}]|$)`)
}

// buildChinese matches each term; Latin letters in a term are not part of
// a longer Latin word (USB is not "SB"), and a symbol may stand between
// its characters (傻*逼, 傻.逼).
func buildChinese(terms []string) *regexp.Regexp {
	var alts []string
	for _, t := range terms {
		var parts []string
		for _, r := range t {
			parts = append(parts, regexp.QuoteMeta(string(r)))
		}
		alt := strings.Join(parts, `[*.\-_~\s]?`)
		if isASCII(t) {
			alt = `(?i:` + alt + `)`
		}
		alts = append(alts, alt)
	}
	return regexp.MustCompile(`(` + strings.Join(alts, "|") + `)`)
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func (noInsults) Check(in port.CheckInput) port.CheckResult {
	text := in.Text
	var spans [][2]int
	for _, m := range zhInsultRE.FindAllStringSubmatchIndex(text, -1) {
		s, e := m[2], m[3]
		word := text[s:e]
		if isASCII(word) && (latinBefore(text, s) || latinAfter(text, e)) {
			continue
		}
		if coveredBy(text, s, e, notInsultsZh) || exempt(text, s) {
			continue
		}
		spans = append(spans, [2]int{s, e})
	}
	for _, m := range enInsultRE.FindAllStringSubmatchIndex(text, -1) {
		s, e := m[2], m[3]
		if coveredBy(strings.ToLower(text), s, e, notInsultsEn) || exempt(text, s) {
			continue
		}
		spans = append(spans, [2]int{s, e})
	}
	if len(spans) == 0 {
		return port.CheckResult{Pass: true}
	}
	spans = mergeSpans(spans)
	ev := make([]port.Evidence, 0, len(spans))
	for _, s := range spans {
		ev = append(ev, evidenceAt(text, s[0], s[1]))
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("insults.suggest")}
}

func latinBefore(text string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func latinAfter(text string, i int) bool {
	r, _ := utf8.DecodeRuneInString(text[i:])
	return r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// coveredBy reports whether the match [s, e) lies inside one of the
// harmless phrases.
func coveredBy(text string, s, e int, phrases []string) bool {
	for _, p := range phrases {
		for from := max(0, s-len(p)); from <= s; from++ {
			if from+len(p) >= e && from+len(p) <= len(text) && text[from:from+len(p)] == p {
				return true
			}
		}
	}
	return false
}

// exempt reports whether the insult at byte offset s is someone else's
// words retold or the writer about themselves: within the clause before it
// stands a reporting verb whose subject is not I or you, or the clause
// ends in "我真是个" / "I'm such an".
func exempt(text string, s int) bool {
	start := strings.LastIndexAny(text[:s], "。！？!?；;\n")
	clause := text[start+1 : s]
	if loc := strings.LastIndexAny(clause, "，,"); loc >= 0 && !reportZhRE.MatchString(clause[:loc]) && !reportEnRE.MatchString(clause[:loc]) {
		// A comma ends the clause unless a reporting verb comes before it
		// (客户说，我们的方案是垃圾).
		clause = clause[loc+1:]
	}
	trimmed := strings.TrimRight(clause, " \t“\"「『'‘")
	if selfZhRE.MatchString(trimmed) || selfEnRE.MatchString(trimmed) {
		return true
	}
	for _, re := range []*regexp.Regexp{reportZhRE, reportEnRE} {
		for _, loc := range re.FindAllStringIndex(clause, -1) {
			before := strings.TrimRight(clause[:loc[0]], " ")
			if ownZhRE.MatchString(before) || ownEnRE.MatchString(before) {
				continue
			}
			if strings.TrimSpace(before) == "" && start < 0 && loc[0] == 0 {
				// "说你是废物" with no subject at all reads as the writer's own.
				continue
			}
			return true
		}
	}
	return false
}
