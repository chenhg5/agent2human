import { useEffect, useMemo, useState, type ReactNode } from "react"
import { ArrowRight, BookText, ChevronDown, CircleAlert, CircleCheck, CircleX, Eye, Inbox, MessageSquare, Monitor, Moon, Search, Settings, ShieldAlert, Sun, Tag as TagIcon, Trash2, UserPlus, Users } from "lucide-react"
import { useStrings } from "../strings"
import { kindNames } from "./manage"
import { LanguageMenu, type Language } from "../components/language"
import { Avatar, Button, Panel, SearchField } from "../components/ui"
import * as mock from "./data"
import { Logo } from "../brand/logo"
import { useQuery } from "@tanstack/react-query"
import { api, type Platform } from "../api"
import { PeopleLive } from "./people-live"
import { RulesLive } from "./rules-live"
import { SearchDialog } from "./search"

type Page = "inbox" | "people" | "rules" | "messages" | "settings"
type Theme = "system" | "light" | "dark"
const nav: { id: Page; icon: typeof Inbox; label: [string, string] }[] = [
  { id: "inbox", icon: Inbox, label: ["To do", "待处理"] },
  { id: "people", icon: Users, label: ["People", "人"] },
  { id: "rules", icon: BookText, label: ["Rules", "规矩"] },
  { id: "messages", icon: MessageSquare, label: ["Messages", "消息"] },
]
const subtitles: Record<Page, [string, string]> = {
  inbox: ["What needs you now", "现在要你处理的事"],
  people: ["Who you talk to, and what to keep in mind with each", "你跟谁打交道，跟每个人说话要注意什么"],
  rules: ["What the agent always follows", "agent 一直遵守的规矩"],
  messages: ["What the agent sent for you, and what it held back", "agent 替你发了什么，拦下了什么"],
  settings: ["Checking model, language and appearance", "检查模型、语言和外观"],
}
function readPage(): Page {
  // `a2h setup review` (ui --page setup) lands on /?page=setup: people, showing who setup left unconfirmed.
  if (new URLSearchParams(location.search).get("page") === "setup") {
    sessionStorage.setItem("people-unconfirmed", "1")
    history.replaceState(null, "", `${location.pathname}#people`)
    return "people"
  }
  return (["inbox", "people", "rules", "messages", "settings"] as const).find((p) => location.hash.slice(1).split("/")[0] === p) ?? "inbox"
}

