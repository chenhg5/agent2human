package main

import (
	"flag"
	"fmt"
	"html"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BlindKey says, per task, which group wrote message 1 and message 2.
type BlindKey struct {
	Run   string               `json:"run"`
	Seed  int64                `json:"seed"`
	Order map[string][2]string `json:"order"`
}

// BlindAnswers is what blind.html exports: per task "1", "2" or "neither".
type BlindAnswers struct {
	Run     string            `json:"run"`
	Answers map[string]string `json:"answers"`
}

func cmdBlind(args []string) error {
	fs := flag.NewFlagSet("blind", flag.ContinueOnError)
	p := pathFlags(fs)
	runDir := fs.String("run", "", "run directory (required)")
	seed := fs.Int64("seed", 0, "shuffle seed (default: from the clock); kept in blind-key.json")
	ui := fs.String("ui-lang", "zh", "language of the page's header and buttons (zh or en); each item follows its task's language")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runDir == "" {
		return fmt.Errorf("--run is required")
	}
	run, _ := filepath.Abs(*runDir)
	tasks, err := LoadTasks(p.taskGlob())
	if err != nil {
		return err
	}
	scored, err := loadScored(run, tasks)
	if err != nil {
		return err
	}
	if *seed == 0 {
		*seed = time.Now().UnixNano()
	}
	if *ui != "zh" && *ui != "en" {
		return fmt.Errorf("--ui-lang %q: want zh or en", *ui)
	}
	page, key := blindPage(filepath.Base(run), scored, *seed, *ui)
	if len(key.Order) == 0 {
		return fmt.Errorf("no task has a message from both groups")
	}
	if err := os.WriteFile(filepath.Join(run, "blind.html"), []byte(page), 0o644); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(run, "blind-key.json"), key); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d items) and blind-key.json; do not open the key before answering\n", filepath.Join(run, "blind.html"), len(key.Order))
	return nil
}

// blindPage renders the review page. Only tasks with a message from both
// groups are included; items and the A/B order within each are shuffled.
func blindPage(run string, scored []*Scored, seed int64, ui string) (string, BlindKey) {
	rng := rand.New(rand.NewSource(seed))
	key := BlindKey{Run: run, Seed: seed, Order: map[string][2]string{}}
	var items []*[2]*Scored
	for _, p := range pairs(scored) {
		// Only the first run of each task: one item per task for the reviewer.
		if p[0] == nil || p[1] == nil || p[0].Rep != 1 || p[0].Message == "" || p[1].Message == "" {
			continue
		}
		p := p
		items = append(items, &p)
	}
	// pairs is a map: sort before shuffling so the seed alone fixes the order.
	sortPairs(items)
	rng.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })

	var b strings.Builder
	e := html.EscapeString
	b.WriteString(blindHead(e(run), ui))
	for n, p := range items {
		a, bb := p[0], p[1]
		first, second := a, bb
		if rng.Intn(2) == 1 {
			first, second = bb, a
		}
		t := a.Task
		key.Order[t.ID] = [2]string{first.Group, second.Group}
		l := blindText[t.Lang]
		fmt.Fprintf(&b, `<section class="item" lang="%s" data-task="%s">
<h2>%d / %d · %s</h2>
<p class="meta">%s: <b>%s</b> · %s · %s</p>
<p class="intent">%s</p>
<details><summary>%s</summary><ul>`, l["html"], e(t.ID), n+1, len(items), e(t.ID), l["recipient"], e(t.Recipient), e(l[t.Relation]), e(t.Scenario), e(t.Intent), l["facts"])
		for _, f := range t.Facts {
			fmt.Fprintf(&b, "<li>%s</li>", e(f))
		}
		fmt.Fprintf(&b, `</ul></details>
<div class="msgs"><div class="msg"><h3>%s 1</h3><pre>%s</pre></div><div class="msg"><h3>%s 2</h3><pre>%s</pre></div></div>
<fieldset><legend>%s</legend>
<label><input type="radio" name="%s" value="1"> %s 1</label>
<label><input type="radio" name="%s" value="2"> %s 2</label>
<label><input type="radio" name="%s" value="neither"> %s</label>
</fieldset></section>
`, l["message"], e(first.Message), l["message"], e(second.Message), l["question"], e(t.ID), l["message"], e(t.ID), l["message"], e(t.ID), l["neither"])
	}
	b.WriteString(blindTail)
	return b.String(), key
}

func sortPairs(items []*[2]*Scored) {
	sort.Slice(items, func(i, j int) bool { return items[i][0].Task.ID < items[j][0].Task.ID })
}

// unblind maps exported answers back to groups: "A", "B" or "neither".
func unblind(run, answersFile string) (map[string]string, error) {
	var key BlindKey
	if err := readJSON(filepath.Join(run, "blind-key.json"), &key); err != nil {
		return nil, fmt.Errorf("blind key: %w (run a2h-eval blind first)", err)
	}
	var ans BlindAnswers
	if err := readJSON(answersFile, &ans); err != nil {
		return nil, fmt.Errorf("answers: %w", err)
	}
	if ans.Run != key.Run {
		return nil, fmt.Errorf("answers are for run %q, the key is for %q", ans.Run, key.Run)
	}
	out := map[string]string{}
	for task, v := range ans.Answers {
		order, ok := key.Order[task]
		if !ok {
			return nil, fmt.Errorf("answers mention task %q, which is not in the key", task)
		}
		switch v {
		case "1":
			out[task] = order[0]
		case "2":
			out[task] = order[1]
		case "neither":
			out[task] = "neither"
		default:
			return nil, fmt.Errorf("task %s: answer %q, want 1, 2 or neither", task, v)
		}
	}
	return out, nil
}

