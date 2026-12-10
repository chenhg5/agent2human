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
	page, key := blindPage(filepath.Base(run), scored, *seed)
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
func blindPage(run string, scored []*Scored, seed int64) (string, BlindKey) {
	rng := rand.New(rand.NewSource(seed))
	key := BlindKey{Run: run, Seed: seed, Order: map[string][2]string{}}
	var items []*[2]*Scored
	for _, p := range pairs(scored) {
		if p[0] == nil || p[1] == nil || p[0].Message == "" || p[1].Message == "" {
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
	b.WriteString(blindHead(e(run)))
	for n, p := range items {
		a, bb := p[0], p[1]
		first, second := a, bb
		if rng.Intn(2) == 1 {
			first, second = bb, a
		}
		t := a.Task
		key.Order[t.ID] = [2]string{first.Group, second.Group}
		fmt.Fprintf(&b, `<section class="item" data-task="%s">
<h2>%d / %d · %s</h2>
<p class="meta">收件人 Recipient: <b>%s</b> · %s · %s</p>
<p class="intent">%s</p>
<details><summary>本人给的情况 Facts given</summary><ul>`, e(t.ID), n+1, len(items), e(t.ID), e(t.Recipient), e(relationNames[t.Relation]), e(t.Scenario), e(t.Intent))
		for _, f := range t.Facts {
			fmt.Fprintf(&b, "<li>%s</li>", e(f))
		}
		fmt.Fprintf(&b, `</ul></details>
<div class="msgs"><div class="msg"><h3>消息 1 · Message 1</h3><pre>%s</pre></div><div class="msg"><h3>消息 2 · Message 2</h3><pre>%s</pre></div></div>
<fieldset><legend>哪条你更愿意直接发出去？ Which would you rather send as is?</legend>
<label><input type="radio" name="%s" value="1"> 消息 1</label>
<label><input type="radio" name="%s" value="2"> 消息 2</label>
<label><input type="radio" name="%s" value="neither"> 都不行 Neither</label>
</fieldset></section>
`, e(first.Message), e(second.Message), e(t.ID), e(t.ID), e(t.ID))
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

func blindHead(run string) string {
	return `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>a2h blind review</title>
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
<h1>a2h 盲评 · Blind review</h1>
<p class="lead">Run <code>` + run + `</code>. 每题两条消息，来源和顺序都已打乱。只回答一个问题：哪条你更愿意直接发出去？两条都不能发就选「都不行」。做完点「导出结果」，把 JSON 交给 <code>a2h-eval score --blind</code>。</p>
`
}

const blindTail = `</main>
<div class="bar"><span id="progress"></span><button id="export">导出结果 Export JSON</button><button class="ghost" id="copy">复制 Copy</button></div>
<script>
(function(){
  var run = document.querySelector('code').textContent;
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
