import { lazy, Suspense, useEffect, useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { api, type MessageFlag, type Platform, type Policy, type SetupView, type Sensitivity } from "../api"
import { useStrings } from "../strings"
import { LanguageMenu, type Language } from "../components/language"
import { Button } from "../components/ui"
import { BackForward } from "../components/history"
import { IconHome, IconMessage, IconMoon, IconPeople, IconRules, IconSearch, IconSettings, IconSidebar, IconSun, IconSystem, IconTray } from "../components/icons"
import { ExpiredPage, useSessionExpired } from "../components/expired"
import { UpdateBanner } from "../components/update"
import { useRemembered } from "../components/split"
import { Modal } from "./manage"
import { Logo } from "../brand/logo"
import { PeopleLive } from "./people-live"
import { RulesLive, ScopeRules } from "./rules-live"
import { ErrorNotice } from "../components/common"
import { useAllRules } from "./live"
import { SearchDialog } from "./search"
import { JudgeSettingsLive } from "./check-live"
// Export, import, backup and restore load with the settings dialog, off the first screen.
const DataSection = lazy(() => import("./data").then((m) => ({ default: m.DataSection })))
const ReviewSettingsLive = lazy(() => import("./review-live").then((m) => ({ default: m.ReviewSettingsLive })))
import { HomeLive } from "./home"
import { TodoLive } from "./todo"
import { MessagesLive } from "./messages"
import { useSetup } from "./live"
import { usePendingApprovals } from "./approvals"

type Page = "home" | "inbox" | "people" | "rules" | "messages"
type Theme = "system" | "light" | "dark"
const pages = ["home", "inbox", "people", "rules", "messages"] as const
const nav: { id: Page; icon: typeof IconHome; label: [string, string] }[] = [
  { id: "home", icon: IconHome, label: ["Home", "首页"] },
  { id: "inbox", icon: IconTray, label: ["To do", "待处理"] },
  { id: "people", icon: IconPeople, label: ["People", "人"] },
  { id: "rules", icon: IconRules, label: ["Rules", "规矩"] },
  { id: "messages", icon: IconMessage, label: ["Messages", "消息"] },
]

function readPage(): Page {
  // Setup review lands on /?page=setup#setup (or #setup): people, showing who setup left unconfirmed.
  if (new URLSearchParams(location.search).get("page") === "setup" || location.hash === "#setup") {
    try { sessionStorage.setItem("people-unconfirmed", "1") } catch { /* private mode */ }
    history.replaceState(history.state, "", `${location.pathname}#people`)
    return "people"
  }
  const head = location.hash.slice(1).split("/")[0]
  // Sign-in links land on #todo and #todo/<approval>: the To do page (#inbox is the same page).
  if (head === "todo") return "inbox"
  return pages.find((p) => head === p) ?? "home"
}
// #settings opens the settings dialog over the page you were on.
const wantsSettings = () => location.hash === "#settings"
const readSubject = () => decodeURIComponent(location.hash.split("/").slice(1).join("/"))

// A development build reports `git describe` output (v0.4.0-12-gabc1234-dirty); show the release it builds on.
function shortVersion(version?: string) {
  if (!version) return "—"
  const release = /^v?\d+\.\d+\.\d+/.exec(version)?.[0]
  return release && release !== version ? `${release}-dev` : version
}

type AppProps = {
  language: Language; changeLanguage: (l: Language) => void; theme: Theme; setTheme: (t: Theme) => void
}

export function App(props: AppProps) {
  const mode = useQuery({ queryKey: ["workbench"], queryFn: ({ signal }) => api<{remote_url: string}>("workbench", signal), staleTime: Infinity })
  const expired = useSessionExpired()
  if (expired) return <ExpiredPage />
  if (mode.error) return <main className="page-content"><ErrorNotice error={mode.error} /></main>
  if (!mode.data) return null
  if (mode.data.remote_url) return <RemoteRules {...props} url={mode.data.remote_url} />
  return <LocalApp {...props} />
}

function RemoteRules({ url, theme, setTheme, language, changeLanguage }: AppProps & { url: string }) {
  const { phrasing } = useStrings()
  const rules = useAllRules()
  const [subject, setSubject] = useState(readSubject)
  useEffect(() => {
    const onHash = () => setSubject(readSubject())
    addEventListener("hashchange", onHash)
    return () => removeEventListener("hashchange", onHash)
  }, [])
  const [scope, focus] = subject.split("/")
  const [languageOpen, setLanguageOpen] = useState(false)
  const scopes = new Map([["global", phrasing("Anywhere", "任何场合")]])
  for (const rule of rules.data ?? []) {
    if (rule.scope !== "global") scopes.set(rule.scope, `${rule.source.name} · ${rule.scope}`)
  }
  const current = scopes.has(scope) ? scope : "global"
  return <div className="app-shell remote-rules-workbench">
    <main>
      <header className="toolbar">
        <h1>{phrasing("Remote rules", "远程规矩")}</h1>
        <div className="ml-auto flex items-center gap-2">
          <LanguageMenu value={language} open={languageOpen} onOpenChange={setLanguageOpen} onChange={changeLanguage} />
          <ThemeSwitch theme={theme} setTheme={setTheme} />
        </div>
      </header>
      <div className="page-content">
        <p className="muted">{phrasing("Saving changes to", "改动会保存到")} <code>{url}</code></p>
        {rules.error && <ErrorNotice error={rules.error} />}
        {rules.data && <>
          <label>{phrasing("Rule scope", "生效范围")} <select value={current} onChange={(e) => { location.hash = `rules/${encodeURIComponent(e.target.value)}` }}>
            {[...scopes].map(([id, name]) => <option key={id} value={id}>{name}</option>)}
          </select></label>
          <ScopeRules key={current} scope={current} title={scopes.get(current)} focus={focus} />
        </>}
      </div>
    </main>
  </div>
}

function LocalApp({ language, changeLanguage, theme, setTheme }: AppProps) {
  const { chinese, phrasing, t } = useStrings()
  const [page, setPage] = useState(readPage)
  const [subject, setSubject] = useState(readSubject)
  const [searching, setSearching] = useState(false)
  const [languageOpen, setLanguageOpen] = useState(false)
  const [settings, setSettings] = useState(wantsSettings)
  const [folded, setFolded] = useRemembered("a2h-sidebar-folded", false)
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") { event.preventDefault(); setSearching((open) => !open) }
    }
    const onHash = () => {
      if (wantsSettings()) { setSettings(true); history.replaceState(history.state, "", `#${pageHash.current}`); return }
      setSettings(false); setPage(readPage()); setSubject(readSubject())
    }
    if (wantsSettings()) history.replaceState(history.state, "", "#home")
    addEventListener("keydown", onKey)
    addEventListener("hashchange", onHash)
    return () => { removeEventListener("keydown", onKey); removeEventListener("hashchange", onHash) }
  }, [])
  const pageHash = useRef("home")
  pageHash.current = subject ? `${page}/${subject}` : page
  const go = (hash: string) => { location.hash = hash }
  const title = phrasing(...nav.find((n) => n.id === page)!.label)
  useEffect(() => { document.title = `${title} · agent2human` }, [title])
  const lang = chinese ? "zh" : "en"
  const platforms = useQuery({ queryKey: [`platforms?lang=${lang}`], queryFn: ({ signal }) => api<Platform[]>(`platforms?lang=${lang}`, signal) })
  const info = useQuery({ queryKey: ["policy/version"], queryFn: ({ signal }) => api<Policy>("policy/version", signal) })
  const waiting = useWaitingCount()
  const version = shortVersion(info.data?.app_version)
  const expired = useSessionExpired()
  if (expired) return <ExpiredPage />
  return <div className={`app-shell ${folded ? "sidebar-folded" : ""}`}>
    <a className="skip" href="#main-content" onClick={(event) => { event.preventDefault(); document.getElementById("main-content")?.focus() }}>{t("skip")}</a>
    <aside className="sidebar">
      <div className="brand"><Logo className="brand-logo" /><b className="wordmark">agent<span>2</span>human</b></div>
      <nav aria-label={phrasing("Pages", "页面")}>
        {nav.map(({ id, icon: Icon, label }) => <a key={id} className="navigation" href={`#${id}`} aria-current={page === id ? "page" : undefined} title={folded ? phrasing(...label) : undefined}>
          <Icon size={16} /><span className="nav-label">{phrasing(...label)}</span>{id === "inbox" && waiting > 0 && <span className="nav-count">{waiting}</span>}
        </a>)}
      </nav>
      <div className="sidebar-bottom one-line">
        <button type="button" className="navigation" aria-haspopup="dialog" onClick={() => setSettings(true)} title={folded ? phrasing("Settings", "设置") : undefined}>
          <IconSettings /><span className="nav-label">{phrasing("Settings", "设置")}</span></button>
      </div>
    </aside>
    <main id="main-content" tabIndex={-1}>
      <header className="toolbar">
        <button type="button" className="plain-icon fold-sidebar" aria-label={folded ? phrasing("Show the sidebar", "展开侧栏") : phrasing("Hide the sidebar", "收起侧栏")}
          title={folded ? phrasing("Show the sidebar", "展开侧栏") : phrasing("Hide the sidebar", "收起侧栏")} aria-expanded={!folded} onClick={() => setFolded(!folded)}><IconSidebar /></button>
        <BackForward />
        {/* The sidebar shows where you are; the page title stays for screen readers and the window title. */}
        <h1 className="sr-only">{title}</h1>
        <Button className="quick-search" onClick={() => setSearching(true)} aria-keyshortcuts="Meta+K Control+K"><IconSearch size={15} /><span>{phrasing("Search people and rules", "搜索人和规矩")}</span><kbd>⌘K</kbd></Button>
        <ThemeSwitch theme={theme} setTheme={setTheme} />
      </header>
      <UpdateBanner />
      <div className="page-content">
        {page === "home" && <HomeLive go={go} platforms={platforms.data ?? []} openSettings={() => setSettings(true)} />}
        {page === "inbox" && <TodoLive go={go} platforms={platforms.data ?? []} focus={subject} />}
        {page === "people" && <PeopleLive current={subject} onSelect={(id) => go(id ? `people/${id}` : "people")} platforms={platforms.data ?? []} />}
        {page === "rules" && <RulesLive key={subject} initial={subject.includes(":") || subject.startsWith("global") || subject === "changes" || subject === "more" ? subject : undefined} extra={<MoreRules />} />}
        {page === "messages" && <MessagesLive current={subject} onSelect={(id) => go(`messages/${id}`)} platforms={platforms.data ?? []} />}
      </div>
    </main>
    <Modal open={settings} onOpenChange={setSettings} className="settings-dialog" title={phrasing("Settings", "设置")} footer={<Button className="primary" onClick={() => setSettings(false)}>{phrasing("Done", "完成")}</Button>}>
      <JudgeSettingsLive />
      <section className="panel" aria-labelledby="look"><h3 id="look">{phrasing("Language and appearance", "语言和外观")}</h3>
        <div className="kv"><span>{phrasing("Language", "语言")}</span><LanguageMenu value={language} open={languageOpen} onOpenChange={setLanguageOpen} onChange={changeLanguage} /></div>
        <div className="kv"><span>{phrasing("Appearance", "外观")}</span><ThemeSwitch theme={theme} setTheme={setTheme} /></div>
      </section>
      {settings && <Suspense fallback={null}><ReviewSettingsLive /></Suspense>}
      {settings && <Suspense fallback={null}><DataSection /></Suspense>}
      <section className="panel" aria-labelledby="about"><h3 id="about">{phrasing("About", "关于")}</h3>
        <div className="about-row"><span>{phrasing("Version", "版本")}</span><code title={info.data?.app_version}>a2h {version}</code></div>
        {info.data?.policy_version && <div className="about-row"><span>{t("policyVersion")}</span><code>{info.data.policy_version}</code></div>}
        {info.data?.database && <div className="about-row"><span>{phrasing("Database", "数据库")}</span><code>{info.data.database}</code></div>}
      </section>
    </Modal>
    <SearchDialog open={searching} onOpenChange={setSearching} go={go} />
  </div>
}