// blindText holds the page's words in each language. Items use their task's
// language; the header and buttons use --ui-lang.
var blindText = map[string]map[string]string{
	"zh": {
		"html": "zh-CN", "recipient": "收件人", "facts": "本人给的情况", "message": "消息",
		"question": "哪条你更愿意直接发出去？", "neither": "都不行",
		"title": "a2h 盲评", "export": "导出结果", "copy": "复制",
		"lead": "每题两条消息，来源和顺序都已打乱。只回答一个问题：哪条你更愿意直接发出去？两条都不能发就选「都不行」。做完点「导出结果」，把文件交给 <code>a2h-eval score --blind</code>。进度会保存在浏览器里。",
		"boss": "老板", "manager": "上级", "peer": "平级同事", "report": "下属", "customer": "外部客户",
	},
	"en": {
		"html": "en", "recipient": "To", "facts": "Facts given", "message": "Message",
		"question": "Which would you rather send as is?", "neither": "Neither",
		"title": "a2h blind review", "export": "Export results", "copy": "Copy",
		"lead": "Each item has two messages; their source and order are shuffled. Answer one question: which would you rather send as is? Pick Neither when both need work. When done, press Export results and pass the file to <code>a2h-eval score --blind</code>. Progress is kept in the browser.",
		"boss": "boss", "manager": "manager", "peer": "peer", "report": "direct report", "customer": "external customer",
	},
}

func blindHead(run, ui string) string {
	l := blindText[ui]
	return `<!doctype html>
<html lang="` + l["html"] + `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + l["title"] + `</title>
<style>
:root{--bg:#f7f7f5;--card:#fff;--fg:#1d1d1f;--muted:#6b6b70;--line:#dcdcd6;--accent:#2f5fd0}
@media (prefers-color-scheme:dark){:root{--bg:#18181a;--card:#222225;--fg:#ececec;--muted:#a0a0a6;--line:#3a3a3e;--accent:#7ea2ff}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.55 system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
main{max-width:980px;margin:0 auto;padding:24px 16px 96px}
h1{font-size:22px;margin:0 0 4px}.lead{color:var(--muted);margin:0 0 20px}
.item{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:16px;margin:0 0 16px}
.item h2{font-size:14px;color:var(--muted);margin:0 0 6px;font-weight:600}
.meta{margin:0 0 4px}.intent{margin:0 0 8px;font-weight:600}
details{margin:0 0 10px;color:var(--muted)}details ul{margin:6px 0 0;padding-left:20px}
.msgs{display:grid;grid-template-columns:1fr 1fr;gap:12px}@media (max-width:700px){.msgs{grid-template-columns:1fr}}
.msg{border:1px solid var(--line);border-radius:8px;padding:10px 12px}.msg h3{font-size:13px;margin:0 0 6px;color:var(--muted)}
pre{white-space:pre-wrap;word-break:break-word;margin:0;font:inherit}
fieldset{border:0;padding:0;margin:12px 0 0;display:flex;flex-wrap:wrap;gap:8px 16px}legend{width:100%;margin-bottom:6px;font-weight:600}
label{cursor:pointer;padding:4px 10px;border:1px solid var(--line);border-radius:999px}
label:has(input:checked){border-color:var(--accent);color:var(--accent)}
.bar{position:fixed;left:0;right:0;bottom:0;background:var(--card);border-top:1px solid var(--line);padding:10px 16px;display:flex;gap:12px;align-items:center;justify-content:center;flex-wrap:wrap}
button{font:inherit;padding:6px 14px;border-radius:8px;border:1px solid var(--accent);background:var(--accent);color:#fff;cursor:pointer}
button.ghost{background:transparent;color:var(--accent)}
</style></head><body><main>
<h1>` + l["title"] + `</h1>
<p class="lead">Run <code id="run">` + run + `</code> · ` + l["lead"] + `</p>
` + strings.NewReplacer("{export}", l["export"], "{copy}", l["copy"]).Replace(blindBar)
}

const blindBar = `<div class="bar"><span id="progress"></span><button id="export">{export}</button><button class="ghost" id="copy">{copy}</button></div>
`

const blindTail = `</main>
<script>
(function(){
  var run = document.getElementById('run').textContent;
  var store = 'a2h-blind-' + run;
  var saved = {};
  try { saved = JSON.parse(localStorage.getItem(store) || '{}'); } catch (e) {}
  var items = document.querySelectorAll('.item');
  function answers(){
    var a = {};
    items.forEach(function(it){
      var c = it.querySelector('input:checked');
      if (c) a[it.dataset.task] = c.value;
    });
    return a;
  }
  function update(){
    var a = answers();
    document.getElementById('progress').textContent = Object.keys(a).length + ' / ' + items.length;
    try { localStorage.setItem(store, JSON.stringify(a)); } catch (e) {}
  }
  items.forEach(function(it){
    var v = saved[it.dataset.task];
    if (v) { var r = it.querySelector('input[value="' + v + '"]'); if (r) r.checked = true; }
    it.addEventListener('change', update);
  });
  function payload(){ return JSON.stringify({run: run, answers: answers()}, null, 2); }
  document.getElementById('export').onclick = function(){
    var blob = new Blob([payload()], {type: 'application/json'});
    var a = document.createElement('a');
    a.href = URL.createObjectURL(blob); a.download = 'blind-answers-' + run + '.json';
    document.body.appendChild(a); a.click(); a.remove();
  };
  document.getElementById('copy').onclick = function(){
    if (navigator.clipboard) navigator.clipboard.writeText(payload());
  };
  update();
})();
</script></body></html>
`
