import { useEffect, useMemo, useState, type ReactNode } from "react"
import { ArrowRight, BookText, ChevronDown, CircleAlert, CircleCheck, CircleX, Eye, Inbox, MessageSquare, Monitor, Moon, Search, Settings, ShieldAlert, Sun, Tag as TagIcon, Trash2, UserPlus, Users } from "lucide-react"
import { useStrings } from "../strings"
import { AllRules, BatchBar, DeleteDialog, NewContactDialog, RulesByLayer, kindNames } from "./manage"
import { LanguageMenu, type Language } from "../components/language"
import { Avatar, Button, Panel, SearchField } from "../components/ui"
import * as mock from "./data"
import { applyBrand, Logo, readBrand, type Brand } from "../brand/logo"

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
const readPage = (): Page => (["inbox", "people", "rules", "messages", "settings"] as const).find((p) => location.hash.slice(1).split("/")[0] === p) ?? "inbox"

export function ProtoApp({ language, changeLanguage, theme, setTheme }: {
  language: Language; changeLanguage: (l: Language) => void; theme: Theme; setTheme: (t: Theme) => void
}) {
  const { chinese, phrasing, t } = useStrings()
  const lang: mock.Lang = chinese ? "zh" : "en"
  const [page, setPage] = useState(readPage)
  const [person, setPerson] = useState(() => location.hash.split("/")[1] ?? "c_zhang")
  const [model, setModel] = useState(() => sessionStorage.getItem("proto-model") ?? "")
  const [languageOpen, setLanguageOpen] = useState(false)
  useEffect(() => {
    const onHash = () => { setPage(readPage()); const id = location.hash.split("/")[1]; if (id) setPerson(id) }
    addEventListener("hashchange", onHash)
    return () => removeEventListener("hashchange", onHash)
  }, [])
  const go = (next: Page, id?: string) => { location.hash = id ? `${next}/${id}` : next; setPage(next); if (id) setPerson(id) }
  const title = page === "settings" ? phrasing("Settings", "设置") : phrasing(...nav.find((n) => n.id === page)!.label)
  useEffect(() => { document.title = `${title} · agent2human` }, [title])
  const waiting = mock.inbox(lang).length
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
        <Button className="quick-search"><Search size={15} /><span>{phrasing("Search people and rules", "搜索人和规矩")}</span><kbd>⌘K</kbd></Button>
        <ThemeSwitch theme={theme} setTheme={setTheme} />
      </header>
      <div className="page-content">
        {page === "inbox" && <InboxPage lang={lang} go={go} />}
        {page === "people" && <PeoplePage lang={lang} current={person} onSelect={(id) => go("people", id)} model={model} go={go} />}
        {page === "rules" && <RulesPage lang={lang} />}
        {page === "messages" && <MessagesPage lang={lang} />}
        {page === "settings" && <SettingsPage model={model} setModel={(m) => { sessionStorage.setItem("proto-model", m); setModel(m) }}
          language={language} changeLanguage={changeLanguage} languageOpen={languageOpen} setLanguageOpen={setLanguageOpen} theme={theme} setTheme={setTheme} />}
      </div>
    </main>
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
const relationNames: Record<mock.Person["relation"], [string, string]> = {
  boss: ["Boss", "老板"], manager: ["Manager", "上级"], peer: ["Peer", "平级"], report: ["Direct report", "下属"], customer: ["Customer", "客户"], chat: ["Group chat", "群"],
}
const familiarityNames: Record<mock.Person["familiarity"], [string, string]> = {
  stranger: ["Never talked", "不认识"], acquaintance: ["Know a little", "认识"], familiar: ["Know well", "熟悉"], close: ["Close", "很熟"],
}
const levelNames: Record<mock.Person["mayKnow"], [string, string]> = {
  public: ["Public only", "只能知道公开的"], internal: ["Internal", "内部"], confidential: ["Confidential", "机密"], restricted: ["Everything", "全部"],
}

function PeoplePage({ lang, current, onSelect, model, go }: { lang: mock.Lang; current: string; onSelect: (id: string) => void; model: string; go: (p: Page) => void }) {
  const { phrasing } = useStrings()
  const [query, setQuery] = useState("")
  const [filter, setFilter] = useState<"" | "pending">("")
  const [selected, setSelected] = useState<string[]>(() => sessionStorage.getItem("proto-select")?.split(",").filter(Boolean) ?? [])
  const [creating, setCreating] = useState(false)
  const all = mock.people(lang)
  const visible = all.filter((p) => (!filter || p.pendingSetup) && (p.name + p.title).toLowerCase().includes(query.toLowerCase()))
  const active = all.find((p) => p.id === current) ?? all[0]
  const toggle = (id: string) => setSelected((before) => before.includes(id) ? before.filter((x) => x !== id) : [...before, id])
  return <div className="contacts-view">
    <div className="contact-list">
      <div className="list-header">
        <SearchField label={phrasing("Search people and chats", "搜索人和群")} value={query} onChange={setQuery} />
        <div className="people-filters" role="group" aria-label={phrasing("Filter", "筛选")}>
          {[phrasing("Role", "角色"), phrasing("Tag", "标签"), phrasing("Channel", "渠道")].map((label) => <Button key={label} className="filter-button">{label}<ChevronDown size={12} /></Button>)}
          <Button className="filter-button" aria-pressed={filter === "pending"} onClick={() => setFilter(filter ? "" : "pending")}>{phrasing("Unconfirmed", "未确认")} {all.filter((p) => p.pendingSetup).length}</Button>
          <Button className="icon-button ml-auto" aria-label={phrasing("New contact", "新建联系人")} title={phrasing("New contact", "新建联系人")} onClick={() => setCreating(true)}><UserPlus size={16} /></Button>
        </div>
      </div>
      {selected.length > 0 && <BatchBar count={selected.length} onClear={() => setSelected([])} />}
      <div className="list-body">
        {(["person", "group"] as const).map((kind) => {
          const list = visible.filter((p) => p.kind === kind)
          return list.length > 0 && <section key={kind}><h2 className="nav-group">{kind === "person" ? phrasing("People", "人") : phrasing("Group chats", "群")}</h2>
            {list.map((p) => <div className="select-row" key={p.id}>
              <input type="checkbox" aria-label={phrasing(`Select ${p.name}`, `选择${p.name}`)} checked={selected.includes(p.id)} onChange={() => toggle(p.id)} />
              <button type="button" className="contact-row" aria-current={p.id === active.id} onClick={() => onSelect(p.id)}>
              {p.kind === "group" ? <span className="avatar" aria-hidden="true">#</span> : <Avatar name={p.name} />}
              <span className="min-w-0"><b>{p.name}</b><small>{phrasing(...relationNames[p.relation])} · {p.title}</small></span>
              {p.guessed && <span className="guess-mark ml-auto">{phrasing("Guessed", "推测")}</span>}
            </button></div>)}
          </section>
        })}
      </div>
    </div>
    <PersonPage key={active.id + lang} lang={lang} person={active} model={model} go={go} />
    <NewContactDialog open={creating} onOpenChange={setCreating} />
  </div>
}

function PersonPage({ lang, person, model, go }: { lang: mock.Lang; person: mock.Person; model: string; go: (p: Page) => void }) {
  const { phrasing } = useStrings()
  const [about, setAbout] = useState("bad_news")
  const [deleting, setDeleting] = useState(false)
  const lines = mock.guide(lang, person.id, about)
  const fact = (label: string, value: string, guessed?: boolean) => <div className="person-fact"><span>{label}</span><b>{value}</b>
    {guessed && <span className="guess-mark" title={person.evidence?.join("; ")}>{phrasing("Guessed", "推测")}</span>}</div>
  const group = person.kind === "group"
  return <article className="contact-detail person-page">
    <header className="contact-header">
      {group ? <span className="avatar big" aria-hidden="true">#</span> : <Avatar name={person.name} large />}
      <div><h2>{person.name}</h2><p>{person.title}</p>
        <div className="contact-tags">{mock.personTags(person.id).map((tag) => <span className="chip" key={tag}><TagIcon size={11} />{mock.tagName(lang, tag)}</span>)}</div></div>
      <div className="contact-edit-button flex gap-2"><Button>{phrasing("Edit", "编辑")}</Button>
        <Button className="icon-button" aria-label={phrasing(`Delete ${person.name}`, `删除${person.name}`)} onClick={() => setDeleting(true)}><Trash2 size={15} /></Button></div>
    </header>
    <DeleteDialog name={person.name} open={deleting} onOpenChange={setDeleting} />
    <div className="person-facts">
      {fact(phrasing("Relationship", "关系"), phrasing(...relationNames[person.relation]), person.guessed?.includes("relation"))}
      {!group && fact(phrasing("How well you know them", "熟悉程度"), phrasing(...familiarityNames[person.familiarity]), person.guessed?.includes("familiarity"))}
      {fact(phrasing("How much they may know", "能知道到哪一级"), phrasing(...levelNames[person.mayKnow]))}
      {person.inYourName && fact(phrasing("Signed", "署名"), phrasing("In your name", "以你的名义（代笔）"))}
    </div>
    {person.guessed && <div className="guess-banner"><div><b>{phrasing("Imported by setup; a2h guessed some of this", "这是导入的，部分信息是 a2h 推测的")}</b>
      <ul>{person.evidence?.map((e) => <li key={e}>{e}</li>)}</ul></div><Button>{phrasing("Looks right", "没问题")}</Button></div>}
    <section className="panel keep-in-mind" aria-labelledby="keep-in-mind">
      <h3 id="keep-in-mind">{group ? phrasing("Keep in mind in this chat", "在这个群里说话要注意") : phrasing(`Keep in mind with ${person.name}`, `跟${person.name}说话要注意`)}</h3>
      <div className="about-switch" role="group" aria-label={phrasing("What it's about", "要说的事")}>
        <span className="muted">{phrasing("What it's about", "要说的事")}</span>
        {mock.abouts.map((a) => <button type="button" key={a.id} className="chip" aria-pressed={about === a.id} onClick={() => setAbout(a.id)}>{phrasing(...a.label)}</button>)}
      </div>
      <ol className="guide-lines">{lines.map((line, i) => <li key={i}>
        <details><summary>{line.tag && <Tag tag={line.tag} />}<span>{line.text}</span></summary><p className="muted">{phrasing("Why: ", "为什么：")}{line.why}</p></details>
      </li>)}</ol>
    </section>
    <AllRules lang={lang} person={person} />
    <TryMessage lang={lang} model={model} go={go} name={person.name} />
    <div className="person-more">
      <Panel title={phrasing("Accounts", "账号")}>{person.accounts.map(([platform, value]) => <div className="kv" key={platform}><span>{platform}</span><code>{value}</code></div>)}</Panel>
      <Panel title={group ? phrasing("Key members", "关键成员") : phrasing("Chats", "所在的群")}>
        {(group ? person.members ?? [] : person.groups).map((g) => <p className="plain-row" key={g}>{g}</p>)}
        {!(group ? person.members : person.groups)?.length && <p className="plain-row muted">{phrasing("None", "没有")}</p>}
      </Panel>
    </div>
  </article>
}

export function Tag({ tag }: { tag: NonNullable<mock.GuideLine["tag"]> | mock.RuleLine["tag"] | mock.Kind }) {
  const { phrasing } = useStrings()
  const kind = tag === "approval" ? "approve" : tag
  const [en, zh] = kindNames[kind]
  return <span className={`rule-tag ${kind}`}>{phrasing(en, zh)}</span>
}

function TryMessage({ lang, model, go, name }: { lang: mock.Lang; model: string; go: (p: Page) => void; name: string }) {
  const { phrasing } = useStrings()
  const [text, setText] = useState(() => sessionStorage.getItem("proto-draft") ?? (lang === "zh" ? mock.sampleDrafts.insult[1] : mock.sampleDrafts.insult[0]))
  const result = useMemo(() => text.trim() ? mock.check(lang, text, model || undefined) : undefined, [lang, text, model])
  const verdicts: Record<mock.Verdict, { title: [string, string]; icon: ReactNode }> = {
    ok: { title: ["Good to send", "能发"], icon: <CircleCheck /> },
    revise: { title: ["Revise first", "改一下再发"], icon: <CircleAlert /> },
    blocked: { title: ["Don't send", "不能发"], icon: <CircleX /> },
    unjudged: { title: ["Hard rules are fine; tone not checked", "硬规则没问题，语气没检查"], icon: <CircleAlert /> },
  }
  const marked = result?.issues.reduce<ReactNode[]>((parts, issue) => parts.flatMap((part): ReactNode[] => typeof part !== "string" ? [part]
    : part.split(issue.snippet).flatMap((piece, i, all): ReactNode[] => i < all.length - 1 ? [piece, <mark className="must" key={issue.snippet + i}>{issue.snippet}</mark>] : [piece])), [text])
  return <section className="panel try-message" aria-labelledby="try-message">
    <h3 id="try-message">{phrasing("Try a message", "试写一条")}<span className="muted">{phrasing(`to ${name}`, `给${name}`)}</span></h3>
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
        <div><dt>{phrasing("Tone and judgment", "语气和分寸")}</dt><dd>{result.tone.by === "model"
          ? phrasing(`${result.tone.total} checked by the checking model (${result.tone.model}) · all fine`, `检查模型（${result.tone.model}）检查了 ${result.tone.total} 条 · 都没问题`)
          : result.verdict === "blocked"
            ? phrasing(`${result.tone.total} not checked: the message already can't go out`, `${result.tone.total} 条没检查：已经不能发了`)
            : <>{phrasing(`${result.tone.total} not checked: no checking model yet. `, `${result.tone.total} 条没检查：还没配检查模型。`)}<a href="#settings" className="directory-link" onClick={(e) => { e.preventDefault(); go("settings") }}>{phrasing("Set one up", "去设置")}</a></>}</dd></div>
      </dl>
    </div>}
  </section>
}

/* 规矩 */
function RulesPage({ lang }: { lang: mock.Lang }) {
  const { phrasing } = useStrings()
  return <RulesByLayer lang={lang} extra={<div className="rules-page">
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
      <time>{m.when}</time><span className="record-summary"><b>{m.to}</b><span className="record-meta">{m.about} · {m.checkedBy}</span></span>
      <span className={`status-chip ${m.status}`}>{phrasing(...status[m.status])}</span>
    </button></li>)}</ol>
    <section className="record-details">
      <div className="record-detail-heading"><h2>{active.to}</h2><span className={`status-chip ${active.status}`}>{phrasing(...status[active.status])}</span></div>
      <pre className="panel record-text">{active.text}</pre>
      <dl className="panel record-check">
        <div><dt>{phrasing("What it's about", "要说的事")}</dt><dd>{active.about}</dd></div>
        <div><dt>{phrasing("Signed", "署名")}</dt><dd>{active.signed === "you" ? phrasing("In your name", "以你的名义") : phrasing("As the agent", "agent")}</dd></div>
        <div><dt>{phrasing("Checked by", "谁检查的")}</dt><dd>{active.checkedBy}</dd></div>
      </dl>
      {active.status === "waiting" && <div className="flex gap-2"><Button className="primary">{phrasing("Send it", "可以发")}</Button><Button>{phrasing("Don't send", "不发了")}</Button></div>}
    </section>
  </div>
}

/* 设置 */
function SettingsPage({ model, setModel, language, changeLanguage, languageOpen, setLanguageOpen, theme, setTheme }: {
  model: string; setModel: (m: string) => void; language: Language; changeLanguage: (l: Language) => void
  languageOpen: boolean; setLanguageOpen: (o: boolean) => void; theme: Theme; setTheme: (t: Theme) => void
}) {
  const { phrasing } = useStrings()
  const [provider, setProvider] = useState("anthropic")
  const [name, setName] = useState(model || "claude-haiku-4-5")
  const [env, setEnv] = useState(provider === "anthropic" ? "ANTHROPIC_API_KEY" : "OPENAI_API_KEY")
  return <div className="proto-page settings-page">
    <section className="panel" aria-labelledby="judge"><h3 id="judge">{phrasing("Checking model", "检查模型")}
      <span className={`status-chip ${model ? "sent" : "waiting"} ml-auto`}>{model ? phrasing(`On · ${model}`, `已开启 · ${model}`) : phrasing("Not set up", "还没配")}</span></h3>
      <p className="plain-row muted">{phrasing("A separate model reads each message for tone and judgment: insults, blame, hidden bad news, hinting at things not to share. Without it, a2h only checks hard rules and never says “Good to send”.",
        "一个独立的模型会读每条消息，检查语气和分寸：有没有骂人、甩锅、把坏消息藏起来、暗示不能说的事。不配的话，a2h 只检查硬规则，永远不会说「能发」。")}</p>
      <div className="plain-row settings-form">
        <label className="edit-field"><span>{phrasing("Service", "服务")}</span>
          <select value={provider} onChange={(e) => { setProvider(e.target.value); setEnv(e.target.value === "anthropic" ? "ANTHROPIC_API_KEY" : "OPENAI_API_KEY") }}>
            <option value="anthropic">Anthropic</option><option value="openai">{phrasing("OpenAI-compatible", "OpenAI 兼容")}</option></select></label>
        <label className="edit-field"><span>{phrasing("Model", "模型")}</span><input value={name} onChange={(e) => setName(e.target.value)} /></label>
        <label className="edit-field"><span>{phrasing("Key from", "密钥来自")}</span><input value={env} onChange={(e) => setEnv(e.target.value)} /></label>
        {provider === "openai" && <label className="edit-field"><span>{phrasing("Address", "接口地址")}</span><input placeholder="https://api.example.com/v1" /></label>}
        <p className="field-hint muted">{phrasing("Only the name of an environment variable is stored. The key itself never enters a2h's database, output or logs. Only the message, the questions and how you relate to the recipient are sent: no accounts, phone numbers or emails.",
          "只保存环境变量的名字，密钥本身不进 a2h 的数据库、输出和日志。发给模型的只有消息正文、要检查的问题，以及你和收件人的关系；不发账号、电话和邮箱。")}</p>
        <div className="flex gap-2"><Button className="primary" onClick={() => setModel(name)}>{phrasing("Save and try once", "保存并试一次")}</Button>
          {model && <Button className="subtle" onClick={() => setModel("")}>{phrasing("Turn off", "关掉")}</Button>}</div>
      </div>
    </section>
    <BrandChoice />
    <section className="panel" aria-labelledby="look"><h3 id="look">{phrasing("Language and appearance", "语言和外观")}</h3>
      <div className="kv"><span>{phrasing("Language", "语言")}</span><LanguageMenu value={language} open={languageOpen} onOpenChange={setLanguageOpen} onChange={changeLanguage} /></div>
      <div className="kv"><span>{phrasing("Appearance", "外观")}</span><ThemeSwitch theme={theme} setTheme={setTheme} /></div>
    </section>
  </div>
}

/** Prototype only: lets glenn compare the three colour schemes for the new mark. */
function BrandChoice() {
  const { phrasing } = useStrings()
  const [brand, setBrand] = useState<Brand>(readBrand)
  const choose = (next: Brand) => { localStorage.setItem("a2h-brand", next); applyBrand(next); setBrand(next) }
  const options: [Brand, [string, string]][] = [["a", ["Original orange", "原色橙红"]], ["b", ["Muted orange, also the accent", "柔和的橙，也用作强调色"]], ["c", ["Ink, one colour", "单色墨黑"]]]
  return <section className="panel" aria-labelledby="brand"><h3 id="brand">{phrasing("Brand colour (prototype)", "品牌配色（原型）")}</h3>
    <div className="brand-options">{options.map(([id, label]) => <button type="button" key={id} className="brand-option" data-option={id} aria-pressed={brand === id} onClick={() => choose(id)}>
      <Logo className="brand-option-logo" /><span>{id.toUpperCase()} · {phrasing(...label)}</span></button>)}</div>
  </section>
}