export function ProtoApp({ language, changeLanguage, theme, setTheme }: {
  language: Language; changeLanguage: (l: Language) => void; theme: Theme; setTheme: (t: Theme) => void
}) {
  const { chinese, phrasing, t } = useStrings()
  const lang: mock.Lang = chinese ? "zh" : "en"
  const [page, setPage] = useState(readPage)
  const [person, setPerson] = useState(() => decodeURIComponent(location.hash.split("/").slice(1).join("/")))
  const [searching, setSearching] = useState(false)
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") { event.preventDefault(); setSearching((open) => !open) }
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [])
  const [judge, setJudgeState] = useState<mock.JudgeConfig | undefined>(() => {
    const saved = sessionStorage.getItem("proto-judge")
    return saved ? JSON.parse(saved) : undefined
  })
  const setJudge = (next?: mock.JudgeConfig) => { if (next) sessionStorage.setItem("proto-judge", JSON.stringify(next)); else sessionStorage.removeItem("proto-judge"); setJudgeState(next) }
  const [languageOpen, setLanguageOpen] = useState(false)
  useEffect(() => {
    const onHash = () => { setPage(readPage()); const id = decodeURIComponent(location.hash.split("/").slice(1).join("/")); if (id) setPerson(id) }
    addEventListener("hashchange", onHash)
    return () => removeEventListener("hashchange", onHash)
  }, [])
  const go = (next: Page, id?: string) => { location.hash = id ? `${next}/${id}` : next; setPage(next); if (id) setPerson(id) }
  const title = page === "settings" ? phrasing("Settings", "设置") : phrasing(...nav.find((n) => n.id === page)!.label)
  useEffect(() => { document.title = `${title} · agent2human` }, [title])
  const waiting = mock.inbox(lang).length
  const platforms = useQuery({ queryKey: [`platforms?lang=${lang}`], queryFn: ({ signal }) => api<Platform[]>(`platforms?lang=${lang}`, signal) })
  return <div className="app-shell">
    <aside className="sidebar">
      <div className="brand"><Logo className="brand-logo" /><b>agent2human</b></div>
      <nav aria-label={t("actions")}>
        {nav.map(({ id, icon: Icon, label }) => <a key={id} className="navigation" href={`#${id}`} aria-current={page === id ? "page" : undefined}>
          <Icon size={16} />{phrasing(...label)}{id === "inbox" && <span className="nav-count">{waiting}</span>}
        </a>)}
      </nav>
      <div className="sidebar-bottom proto-bottom">
        <a className="navigation" href="#settings" aria-current={page === "settings" ? "page" : undefined}><Settings size={16} />{phrasing("Settings", "设置")}</a>
        <span className="app-version">a2h <code>v0.5.0-dev</code></span>
      </div>
    </aside>
    <main id="main-content" tabIndex={-1}>
      <header className="toolbar">
        <h1>{title}</h1><span className="toolbar-description">{phrasing(...subtitles[page])}</span>
        <Button className="quick-search" onClick={() => setSearching(true)} aria-keyshortcuts="Meta+K Control+K"><Search size={15} /><span>{phrasing("Search people and rules", "搜索人和规矩")}</span><kbd>⌘K</kbd></Button>
        <ThemeSwitch theme={theme} setTheme={setTheme} />
      </header>
      <div className="page-content">
        {page === "inbox" && <InboxPage lang={lang} go={go} />}
        {page === "people" && <PeopleLive lang={lang} current={person} onSelect={(id) => go("people", id)} platforms={platforms.data ?? []}
          keepInMind={(id, name) => <KeepInMind lang={lang} id={id} name={name} />}
          tryMessage={(name) => <TryMessage lang={lang} judge={judge} go={go} name={name} />} />}
        {page === "rules" && <RulesPage key={person} lang={lang} initial={person.includes(":") || person === "global" ? person : undefined} />}
        {page === "messages" && <MessagesPage lang={lang} />}
        {page === "settings" && <SettingsPage judge={judge} setJudge={setJudge}
          language={language} changeLanguage={changeLanguage} languageOpen={languageOpen} setLanguageOpen={setLanguageOpen} theme={theme} setTheme={setTheme} />}
      </div>
    </main>
    <SearchDialog open={searching} onOpenChange={setSearching} go={(hash) => { location.hash = hash }} />
  </div>
}