function useWaitingCount() {
  const setup = useSetup()
  const approvals = usePendingApprovals()
  const messages = useQuery({ queryKey: ["messages?limit=200"], queryFn: ({ signal }) => api<{ flags: MessageFlag[] }[]>("messages?limit=200", signal) })
  const people = setup.data && !setup.data.done && setup.data.progress.guessed + setup.data.progress.pending > 0 ? 1 : 0
  return people + (approvals.data?.length ?? 0) + (messages.data ?? []).filter((m) => m.flags.length).length
}

function ThemeSwitch({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const { t } = useStrings()
  return <div className="theme-switch" role="group" aria-label={t("theme")}>
    {([["system", IconSystem], ["light", IconSun], ["dark", IconMoon]] as const).map(([id, Icon]) =>
      <button type="button" key={id} aria-pressed={theme === id} aria-label={t(id)} title={t(id)} onClick={() => setTheme(id)}><Icon size={15} /></button>)}
  </div>
}

const levelNames: Record<string, [string, string]> = { public: ["Public", "公开"], internal: ["Internal", "内部"], confidential: ["Confidential", "机密"], restricted: ["Restricted", "绝密"] }

/** Rules › More: topics not to share (from the policy), and how signing works. */
function MoreRules() {
  const { phrasing } = useStrings()
  const topics = useQuery({ queryKey: ["sensitivity"], queryFn: ({ signal }) => api<Sensitivity[]>("sensitivity", signal) })
  return <div className="rules-page">
    <section className="panel" aria-labelledby="rules-topics"><h3 id="rules-topics">{phrasing("Things not to share", "不能随便说的事")}</h3>
      <p className="plain-row muted">{phrasing("Each person may know up to a level. The agent leaves out any topic above it.", "每个人能知道到某一级，超过的话题 agent 一律不提。")}</p>
      {(topics.data ?? []).map((topic) => <div className="kv" key={topic.id}><b>{topic.name}</b>
        <span className="directory-tags">{topic.terms.slice(0, 8).map((e) => <span className="chip" key={e}>{e}</span>)}</span>
        <small className="muted">{phrasing(`Only for people who may know “${phrasing(...levelNames[topic.level])}”`, `只对能知道到「${phrasing(...levelNames[topic.level])}」的人说`)}</small></div>)}
      {topics.isSuccess && !topics.data.length && <p className="plain-row muted">{phrasing("No topics defined.", "还没有定义。")}</p>}
    </section>
    <section className="panel" aria-labelledby="rules-sign"><h3 id="rules-sign">{phrasing("Signing and writing in your name", "署名和代笔")}</h3>
      <div className="kv"><span>{phrasing("Usually", "平时")}</span><span>{phrasing("Signed as the agent: messages carry the agent's footer where the platform allows one.", "署名 agent：平台允许时，消息带上「由 agent 代发」之类的署名。")}</span></div>
      <div className="kv"><span>{phrasing("Sent as you", "代你发")}</span><span>{phrasing("Only for people and chats you turned it on for (Signed, on their page). Written the way you write to them, with no footer; bad news, decisions, promises, money and sensitive topics come to you first.", "只对你打开了的人和群（在 TA 页面的「署名」里设置）。用你平时跟 TA 说话的样子写，不带署名；坏消息、请对方拍板、承诺、钱和敏感内容先给你过目。")}</span></div>
      <div className="kv"><span>{phrasing("Sent as you, without review", "代你发，不用审核")}</span><span>{phrasing("The same, but sent without coming to you first. Only where you chose it, after a warning.", "同上，但直接发出，不先给你过目。只在你确认过提示后才会打开。")}</span></div>
      <div className="kv"><span>{phrasing("Always", "任何时候")}</span><span>{phrasing("If asked, the agent never denies being an agent.", "被问到时，agent 不否认自己是 agent。")}</span></div>
    </section>
  </div>
}
