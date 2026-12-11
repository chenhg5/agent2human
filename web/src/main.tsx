import { lazy, Suspense, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react"
import { createRoot } from "react-dom/client"
import { keepPreviousData, QueryClient, QueryClientProvider, useQueries, useQuery } from "@tanstack/react-query"
import { Command } from "cmdk"
import { CheckSquare, Copy, Globe, History, Layers, ListChecks, Monitor, Moon, Network, Search, Shield, Sun, UserSearch, Users } from "lucide-react"
import { LazyMotion, m, MotionConfig } from "motion/react"
import { api, briefPath, type Attribute, type Brief, type Contact, type Group, type Named, type Page, type Platform, type Policy, type Role, type Rule, type Selection, type Sensitivity } from "./api"
import { stringsFor, StringsContext, useStrings } from "./strings"
import { LanguageMenu, useLanguage } from "./components/language"
import { type Catalog, ContextBar, Empty, ErrorNotice, labelSource } from "./components/common"
import { BriefView } from "./components/brief"
import { AboutSearch } from "./components/about"
import { ContactsView } from "./components/contacts"
import { DraftWorkspace, emptyEditor, useDraftReview } from "./components/draft"
import { Button, CommandDialog } from "./components/ui"
import { ProtoApp } from "./proto/app"
import { applyBrand, Logo, readBrand } from "./brand/logo"
import "./style.css"

// Pages people open less often load on demand, so the first screen (draft check,
// brief, contacts) stays small; they are fetched in the background once the app is idle.
const pageModules = {
  groups: () => import("./components/groups"),
  records: () => import("./components/records"),
  sensitivity: () => import("./components/sensitivity"),
  setup: () => import("./components/setup"),
}
const GroupsView = lazy(() => pageModules.groups().then((module) => ({ default: module.GroupsView })))
const RecordsView = lazy(() => pageModules.records().then((module) => ({ default: module.RecordsView })))
const SensitivityView = lazy(() => pageModules.sensitivity().then((module) => ({ default: module.SensitivityView })))
const SetupReview = lazy(() => pageModules.setup().then((module) => ({ default: module.SetupReview })))

function preloadPages() {
  const load = () => { for (const module of Object.values(pageModules)) void module().catch(() => undefined) }
  if ("requestIdleCallback" in window) requestIdleCallback(load, { timeout: 3000 })
  else setTimeout(load, 1500)
}

/** Shows "Loading…" only if a page takes longer than a moment, so fast loads do not flash. */
function PageLoading() {
  const { t } = useStrings()
  const [visible, setVisible] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setVisible(true), 250)
    return () => clearTimeout(timer)
  }, [])
  return <p className={`content-state muted ${visible ? "" : "invisible"}`} role="status">{visible ? t("loading") : ""}</p>
}

type Theme = "system" | "light" | "dark"
const pages = [
  { id: "check", icon: CheckSquare, group: "workbench" }, { id: "brief", icon: Layers, group: null },
  { id: "records", icon: History, group: null }, { id: "contacts", icon: Users, group: "policy" }, { id: "groups", icon: Network, group: null },
  { id: "sensitivity", icon: Shield, group: null }, { id: "setup", icon: ListChecks, group: null },
] as const
const easing = [0.32, 0.72, 0, 1] as const
const motionFeatures = () => import("./motion-features").then(({ default: features }) => features)

function readPage(): Page {
  // `a2h ui --page setup` lands on /?page=setup; keep the address a plain hash route.
  if (new URLSearchParams(location.search).get("page") === "setup") {
    history.replaceState(null, "", `${location.pathname}#setup`)
    return "setup"
  }
  const hash = location.hash.slice(1)
  return pages.find(({ id }) => id === hash)?.id ?? "check"
}

function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => {
    const saved = localStorage.getItem("a2h-ui-theme")
    return saved === "dark" || saved === "light" ? saved : "system"
  })
  useEffect(() => {
    const preference = matchMedia("(prefers-color-scheme: dark)")
    const update = () => {
      document.documentElement.dataset.theme = theme === "system" ? (preference.matches ? "dark" : "light") : theme
    }
    update()
    localStorage.setItem("a2h-ui-theme", theme)
    preference.addEventListener("change", update)
    return () => preference.removeEventListener("change", update)
  }, [theme])
  return [theme, setTheme] as const
}

// A development build reports `git describe` output (v0.3.0-4-g5b1fc14-dirty); show the release it builds on.
function shortVersion(version?: string) {
  if (!version) return "—"
  const release = /^v?\d+\.\d+\.\d+/.exec(version)?.[0]
  return release && release !== version ? `${release}-dev` : version
}