function ThemeSwitch({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const { t } = useStrings()
  return <div className="theme-switch" role="group" aria-label={t("theme")}>
    {([["system", Monitor], ["light", Sun], ["dark", Moon]] as const).map(([id, Icon]) =>
      <button type="button" key={id} aria-pressed={theme === id} aria-label={t(id)} title={t(id)} onClick={() => setTheme(id)}><Icon size={15} aria-hidden="true" /></button>)}
  </div>
}

/* 待处理 */
function InboxPage({ lang, go }: { lang: mock.Lang; go: (p: Page, id?: string) => void }) {
  const { phrasing } = useStrings()
  const items = mock.inbox(lang)
  const groups: { kind: mock.Waiting["kind"]; title: [string, string]; icon: ReactNode; action: [string, string]; to: Page }[] = [
    { kind: "approve", title: ["You check these first", "要你先过目"], icon: <Eye size={16} />, action: ["Review", "去看看"], to: "messages" },
    { kind: "setup", title: ["People to confirm", "待确认的人"], icon: <Users size={16} />, action: ["Confirm", "去确认"], to: "people" },
    { kind: "blocked", title: ["Held back", "被拦下的"], icon: <ShieldAlert size={16} />, action: ["See why", "看原因"], to: "messages" },
    { kind: "unchecked", title: ["Sent without a full check", "没检查完就发了的"], icon: <CircleAlert size={16} />, action: ["Set up checking", "去配检查模型"], to: "settings" },
  ]
  return <div className="proto-page inbox-grid">
    {groups.map((g) => {
      const list = items.filter((item) => item.kind === g.kind)
      return <section className={`panel inbox-card ${g.kind}`} key={g.kind} aria-labelledby={`inbox-${g.kind}`}>
        <h3 id={`inbox-${g.kind}`}>{g.icon}{phrasing(...g.title)}<span className="nav-count">{list.length}</span></h3>
        <ul>{list.map((item) => <li key={item.id} className="inbox-row">
          <div><b>{item.title}</b><small>{item.detail} · {item.when}</small></div>
          <Button className="subtle" onClick={() => go(g.to, g.kind === "setup" ? "c_chen" : undefined)}>{phrasing(...g.action)}<ArrowRight size={13} /></Button>
        </li>)}</ul>
      </section>
    })}
  </div>
}

/* 人 */
const levelNames: Record<mock.Person["mayKnow"], [string, string]> = {
  public: ["Public only", "只能知道公开的"], internal: ["Internal", "内部"], confidential: ["Confidential", "机密"], restricted: ["Everything", "全部"],
}

export function Tag({ tag }: { tag: NonNullable<mock.GuideLine["tag"]> | mock.RuleLine["tag"] | mock.Kind }) {
  const { phrasing } = useStrings()
  const kind = tag === "approval" ? "approve" : tag
  const [en, zh] = kindNames[kind]
  return <span className={`rule-tag ${kind}`}>{phrasing(en, zh)}</span>
}

function TryMessage({ lang, judge, go, name }: { lang: mock.Lang; judge?: mock.JudgeConfig; go: (p: Page) => void; name: string }) {
  const { phrasing } = useStrings()
  const [text, setText] = useState(() => sessionStorage.getItem("proto-draft") ?? (lang === "zh" ? mock.sampleDrafts.insult[1] : mock.sampleDrafts.insult[0]))
  // Hard rules answer at once; the judge's answer replaces it when it comes back (never a spinner).
  const hardOnly = useMemo(() => text.trim() ? mock.check(lang, text) : undefined, [lang, text])
  const [judged, setJudged] = useState<mock.CheckResult>()
  useEffect(() => {
    setJudged(undefined)
    if (!judge || !text.trim() || hardOnly?.verdict === "blocked" || judge.name.includes("timeout")) return
    const timer = setTimeout(() => setJudged(mock.check(lang, text, judge)), Number(sessionStorage.getItem("proto-judge-delay") ?? 1200))
    return () => clearTimeout(timer)
  }, [lang, text, judge, hardOnly?.verdict])
  const result = judged ?? hardOnly
  const waiting = !!judge && !judged && result?.verdict === "unjudged"
  const verdicts: Record<mock.Verdict, { title: [string, string]; icon: ReactNode }> = {
    ok: { title: ["Good to send", "能发"], icon: <CircleCheck /> },
    revise: { title: ["Revise first", "改一下再发"], icon: <CircleAlert /> },
    blocked: { title: ["Don't send", "不能发"], icon: <CircleX /> },
    unjudged: { title: waiting ? ["Hard rules are fine; tone not judged yet", "硬规则没问题，语气还没判断"] : ["Hard rules are fine; tone not checked", "硬规则没问题，语气没检查"], icon: <CircleAlert /> },
  }
  const marked = result?.issues.reduce<ReactNode[]>((parts, issue) => parts.flatMap((part): ReactNode[] => typeof part !== "string" ? [part]
    : part.split(issue.snippet).flatMap((piece, i, all): ReactNode[] => i < all.length - 1 ? [piece, <mark className="must" key={issue.snippet + i}>{issue.snippet}</mark>] : [piece])), [text])
  return <section className="panel try-message" aria-labelledby="try-message">
    <h3 id="try-message">{phrasing("Try a message", "试写一条")}<span className="muted">{phrasing(`to ${name}`, `给${name}`)}</span><span className="mock-note">{phrasing("sample check", "示例检查")}</span></h3>
    <div className="plain-row"><textarea aria-label={phrasing("Your message", "要发的话")} rows={3} value={text} onChange={(e) => { setText(e.target.value); sessionStorage.setItem("proto-draft", e.target.value) }} /></div>
    {result && <div className="plain-row try-result">
      <div className={`try-verdict ${result.verdict}`} role="status"><span className="verdict-icon">{verdicts[result.verdict].icon}</span><b>{phrasing(...verdicts[result.verdict].title)}</b></div>
      {result.issues.length > 0 && <>
        <p className="try-text">{marked}</p>
        <ul className="try-issues">{result.issues.map((issue) => <li key={issue.snippet}><b>{issue.what}</b> · <q>{issue.snippet}</q><div className="suggestion"><ArrowRight size={14} /><span>{issue.fix}</span></div></li>)}</ul>
      </>}
      <dl className="checked-what">
        <div><dt>{phrasing("Hard rules", "硬规则")}</dt><dd>{result.hard.failed
          ? phrasing(`${result.hard.total} checked automatically · ${result.hard.failed} failed`, `自动检查了 ${result.hard.total} 条 · ${result.hard.failed} 条没过`)
          : phrasing(`${result.hard.total} checked automatically · all fine`, `自动检查了 ${result.hard.total} 条 · 都没问题`)}</dd></div>
        <div><dt>{phrasing("Tone and judgment", "语气和分寸")}</dt><dd>{result.tone.by !== "none"
          ? <>{phrasing(`${result.tone.total} checked · all fine · `, `检查了 ${result.tone.total} 条 · 都没问题 · `)}<JudgedBy by={result.tone.by} name={result.tone.name} /></>
          : result.verdict === "blocked"
            ? phrasing(`${result.tone.total} not checked: the message already can't go out`, `${result.tone.total} 条没检查：已经不能发了`)
            : waiting
              ? judge?.name.includes("timeout")
                ? phrasing(`${result.tone.total} not judged: ${judge.name} did not answer in time. The agent will have a subagent judge them.`, `${result.tone.total} 条没判断：${judge.name} 没有按时回来。agent 会起一个 subagent 来判断。`)
                : phrasing(`${result.tone.total} being judged by ${judge?.name}; this updates when it answers.`, `${result.tone.total} 条正在交给 ${judge?.name} 判断，回来后这里会更新。`)
              : <>{phrasing(`${result.tone.total} not checked: no checking model yet. `, `${result.tone.total} 条没检查：还没配检查模型。`)}<a href="#settings" className="directory-link" onClick={(e) => { e.preventDefault(); go("settings") }}>{phrasing("Set one up", "去设置")}</a></>}</dd></div>
      </dl>
    </div>}
  </section>
}

/** Who judged tone: a named model, a decision model, a command, a subagent, the agent itself (weaker) or nobody. */
export function JudgedBy({ by, name }: { by: mock.JudgedBy; name?: string }) {
  const { phrasing } = useStrings()
  const labels: Record<mock.JudgedBy, [string, string]> = {
    model: [`Model · ${name}`, `模型 · ${name}`], decision: [`Decision model · ${name}`, `decision 模型 · ${name}`], command: [`Command · ${name}`, `外部命令 · ${name}`],
    subagent: ["A subagent", "subagent"], agent_self: ["The agent itself", "agent 自己"], none: ["Not checked", "没检查"],
  }
  const notes: Partial<Record<mock.JudgedBy, [string, string]>> = {
    agent_self: ["Judged in the same context that wrote the message: weaker than a separate judge", "在写这条消息的同一个上下文里判断的，可信度比独立判断弱"],
    subagent: ["A separate agent judged it, not the one that wrote it", "由另起的 agent 判断，不是写消息的那个"],
  }
  return <span className={`judged-by ${by}`} title={notes[by] ? phrasing(...notes[by]!) : undefined}>{phrasing(...labels[by])}</span>
}

/* 规矩 */
function RulesPage({ lang, initial }: { lang: mock.Lang; initial?: string }) {
  const { phrasing } = useStrings()
  return <RulesLive initial={initial} extra={<div className="rules-page">
    <section className="panel" aria-labelledby="rules-topics"><h3 id="rules-topics">{phrasing("Things not to share", "不能随便说的事")}</h3>
      <p className="plain-row muted">{phrasing("Each person may know up to a level. The agent leaves out anything above it.", "每个人能知道到某一级，超过的话题 agent 一律不提。")}</p>
      {mock.topics(lang).map((topic) => <div className="kv" key={topic.name}><b>{topic.name}</b>
        <span className="directory-tags">{topic.examples.map((e) => <span className="chip" key={e}>{e}</span>)}</span>
        <small className="muted">{phrasing(`Only people who may know “${phrasing(...levelNames[topic.level])}”`, `只对能知道到「${phrasing(...levelNames[topic.level])}」的人说`)}</small></div>)}
    </section>
    <section className="panel" aria-labelledby="rules-sign"><h3 id="rules-sign">{phrasing("Signing and writing in your name", "署名和代笔")}</h3>
      <div className="kv"><span>{phrasing("Usually", "平时")}</span><span>{phrasing("Signed as the agent: messages end with “Sent by an agent”.", "署名 agent：消息末尾写「由 agent 代发」。")}</span></div>
      <div className="kv"><span>{phrasing("In your name", "以你的名义")}</span><span>{phrasing("For Dana Chen only. Written like you, no footer; bad news, promises, money and people topics wait for you.", "只对张总。像你平时那样写，不带署名；坏消息、承诺、钱和人事的内容要你先过目。")}</span></div>
      <div className="kv"><span>{phrasing("Always", "任何时候")}</span><span>{phrasing("If asked, the agent never denies being an agent.", "被问到时，agent 不否认自己是 agent。")}</span></div>
    </section>
    <section className="panel" aria-labelledby="rules-format"><h3 id="rules-format">{phrasing("Message format", "消息格式")}</h3>
      <div className="kv"><span>{phrasing("Lark", "飞书")}</span><span>{phrasing("A card: conclusion on top, details under “Details”.", "卡片：结论在上面，细节收进「展开详情」。")}</span></div>
      <div className="kv"><span>Slack</span><span>{phrasing("Conclusion first; details as a reply in the thread.", "先发结论，细节作为同一话题的回复。")}</span></div>
      <div className="kv"><span>{phrasing("Others", "其他")}</span><span>{phrasing("Plain text, details after a blank line.", "纯文本，细节空一行写在后面。")}</span></div>
    </section>
  </div>} />
}

/* 消息 */
function MessagesPage({ lang }: { lang: mock.Lang }) {
  const { phrasing } = useStrings()
  const list = mock.messages(lang)
  const [current, setCurrent] = useState(list[0].id)
  const active = list.find((m) => m.id === current)!
  const status: Record<mock.Message["status"], [string, string]> = { sent: ["Sent", "已发"], waiting: ["Waiting for you", "等你过目"], blocked: ["Held back", "被拦下"] }
  return <div className="proto-page records-layout">
    <ol className="message-list">{list.map((m) => <li key={m.id}><button type="button" className="record-row" aria-current={m.id === current} onClick={() => setCurrent(m.id)}>
      <time>{m.when}</time><span className="record-summary"><b>{m.to}</b><span className="record-meta">{m.about} · <JudgedBy by={m.judgedBy} name={m.judgeName} /></span></span>
      <span className={`status-chip ${m.status}`}>{phrasing(...status[m.status])}</span>
    </button></li>)}</ol>
    <section className="record-details">
      <div className="record-detail-heading"><h2>{active.to}</h2><span className={`status-chip ${active.status}`}>{phrasing(...status[active.status])}</span></div>
      <pre className="panel record-text">{active.text}</pre>
      <dl className="panel record-check">
        <div><dt>{phrasing("What it's about", "要说的事")}</dt><dd>{active.about}</dd></div>
        <div><dt>{phrasing("Signed", "署名")}</dt><dd>{active.signed === "you" ? phrasing("In your name", "以你的名义") : phrasing("As the agent", "agent")}</dd></div>
        <div><dt>{phrasing("Tone checked by", "语气由谁检查")}</dt><dd><JudgedBy by={active.judgedBy} name={active.judgeName} /></dd></div>
      </dl>
      {active.status === "waiting" && <div className="flex gap-2"><Button className="primary">{phrasing("Send it", "可以发")}</Button><Button>{phrasing("Don't send", "不发了")}</Button></div>}
    </section>
  </div>
}

/* 设置 */
function SettingsPage({ judge, setJudge, language, changeLanguage, languageOpen, setLanguageOpen, theme, setTheme }: {
  judge?: mock.JudgeConfig; setJudge: (j?: mock.JudgeConfig) => void; language: Language; changeLanguage: (l: Language) => void
  languageOpen: boolean; setLanguageOpen: (o: boolean) => void; theme: Theme; setTheme: (t: Theme) => void
}) {
  const { phrasing } = useStrings()
  const [kind, setKind] = useState<mock.JudgeKind>(judge?.kind ?? "llm")
  const [provider, setProvider] = useState("anthropic")
  const [name, setName] = useState(judge?.name ?? "claude-haiku-4-5")
  const kinds: [mock.JudgeKind, [string, string], [string, string]][] = [
    ["llm", ["Language model", "普通大模型"], ["Anthropic or any OpenAI-compatible API. a2h writes the prompt and asks for JSON.", "Anthropic，或任何 OpenAI 兼容的接口。a2h 自己组织提示词，要求返回 JSON。"]],
    ["decision", ["Decision model", "decision 模型"], ["A decision model such as Jev gets each question with the possible answers and picks one, with a reason.", "像 Jev 这样的决策模型：把每个问题和候选答案交给它，它选一个并给出理由。"]],
    ["command", ["Your own command", "外部命令"], ["Any program: it reads the questions as JSON on stdin and writes the answers as JSON on stdout. Use it for a private model or gateway.", "任何程序：从标准输入读 JSON 格式的问题，把答案以 JSON 写到标准输出。适合接私有模型或网关。"]],
  ]
  const field = (label: string, input: ReactNode) => <label className="edit-field"><span>{label}</span>{input}</label>
  return <div className="proto-page settings-page">
    <section className="panel" aria-labelledby="judge"><h3 id="judge">{phrasing("Checking model", "检查模型")}
      <span className={`status-chip ${judge ? "sent" : "waiting"} ml-auto`}>{judge ? <JudgedBy by={judge.kind === "llm" ? "model" : judge.kind} name={judge.name} /> : phrasing("Not set up", "还没配")}</span></h3>
      <p className="plain-row muted">{phrasing("Something other than the writer reads each message for tone and judgment: insults, blame, hidden bad news, hinting at things not to share. Without one, the agent has a subagent judge; a2h never waits for it and never says “Good to send” before it has.",
        "让写消息之外的另一方，来检查每条消息的语气和分寸：有没有骂人、甩锅、把坏消息藏起来、暗示不能说的事。不配的话，由 agent 另起一个 subagent 来判断；a2h 不会等它，判断回来之前也不会说「能发」。")}</p>
      <div className="segments judge-kinds plain-row" role="group" aria-label={phrasing("Kind of judge", "判断器类型")}>
        {kinds.map(([id, label]) => <Button key={id} aria-pressed={kind === id} onClick={() => setKind(id)}>{phrasing(...label)}</Button>)}</div>
      <div className="plain-row settings-form">
        <p className="field-hint muted">{phrasing(...kinds.find(([id]) => id === kind)![2])}</p>
        {kind === "llm" && <>
          {field(phrasing("Service", "服务"), <select value={provider} onChange={(e) => setProvider(e.target.value)}><option value="anthropic">Anthropic</option><option value="openai">{phrasing("OpenAI-compatible", "OpenAI 兼容")}</option></select>)}
          {field(phrasing("Model", "模型"), <input value={name} onChange={(e) => setName(e.target.value)} />)}
          {field(phrasing("Key from", "密钥来自"), <input defaultValue={provider === "anthropic" ? "ANTHROPIC_API_KEY" : "OPENAI_API_KEY"} key={provider} />)}
          {provider === "openai" && field(phrasing("Address", "接口地址"), <input placeholder="https://api.example.com/v1" />)}
        </>}
        {kind === "decision" && <>
          {field(phrasing("Address", "接口地址"), <input placeholder="https://decision.example.com/v1" />)}
          {field(phrasing("Model", "模型"), <input value={name === "claude-haiku-4-5" ? "jev-1" : name} onChange={(e) => setName(e.target.value)} />)}
          {field(phrasing("Key from", "密钥来自"), <input defaultValue="JEV_API_KEY" />)}
        </>}
        {kind === "command" && <>
          {field(phrasing("Command", "命令"), <input className="mono" defaultValue="/usr/local/bin/my-judge --json" />)}
          {field(phrasing("Name in records", "记录里的名字"), <input value={name === "claude-haiku-4-5" ? "my-judge" : name} onChange={(e) => setName(e.target.value)} />)}
        </>}
        {field(phrasing("Give up after", "超时"), <input defaultValue="8" className="short-input" aria-describedby="timeout-hint" />)}
        <p className="field-hint muted" id="timeout-hint">{phrasing("Seconds. After that the message shows “tone not judged yet” and the agent falls back to a subagent; nothing retries or queues.",
          "单位是秒。超时后显示「语气还没判断」，由 agent 改用 subagent 判断；不重试，也不排队。")}</p>
        <p className="field-hint muted">{phrasing("Only the name of an environment variable is stored, never the key. Only the message, the questions and how you relate to the recipient are sent: no accounts, phone numbers or emails.",
          "只保存环境变量的名字，不保存密钥。发出去的只有消息正文、要判断的问题，以及你和收件人的关系；不发账号、电话和邮箱。")}</p>
        <div className="flex gap-2"><Button className="primary" onClick={() => setJudge({ kind, name: kind === "llm" ? name : kind === "decision" ? (name === "claude-haiku-4-5" ? "jev-1" : name) : (name === "claude-haiku-4-5" ? "my-judge" : name) })}>{phrasing("Save and try once", "保存并试一次")}</Button>
          {judge && <Button className="subtle" onClick={() => setJudge(undefined)}>{phrasing("Turn off", "关掉")}</Button>}</div>
      </div>
    </section>
    <section className="panel" aria-labelledby="look"><h3 id="look">{phrasing("Language and appearance", "语言和外观")}</h3>
      <div className="kv"><span>{phrasing("Language", "语言")}</span><LanguageMenu value={language} open={languageOpen} onOpenChange={setLanguageOpen} onChange={changeLanguage} /></div>
      <div className="kv"><span>{phrasing("Appearance", "外观")}</span><ThemeSwitch theme={theme} setTheme={setTheme} /></div>
    </section>
  </div>
}

/** What to keep in mind with someone. Mock lines until GET /api/people/{id}/guide is ready. */
function KeepInMind({ lang, id, name }: { lang: mock.Lang; id: string; name: string }) {
  const { phrasing } = useStrings()
  const [about, setAbout] = useState("bad_news")
  const lines = mock.guide(lang, id, about)
  return <section className="panel keep-in-mind" aria-labelledby="keep-in-mind">
    <h3 id="keep-in-mind">{phrasing(`Keep in mind with ${name}`, `跟${name}说话要注意`)}<span className="mock-note">{phrasing("sample text", "示例内容")}</span></h3>
    <div className="about-switch" role="group" aria-label={phrasing("What it's about", "要说的事")}>
      <span className="muted">{phrasing("What it's about", "要说的事")}</span>
      {mock.abouts.map((a) => <button type="button" key={a.id} className="chip" aria-pressed={about === a.id} onClick={() => setAbout(a.id)}>{phrasing(...a.label)}</button>)}
    </div>
    <ol className="guide-lines">{lines.map((line, i) => <li key={i}>
      <details><summary>{line.tag && <Tag tag={line.tag} />}<span>{line.text}</span></summary><p className="muted">{phrasing("Why: ", "为什么：")}{line.why}</p></details>
    </li>)}</ol>
  </section>
}