function query<T>(path: string) {
  return { queryKey: [path], queryFn: ({ signal }: { signal: AbortSignal }) => api<T>(path, signal) }
}

function LocalizedApp() {
  const { language, locale, changeLanguage } = useLanguage()
  const strings = useMemo(() => stringsFor(locale), [locale])
  const [theme, setTheme] = useTheme()
  // v0.5 prototype: the new structure on mock data, for review before it is wired to real endpoints.
  return <StringsContext.Provider value={strings}>
    {location.search.includes("legacy") ? <App language={language} changeLanguage={changeLanguage} />
      : <ProtoApp language={language} changeLanguage={changeLanguage} theme={theme} setTheme={setTheme} />}
  </StringsContext.Provider>
}

function App({ language, changeLanguage }: Pick<ReturnType<typeof useLanguage>, "language" | "changeLanguage">) {
  const strings = useStrings()
  const { chinese, t } = strings
  const [page, setPage] = useState(readPage)
  const [theme, setTheme] = useTheme()
  const [selection, setSelection] = useState<Selection>({ to: [], scenario: "", channel: "" })
  const [selectedContact, setSelectedContact] = useState("")
  const [selectedGroup, setSelectedGroup] = useState("")
  const [findMode, setFindMode] = useState(false)
  const [focusedRule, setFocusedRule] = useState<Rule>()
  const [editor, setEditor] = useState(emptyEditor)
  const [commandOpen, setCommandOpen] = useState(false)
  const [languageOpen, setLanguageOpen] = useState(false)
  const languageFromCommand = useRef(false)
  const commandTrigger = useRef<HTMLButtonElement>(null)
  const [copyStatus, setCopyStatus] = useState<"copied" | "copyFailed">()
  const [contactList, roleList, scenarioList, channelList, rules, info, platforms, groupList, attributes, sensitivity] = useQueries({ queries: [
    query<Contact[]>("contacts"), query<Role[]>("roles"), query<Named[]>("scenarios"),
    query<Named[]>("channels"), query<Rule[]>("rules"), query<Policy>("policy/version"),
    { ...query<Platform[]>(`platforms?lang=${chinese ? "zh" : "en"}`), placeholderData: keepPreviousData },
    query<Group[]>("groups"), query<Attribute[]>("attributes"), query<Sensitivity[]>("sensitivity"),
  ] })
  const data: Catalog = { contacts: contactList.data ?? [], groups: groupList.data ?? [], roles: roleList.data ?? [], scenarios: scenarioList.data ?? [], channels: channelList.data ?? [] }
  const titles = new Map((rules.data ?? []).map((rule) => [rule.id, rule.statement]))
  const enabled = !!(selection.to.length && selection.scenario)
  const brief = useQuery({ ...query<Brief>(briefPath(selection)), enabled })
  const review = useDraftReview(selection, editor)
  const draftText = review.report?.text
  const disabled = !draftText || review.running
  const showsContext = page === "check" || page === "brief"

  useLayoutEffect(() => {
    document.documentElement.lang = chinese ? "zh-CN" : "en"
    document.title = `${t(page)} · agent2human`
  }, [chinese, page, t])
  useEffect(preloadPages, [])
  useEffect(() => {
    const onHash = () => setPage(readPage())
    addEventListener("hashchange", onHash)
    return () => removeEventListener("hashchange", onHash)
  }, [])
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (!event.metaKey && !event.ctrlKey) return
      if (event.key.toLowerCase() === "k") {
        event.preventDefault()
        setCommandOpen((open) => !open)
      } else if (event.key === "Enter" && page === "check" && !commandOpen) {
        event.preventDefault()
        void review.run()
      }
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [page, commandOpen, review.run])
  useEffect(() => {
    if (!copyStatus) return
    const timer = setTimeout(() => setCopyStatus(undefined), 2200)
    return () => clearTimeout(timer)
  }, [copyStatus])
  useEffect(() => {
    if (page !== "brief" || !focusedRule) return
    document.getElementById(`rule-${focusedRule.id}`)?.scrollIntoView({ block: "nearest" })
  }, [page, focusedRule, brief.data])

  const navigate = (next: Page) => {
    setFocusedRule(undefined)
    location.hash = next
    setPage(next)
  }
  const showContact = (id: string) => {
    setSelectedContact(id)
    navigate("contacts")
  }
  const showGroup = (id: string) => {
    setSelectedGroup(id)
    navigate("groups")
  }
  const showGroupBrief = (id: string) => {
    setSelection((before) => ({ ...before, to: [id] }))
    navigate("brief")
  }
  const copy = async () => {
    if (!draftText || disabled) return
    try {
      await navigator.clipboard.writeText(draftText)
      setCopyStatus("copied")
    } catch {
      setCopyStatus("copyFailed")
    }
  }
  const catalogError = [contactList.error, roleList.error, scenarioList.error, channelList.error, rules.error, info.error, groupList.error, attributes.error].find(Boolean)
  const loading = contactList.isPending || roleList.isPending || scenarioList.isPending || channelList.isPending || groupList.isPending
  return <div className="app-shell">
    <a className="skip" href="#main-content" onClick={(event) => {
      event.preventDefault()
      document.getElementById("main-content")?.focus()
    }}>{t("skip")}</a>
    <aside className="sidebar">
      <div className="brand"><Logo className="brand-logo" /><b>agent2human</b></div>
      <nav aria-label={t("actions")}>
        {pages.map(({ id, icon: Icon, group }) => <div key={id}>
          {group && <div className="nav-group">{t(group)}</div>}
          <a className="navigation" href={`#${id}`} aria-current={page === id ? "page" : undefined} onClick={() => { if (id === "brief") setFocusedRule(undefined) }}>
            <Icon size={16} />{t(id)}{id === "contacts" && <span className="ml-auto muted">{data.contacts.length}</span>}
          </a>
        </div>)}
      </nav>
      <div className="sidebar-bottom">
        <span className="app-version" title={[info.data?.app_version, info.data?.policy_version && `${t("policyVersion")} ${info.data.policy_version}`, info.data?.database].filter(Boolean).join("\n") || undefined}>
          a2h <code>{shortVersion(info.data?.app_version)}</code>
        </span>
        <LanguageMenu value={language} open={languageOpen} onOpenChange={setLanguageOpen} onChange={changeLanguage} />
      </div>
    </aside>
    <main id="main-content" tabIndex={-1}>
      <header className="toolbar">
        <h1>{t(page)}</h1><span className="toolbar-description">{t(`${page}Sub`)}</span>
        <Button ref={commandTrigger} className="quick-search" onClick={() => setCommandOpen(true)}><Search size={15} /><span>{t("search")}</span><kbd>⌘K</kbd></Button>
        <div className="theme-switch" role="group" aria-label={t("theme")}>
          {([["system", Monitor], ["light", Sun], ["dark", Moon]] as const).map(([id, Icon]) =>
            <button type="button" key={id} aria-pressed={theme === id} aria-label={t(id)} title={t(id)} onClick={() => setTheme(id)}>
              <Icon size={15} aria-hidden="true" />
            </button>)}
        </div>
      </header>
      {platforms.error && <div className="content-state"><ErrorNotice error={platforms.error} /></div>}
      {catalogError ? <div className="content-state"><ErrorNotice error={catalogError} /></div> : loading ? <p className="content-state muted" role="status">{t("loading")}</p> : <>
        {showsContext && <ContextBar data={data} value={selection} onChange={(value) => { setSelection(value); setFocusedRule(undefined) }}>
          {page === "check" && <>
            <Button onClick={() => navigate("brief")}>{t("viewBrief")}</Button>
            <Button disabled={!review.enabled} onClick={() => void review.run()} title="⌘↵ / ⌃↵" aria-keyshortcuts="Meta+Enter Control+Enter">{t("run")}</Button>
            <Button className="primary" disabled={disabled} onClick={() => void copy()}><Copy size={14} />{copyStatus === "copied" ? t("copied") : t("copy")}</Button>
            <span className="sr-only" role="status">{copyStatus ? t(copyStatus) : ""}</span>
          </>}
        </ContextBar>}
        {copyStatus === "copyFailed" && <p className="error" role="alert">{t(copyStatus)}</p>}
        {showsContext && brief.error && <div className="content-state"><ErrorNotice error={brief.error} /></div>}
        {showsContext && !data.contacts.length && !data.groups.some((group) => group.kind === "chat") && <Empty><b>{t("emptyDirectory")}</b><p>{t("init")}</p></Empty>}
        <m.div className="page-content" key={page} initial={{ opacity: 0, y: 4 }} animate={{ opacity: 1, y: 0 }}>
          {page === "check" && <DraftWorkspace editor={editor} onChange={setEditor} brief={brief.data} review={review} data={data} titles={titles} channel={selection.channel} />}
          {page === "brief" && (enabled && brief.isPending ? <p className="content-state muted">{t("loading")}</p> :
            <BriefView brief={brief.data} data={data} focusRule={focusedRule} categories={sensitivity.data ?? []} />)}
          {page === "contacts" && <ContactsView data={data} current={selectedContact} onSelect={setSelectedContact} onGroup={showGroup} titles={titles} platforms={platforms.data ?? []} attributes={attributes.data ?? []} />}
          <Suspense fallback={<PageLoading />}>
          {page === "groups" && <GroupsView data={data} current={selectedGroup} platforms={platforms.data ?? []}
            onSelect={setSelectedGroup} onContact={showContact} onBrief={showGroupBrief} />}
          {page === "sensitivity" && (sensitivity.error ? <ErrorNotice error={sensitivity.error} />
            : sensitivity.isPending ? <p className="content-state muted" role="status">{t("loading")}</p>
            : <SensitivityView categories={sensitivity.data} />)}
          {page === "records" && <RecordsView data={data} platforms={platforms.data ?? []} />}
          {page === "setup" && <SetupReview data={data} platforms={platforms.data ?? []} />}
          </Suspense>
        </m.div>
      </>}
    </main>
    <CommandDialog open={commandOpen} onOpenChange={setCommandOpen}
      content={findMode ? <AboutSearch onBack={() => setFindMode(false)}
        onContact={(id) => { showContact(id); setCommandOpen(false) }}
        onGroup={(id) => { showGroup(id); setCommandOpen(false) }} /> : undefined}
      onCloseAutoFocus={() => {
      setFindMode(false)
      if (languageFromCommand.current) {
        languageFromCommand.current = false
        setLanguageOpen(true)
      } else commandTrigger.current?.focus()
    }}>
      <Command.Group heading={t("actions")}>{pages.map(({ id, icon: Icon }) =>
        <Command.Item key={id} value={`page-${id}`} keywords={[t(id)]} onSelect={() => { navigate(id); setCommandOpen(false) }}><Icon size={15} />{t(id)}</Command.Item>)}
        <Command.Item value="find-about" keywords={["找人", "who", "responsible"]} onSelect={() => setFindMode(true)}>
          <UserSearch size={15} />{t("findAbout")}
        </Command.Item>
        <Command.Item value="change-language" keywords={["Language", "语言"]} onSelect={() => {
          languageFromCommand.current = true
          setCommandOpen(false)
        }}><Globe size={15} />{t("changeLanguage")}</Command.Item>
      </Command.Group>
      <Command.Group heading={t("contacts")}>{data.contacts.map((c) =>
        <Command.Item key={c.id} value={`contact-${c.id}`} keywords={[c.name, c.org ?? "", c.title ?? "", ...c.aliases, ...c.responsibilities]} onSelect={() => {
          showContact(c.id); setCommandOpen(false)
        }}>{c.name}</Command.Item>)}</Command.Group>
      <Command.Group heading={t("groups")}>{data.groups.map((group) =>
        <Command.Item key={group.id} value={`group-${group.id}`} keywords={[group.name, group.purpose ?? "", ...group.aliases]} onSelect={() => {
          showGroup(group.id); setCommandOpen(false)
        }}>{group.name}</Command.Item>)}</Command.Group>
      <Command.Group heading={t("scenario")}>{data.scenarios.map((s) =>
        <Command.Item key={s.id} value={`scenario-${s.id}`} keywords={[s.name]} onSelect={() => {
          setSelection((before) => ({ ...before, scenario: s.id })); navigate("brief"); setCommandOpen(false)
        }}>{s.name}</Command.Item>)}</Command.Group>
      <Command.Group heading={t("rules")}>{(rules.data ?? []).map((rule) =>
        <Command.Item key={rule.id} value={`rule-${rule.id}`} keywords={[rule.statement, labelSource(rule.scope, data, strings)]} onSelect={() => {
          navigate("brief"); setFocusedRule(rule); setCommandOpen(false)
        }}>{rule.statement}</Command.Item>)}</Command.Group>
    </CommandDialog>
  </div>
}

const client = new QueryClient({ defaultOptions: { queries: { staleTime: 1000, retry: false, refetchOnWindowFocus: true } } })
document.documentElement.dataset.theme = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"
applyBrand(readBrand())
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={client}>
    <LazyMotion features={motionFeatures} strict><MotionConfig reducedMotion="user" transition={{ duration: 0.26, ease: easing }}>
      <LocalizedApp />
    </MotionConfig></LazyMotion>
  </QueryClientProvider>,
)
