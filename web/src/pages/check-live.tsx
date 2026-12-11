// What to keep in mind, try a message, the checking model, to do and messages,
// on the real API (docs/api.md: guide, draft check, judge, messages, setup).
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, CircleAlert, CircleCheck, CircleX, Eye, ShieldAlert, Users } from "lucide-react"
import { api, type MessageFlag, type Platform, type SetupView } from "../api"
import { useStrings } from "../strings"
import { Button, ContextSelect } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useContacts, useGroups, useRefresh, useSetup, write, type Source } from "./live"
import { ApprovalsLive, usePendingApprovals } from "./approvals"

type Named = { id: string; name: string }
type Guide = { about: Named | null; abouts: Named[]; lines: { text: string; why: ({ source: Source } & ({ rule_id: string } | { knob: string }))[] }[] }
type Evidence = { snippet: string; start: number; end: number; in?: string; note?: string }
export type CheckItem = { rule_id: string; type: string; strength: string; from: string; pass: boolean; evidence?: Evidence[]; suggestion?: string }
export type JudgeItem = { rule_id: string; question: string; text?: string; strength: string; status: "pass" | "fail" | "not_judged"; answer?: { ok: boolean; quote?: string; reason?: string } }
export type Report = {
  verdict: "ok" | "revise" | "blocked" | "unjudged"; text: string
  summary: { rules: number; rules_failed: number; judgment: number; judged: number; judgment_failed: number; judged_by: string }
  checks: CheckItem[]; judge: JudgeItem[]; judged_by: string; judge_error?: { code: string; message: string }
  gate: { approval: "required" | "none"; reasons: { rule_id: string; text: string }[] }
}
export type JudgeSettings = { configured: boolean; type: string; provider?: string; model?: string; base_url?: string; key_env?: string; command?: string[]; timeout_seconds?: number; key_present: boolean; judged_by?: string; types: string[] }

const layerNames: Record<string, [string, string]> = {
  global: ["Anywhere", "任何场合"], audience: ["Audience", "对象"], pack: ["Rule pack", "规矩包"], role: ["Role", "角色"], tag: ["Tag", "标签"], group: ["Chat", "群"], contact: ["Only for them", "只对 TA"],
  locale: ["Language", "语言"], familiarity: ["Familiarity", "熟悉程度"], group_kind: ["Kind of chat", "群的类型"], merged: ["Combined", "合并"], scenario: ["About", "要说的事"], channel: ["Channel", "渠道"],
}

/** Who judged tone, from judged_by: model:<id>, decision:<id>, command:<name>, subagent, agent_self or none. */
export function JudgedBy({ value }: { value?: string }) {
  const { phrasing } = useStrings()
  const [kind, name = ""] = (value || "none").split(/:(.*)/s)
  const labels: Record<string, [string, string]> = {
    model: [`Model · ${name}`, `模型 · ${name}`], decision: [`Decision model · ${name}`, `decision 模型 · ${name}`], command: [`Command · ${name}`, `外部命令 · ${name}`],
    subagent: ["A subagent", "subagent"], agent_self: ["The agent itself", "agent 自己"], agent: ["The agent itself", "agent 自己"], none: ["Not checked", "没检查"],
  }
  const notes: Record<string, [string, string]> = {
    agent_self: ["Judged in the same context that wrote the message: weaker than a separate judge", "在写这条消息的同一个上下文里判断的，可信度比独立判断弱"],
    agent: ["Judged in the same context that wrote the message: weaker than a separate judge", "在写这条消息的同一个上下文里判断的，可信度比独立判断弱"],
    subagent: ["A separate agent judged it, not the one that wrote it", "由另起的 agent 判断，不是写消息的那个"],
  }
  const css = kind === "agent" ? "agent_self" : kind === "model" ? "model" : kind
  return <span className={`judged-by ${css}`} title={notes[kind] ? phrasing(...notes[kind]) : undefined}>{phrasing(...(labels[kind] ?? [value ?? "", value ?? ""]))}</span>
}

/** Marks rune ranges of text. */
function marked(text: string, ranges: { start: number; end: number }[]): ReactNode[] {
  const runes = Array.from(text)
  const sorted = [...ranges].sort((a, b) => a.start - b.start)
  const out: ReactNode[] = []
  let at = 0
  for (const r of sorted) {
    if (r.start < at) continue
    out.push(runes.slice(at, r.start).join(""), <mark className="must" key={r.start}>{runes.slice(r.start, r.end).join("")}</mark>)
    at = r.end
  }
  out.push(runes.slice(at).join(""))
  return out
}

/** What failed in a checked text: the text with the failing words marked, and each failed rule with how to fix it. */
export function Findings({ text, checks, judge }: { text: string; checks: CheckItem[]; judge?: JudgeItem[] }) {
  const { checkName, phrasing } = useStrings()
  const failed = checks.filter((c) => !c.pass)
  const judgeFailed = (judge ?? []).filter((j) => j.status === "fail")
  if (!failed.length && !judgeFailed.length) return null
  const runes = (x: string) => Array.from(x).length
  const ranges = [...failed.flatMap((c) => (c.evidence ?? []).filter((e) => !e.in || e.in === "text")),
    ...judgeFailed.flatMap((j) => { const q = j.answer?.quote; const i = q ? text.indexOf(q) : -1
      return q && i >= 0 ? [{ start: runes(text.slice(0, i)), end: runes(text.slice(0, i)) + runes(q) }] : [] })]
  return <>
    {ranges.length > 0 && <p className="try-text">{marked(text, ranges)}</p>}
    <ul className="try-issues">
      {failed.map((c) => <li key={c.rule_id}><b>{c.rule_id === "platform_limit" ? phrasing("Over the platform's limit", "超出平台的字数") : checkName(c.type)}</b>{c.evidence?.filter((e) => e.snippet).map((e, i) => <q key={i}>{e.snippet}</q>)}
        {c.evidence?.filter((e) => e.note).map((e, i) => <p className="evidence-note muted" key={i}>{e.note}</p>)}
        {c.suggestion && <div className="suggestion"><ArrowRight size={14} /><span>{c.suggestion}</span></div>}</li>)}
      {judgeFailed.map((j) => <li key={j.rule_id}><b>{j.text ?? j.question}</b>{j.answer?.quote && <q>{j.answer.quote}</q>}
        {j.answer?.reason && <div className="suggestion"><ArrowRight size={14} /><span>{j.answer.reason}</span></div>}</li>)}
    </ul>
  </>
}

/** Try a message: hard rules answer at once; the judge's answer replaces it when it comes back. */
export function TryMessageLive({ to, name, judge, ghost = "agent" }: { to: string; name: string; judge?: JudgeSettings; ghost?: "agent" | "as_user" | "as_user_direct" }) {
  const { phrasing } = useStrings()
  const scenarios = useQuery({ queryKey: ["scenarios"], queryFn: ({ signal }) => api<Named[]>("scenarios", signal) })
  const [about, setAbout] = useState("")
  const [text, setText] = useState("")
  const [hard, setHard] = useState<Report>()
  const [full, setFull] = useState<Report>()
  const [error, setError] = useState<unknown>()
  const [judging, setJudging] = useState(false)
  const run = useRef(0)
  useEffect(() => {
    const id = ++run.current
    setFull(undefined)
    setError(undefined)
    if (!text.trim()) { setHard(undefined); return }
    const timer = setTimeout(async () => {
      const body = { to: [to], ...(about && { scenario: about }), draft: { text } }
      try {
        const first = await api<Report>("draft/check", undefined, { ...body, judge: false })
        if (id !== run.current) return
        setHard(first)
        if (first.verdict !== "unjudged" || !judge?.configured) return
        setJudging(true)
        const second = await api<Report>("draft/check", undefined, body)
        if (id === run.current) setFull(second)
      } catch (e) {
        if (id === run.current) setError(e)
      } finally {
        if (id === run.current) setJudging(false)
      }
    }, 450)
    return () => clearTimeout(timer)
  }, [text, to, about, judge?.configured])
  const report = full ?? hard
  const titles: Record<Report["verdict"], [string, string]> = {
    ok: ["Good to send", "能发"], revise: ["Revise first", "改一下再发"], blocked: ["Don't send", "不能发"],
    unjudged: judging ? ["Hard rules are fine; tone not judged yet", "硬规则没问题，语气还没判断"] : ["Hard rules are fine; tone not checked", "硬规则没问题，语气没检查"],
  }
  const icons = { ok: <CircleCheck />, revise: <CircleAlert />, blocked: <CircleX />, unjudged: <CircleAlert /> }
  const why = report?.judge_error?.code
  const s = report?.summary
  return <section className="panel try-message" aria-labelledby="try-message">
    <h3 id="try-message">{phrasing("Try a message", "试写一条")}<span className="muted">{phrasing(`to ${name}`, `给${name}`)}</span>
      <span className="ml-auto"><ContextSelect compact label={phrasing("What it's about", "要说的事")} empty={phrasing("Anything", "随便说说")} value={about}
        choices={(scenarios.data ?? []).map(({ id, name }) => ({ id, name }))} onChange={setAbout} /></span></h3>
    {ghost !== "agent" && <p className="plain-row ghost-note">{ghost === "as_user_direct"
      ? phrasing("Sent as you, without your review: it is also checked for whether it reads like you and for agent-style writing.", "代你发，不经你过目：还会检查读起来像不像你本人，以及有没有 agent 腔。")
      : phrasing("Sent as you: it is also checked for whether it reads like you and for agent-style writing.", "代你发：还会检查读起来像不像你本人，以及有没有 agent 腔。")}</p>}
    <div className="plain-row"><textarea aria-label={phrasing("Your message", "要发的话")} rows={3} value={text}
      placeholder={phrasing("Paste or write a message to see whether it can go out.", "贴一段话，看能不能发。")} onChange={(e) => setText(e.target.value)} /></div>
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    {report && text.trim() && <div className="plain-row try-result">
      <div className={`try-verdict ${report.verdict}`} role="status"><span className="verdict-icon">{icons[report.verdict]}</span><b>{phrasing(...titles[report.verdict])}</b></div>
      <Findings text={report.text} checks={report.checks} judge={report.judge} />
      {report.gate.approval === "required" && <p className="notice approval-note"><Eye size={15} /><span><b>{phrasing("You check it first", "要你先过目")}</b> · {report.gate.reasons.map((r) => r.text).join(phrasing("; ", "；"))}</span></p>}
      {s && ghost !== "agent" && <dl className="checked-what voice-checks">
        <div><dt>{phrasing("Reads like you", "像不像你本人")}</dt><dd>{(() => {
          const j = report.judge.find((x) => x.rule_id === "as_user_sounds_like_you")
          return !j ? phrasing("Not asked", "这条没在检查") : j.status === "pass" ? phrasing("Yes", "像") : j.status === "fail" ? phrasing("Not quite", "不太像") + (j.answer?.reason ? ` · ${j.answer.reason}` : "")
            : judging ? phrasing("Being judged", "正在判断") : judge?.configured ? phrasing("Not judged yet", "还没判断") : phrasing("Not checked: no checking model yet", "没检查：还没配检查模型")
        })()}</dd></div>
        <div><dt>{phrasing("Agent-style writing", "agent 腔")}</dt><dd>{(() => {
          const c = report.checks.find((x) => x.type === "agent_style")
          return !c ? phrasing("Not checked", "没检查") : c.pass ? phrasing("None", "没有") : phrasing(`Found: ${(c.evidence ?? []).map((e) => e.snippet).join(", ")}`, `有：${(c.evidence ?? []).map((e) => `「${e.snippet}」`).join("")}`)
        })()}</dd></div>
      </dl>}
      {s && <dl className="checked-what">
        <div><dt>{phrasing("Hard rules", "硬规则")}</dt><dd>{s.rules_failed
          ? phrasing(`${s.rules} checked automatically · ${s.rules_failed} failed`, `自动检查了 ${s.rules} 条 · ${s.rules_failed} 条没过`)
          : phrasing(`${s.rules} checked automatically · all fine`, `自动检查了 ${s.rules} 条 · 都没问题`)}</dd></div>
        <div><dt>{phrasing("Tone and judgment", "语气和分寸")}</dt><dd>{s.judged > 0
          ? <>{s.judgment_failed ? phrasing(`${s.judged} checked · ${s.judgment_failed} not right · `, `检查了 ${s.judged} 条 · ${s.judgment_failed} 条有问题 · `) : phrasing(`${s.judged} checked · all fine · `, `检查了 ${s.judged} 条 · 都没问题 · `)}<JudgedBy value={report.judged_by} /></>
          : why === "skipped_blocked" ? phrasing(`${s.judgment} not checked: the message already can't go out`, `${s.judgment} 条没检查：已经不能发了`)
          : judging ? phrasing(`${s.judgment} being judged; this updates when the answer comes back.`, `${s.judgment} 条正在判断，回来后这里会更新。`)
          : why === "judge_timeout" ? phrasing(`${s.judgment} not judged: the judge did not answer in time. The agent will have a subagent judge them.`, `${s.judgment} 条没判断：判断器没有按时回来。agent 会起一个 subagent 来判断。`)
          : why === "judge_key_missing" || why === "judge_failed" || why === "judge_bad_answer" ? <>{phrasing(`${s.judgment} not judged: ${report.judge_error?.message}. `, `${s.judgment} 条没判断：${report.judge_error?.message}。`)}<a href="#settings" className="directory-link">{phrasing("Check the settings", "看看设置")}</a></>
          : <>{phrasing(`${s.judgment} not checked: no checking model yet. `, `${s.judgment} 条没检查：还没配检查模型。`)}<a href="#settings" className="directory-link">{phrasing("Set one up", "去设置")}</a></>}</dd></div>
      </dl>}
    </div>}
  </section>
}

export function useJudge() {
  return useQuery({ queryKey: ["judge"], queryFn: ({ signal }) => api<JudgeSettings>("judge", signal) })
}

/** Settings: the judge, one of three kinds, each with only its own fields. */
export function JudgeSettingsLive() {
  const { phrasing, chinese } = useStrings()
  const judge = useJudge()
  const refresh = useRefresh()
  const [form, setForm] = useState<{ type: string; provider: string; model: string; base_url: string; key_env: string; command: string; timeout: string }>()
  const [test, setTest] = useState<{ ok: boolean; judged_by: string; latency_ms: number; error?: { message: string } }>()
  const [error, setError] = useState<unknown>()
  const current = judge.data
  useEffect(() => {
    if (current && !form) setForm({ type: current.type || "llm", provider: current.provider || "anthropic", model: current.model ?? "", base_url: current.base_url ?? "",
      key_env: current.key_env ?? "", command: (current.command ?? []).join(" "), timeout: String(current.timeout_seconds ?? 8) })
  }, [current, form])
  if (!form) return <section className="panel"><h3>{phrasing("Checking model", "检查模型")}</h3>{judge.error != null && <div className="plain-row"><ErrorNotice error={judge.error} /></div>}</section>
  const set = (patch: Partial<typeof form>) => setForm({ ...form, ...patch })
  const save = async () => {
    setError(undefined); setTest(undefined)
    const body = form.type === "command"
      ? { type: "command", command: form.command.trim().split(/\s+/).filter(Boolean), timeout_seconds: Number(form.timeout) || 8 }
      : { type: form.type, ...(form.type === "llm" && { provider: form.provider }), model: form.model.trim(), key_env: form.key_env.trim(),
        ...(form.base_url.trim() && { base_url: form.base_url.trim() }), timeout_seconds: Number(form.timeout) || 8 }
    try {
      await write("judge", "PUT", body); await refresh()
      setTest(await api(`judge/test?lang=${chinese ? "zh" : "en"}`, undefined, {}))
    } catch (e) { setError(e) }
  }
  const kinds: [string, [string, string], [string, string]][] = [
    ["llm", ["Language model", "普通大模型"], ["Anthropic or any OpenAI-compatible API. a2h writes the prompt and asks for JSON.", "Anthropic，或任何 OpenAI 兼容的接口。a2h 自己组织提示词，要求返回 JSON。"]],
    ["decision", ["Decision model", "decision 模型"], ["A decision model such as Jev gets each question with the possible answers and picks one, with a reason.", "像 Jev 这样的决策模型：把每个问题和候选答案交给它，它选一个并给出理由。"]],
    ["command", ["Your own command", "外部命令"], ["Any program: it reads the questions as JSON on stdin and writes the answers as JSON on stdout.", "任何程序：从标准输入读 JSON 格式的问题，把答案以 JSON 写到标准输出。"]],
  ]
  const field = (label: string, input: ReactNode, hint?: string) => <label className="edit-field"><span>{label}</span><span className="field-stack">{input}{hint && <small className="muted">{hint}</small>}</span></label>
  return <section className="panel" aria-labelledby="judge"><h3 id="judge">{phrasing("Checking model", "检查模型")}
    <span className={`status-chip ${current?.configured ? "sent" : "waiting"} ml-auto`}>{current?.configured ? <JudgedBy value={current.judged_by} /> : phrasing("Not set up", "还没配")}</span></h3>
    <p className="plain-row muted">{phrasing("Something other than the writer reads each message for tone and judgment. Without one, the agent has a subagent judge; a2h never waits for it and never says “Good to send” before it has.",
      "让写消息之外的另一方，来检查每条消息的语气和分寸。不配的话，由 agent 另起一个 subagent 来判断；a2h 不会等它，判断回来之前也不会说「能发」。")}</p>
    <div className="plain-row"><div className="segments" role="group" aria-label={phrasing("Kind of judge", "判断器类型")}>
      {kinds.map(([id, label]) => <Button key={id} aria-pressed={form.type === id} onClick={() => set({ type: id })}>{phrasing(...label)}</Button>)}</div></div>
    <div className="plain-row settings-form">
      <p className="field-hint muted">{phrasing(...kinds.find(([id]) => id === form.type)![2])}</p>
      {form.type === "llm" && field(phrasing("Service", "服务"), <select aria-label={phrasing("Service", "服务")} value={form.provider} onChange={(e) => set({ provider: e.target.value })}><option value="anthropic">Anthropic</option><option value="openai">{phrasing("OpenAI-compatible", "OpenAI 兼容")}</option></select>)}
      {form.type !== "command" && <>
        {field(phrasing("Model", "模型"), <input value={form.model} onChange={(e) => set({ model: e.target.value })} placeholder={form.type === "decision" ? "jev-1" : "claude-haiku-4-5"} />)}
        {field(phrasing("Key from", "密钥来自"), <input className="mono" value={form.key_env} onChange={(e) => set({ key_env: e.target.value })} placeholder="ANTHROPIC_API_KEY" />,
          current?.configured && current.key_env === form.key_env ? (current.key_present ? phrasing("Set in a2h's environment", "a2h 的环境里有这个变量") : phrasing("Not set where a2h runs", "a2h 运行的环境里没有这个变量")) : undefined)}
        {(form.type === "decision" || form.provider === "openai") && field(phrasing("Address", "接口地址"), <input value={form.base_url} onChange={(e) => set({ base_url: e.target.value })} placeholder="https://api.example.com/v1" />)}
      </>}
      {form.type === "command" && field(phrasing("Command", "命令"), <input className="mono" value={form.command} onChange={(e) => set({ command: e.target.value })} placeholder="/usr/local/bin/my-judge --json" />)}
      {field(phrasing("Give up after", "超时"), <input className="short-input" inputMode="numeric" value={form.timeout} onChange={(e) => set({ timeout: e.target.value })} />,
        phrasing("Seconds. After that the message shows “tone not judged yet” and the agent falls back to a subagent; nothing retries.", "单位是秒。超时后显示「语气还没判断」，由 agent 改用 subagent；不重试。"))}
      <p className="field-hint muted">{phrasing("Only the name of an environment variable is stored, never the key. Only the message, the questions and how you relate to the recipient are sent.",
        "只保存环境变量的名字，不保存密钥。发出去的只有消息正文、要判断的问题，以及你和收件人的关系。")}</p>
      <div className="flex flex-wrap items-center gap-2"><Button className="primary" onClick={() => void save()}>{phrasing("Save and try once", "保存并试一次")}</Button>
        {current?.configured && <Button onClick={() => { setError(undefined); setTest(undefined); write("judge", "DELETE").then(() => { setForm(undefined); return refresh() }, setError) }}>{phrasing("Turn off", "关掉")}</Button>}
        {test && <span className={`status-chip ${test.ok ? "sent" : "blocked"}`} role="status">{test.ok ? phrasing(`Works · ${test.latency_ms} ms`, `能用 · ${test.latency_ms} 毫秒`) : test.error?.message ?? phrasing("Did not work", "没成功")}</span>}</div>
      {error != null && <ErrorNotice error={error} />}
    </div>
  </section>
}

type MessageSummary = { id: string; created_at: string; to: string[]; platform: string; scenario: string; method: string; status: string; flags: MessageFlag[]; identity?: string }
type MessageDetail = MessageSummary & { text: string | null; check_id?: string; verdict?: Report["verdict"]; judged_by?: string
  approved_by?: string; approved_at?: string; approval_id?: string; approval_edited?: boolean }
const flagNames: Record<MessageFlag, [string, string]> = {
  approval_missing: ["Sent without your check", "没经你过目就发了"], unchecked: ["Sent without a check", "没检查就发了"], text_changed_after_check: ["Changed after the check", "检查后又改过"],
}

function useNames() {
  const contacts = useContacts(), groups = useGroups()
  return (id: string) => contacts.data?.find((c) => c.id === id)?.name ?? groups.data?.find((g) => g.id === id)?.name ?? id
}

/** To do: what needs the user, from setup and the message log. */
export function InboxLive({ go }: { go: (hash: string) => void }) {
  const { phrasing, locale } = useStrings()
  const name = useNames()
  const setup = useSetup()
  const messages = useQuery({ queryKey: ["messages?limit=200"], queryFn: ({ signal }) => api<MessageSummary[]>("messages?limit=200", signal) })
  const approvals = usePendingApprovals()
  const when = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
  const list = messages.data ?? []
  const people = setup.data && !setup.data.done ? setup.data.progress.guessed + setup.data.progress.pending : 0
  const groups: { key: string; title: [string, string]; icon: ReactNode; items: { id: string; title: string; detail: string; hash: string }[] }[] = [
    { key: "setup", title: ["People to confirm", "待确认的人"], icon: <Users size={16} />, items: people ? [{ id: "setup", title: phrasing(`${people} people from setup to confirm`, `导入的 ${people} 个人待确认`),
      detail: phrasing("Relationship and familiarity were guessed", "关系和熟悉程度是推测的"), hash: "people" }] : [] },
    ...(["approval_missing", "unchecked", "text_changed_after_check"] as const).map((flag) => ({
      key: flag, title: flagNames[flag], icon: flag === "approval_missing" ? <Eye size={16} /> : flag === "unchecked" ? <CircleAlert size={16} /> : <ShieldAlert size={16} />,
      items: list.filter((m) => m.flags.includes(flag)).map((m) => ({ id: m.id, title: phrasing(`To ${m.to.map(name).join(", ")}`, `给${m.to.map(name).join("、")}`), detail: when.format(new Date(m.created_at)), hash: `messages/${m.id}` })),
    })),
  ]
  const empty = groups.every((g) => !g.items.length) && approvals.isSuccess && !approvals.data.length
  return <div className="proto-page inbox-page">
    <ApprovalsLive />
    <div className="inbox-grid">
    {messages.error != null && <ErrorNotice error={messages.error} />}
    {empty && messages.isSuccess && <p className="inbox-empty muted">{phrasing("Nothing needs you right now.", "现在没有要你处理的事。")}</p>}
    {groups.filter((g) => g.items.length).map((g) => <section className={`panel inbox-card ${g.key}`} key={g.key} aria-labelledby={`inbox-${g.key}`}>
      <h3 id={`inbox-${g.key}`}>{g.icon}{phrasing(...g.title)}<span className="nav-count">{g.items.length}</span></h3>
      <ul>{g.items.slice(0, 6).map((item) => <li key={item.id} className="inbox-row">
        <div><b>{item.title}</b><small>{item.detail}</small></div>
        <Button className="subtle" aria-label={`${phrasing("Open", "去看看")} ${item.title}`} onClick={() => go(item.hash)}>{phrasing("Open", "去看看")}<ArrowRight size={13} /></Button>
      </li>)}</ul>
    </section>)}
    </div>
  </div>
}

/** Messages: the log, filtered, with the linked check and who judged it. */
export function MessagesLive({ current, onSelect, platforms }: { current: string; onSelect: (id: string) => void; platforms: Platform[] }) {
  const { phrasing, locale } = useStrings()
  const name = useNames()
  const [filter, setFilter] = useState({ flag: "", identity: "" })
  const q = new URLSearchParams({ limit: "200", ...(filter.flag && { flag: filter.flag }), ...(filter.identity && { identity: filter.identity }) })
  const list = useQuery({ queryKey: [`messages?${q}`], queryFn: ({ signal }) => api<MessageSummary[]>(`messages?${q}`, signal) })
  const active = list.data?.find((m) => m.id === current) ?? list.data?.[0]
  const detail = useQuery({ queryKey: [`messages/${active?.id}`], queryFn: ({ signal }) => api<MessageDetail>(`messages/${encodeURIComponent(active!.id)}`, signal), enabled: !!active })
  const when = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "short", timeStyle: "short" }), [locale])
  const statuses: Record<string, [string, string]> = { sent: ["Sent", "已发"], failed: ["Failed", "没发出去"], cancelled: ["Cancelled", "取消了"], scheduled: ["Scheduled", "定时发"] }
  const verdicts: Record<string, [string, string]> = { ok: ["Good to send", "能发"], revise: ["Revise first", "改一下再发"], blocked: ["Don't send", "不能发"], unjudged: ["Hard rules fine, tone not checked", "硬规则没问题，语气没检查"] }
  const platformName = (id: string) => platforms.find((p) => p.id === id)?.name ?? id
  const d = detail.data
  return <div className="proto-page messages-page">
    <div className="record-filters" role="group" aria-label={phrasing("Filter messages", "筛选消息")}>
      {[["", phrasing("All", "全部")], ...(Object.keys(flagNames) as MessageFlag[]).map((f) => [f, phrasing(...flagNames[f])])].map(([id, label]) =>
        <Button key={id} className="filter-button" aria-pressed={filter.flag === id} onClick={() => setFilter({ ...filter, flag: id })}>{label}</Button>)}
      <span className="filter-gap" />
      {[["", phrasing("Any signature", "任何署名")], ["agent", phrasing("Signed as the agent", "署名 agent")], ["ghostwritten", phrasing("Sent as you", "代你发")]].map(([id, label]) =>
        <Button key={id} className="filter-button" aria-pressed={filter.identity === id} onClick={() => setFilter({ ...filter, identity: id })}>{label}</Button>)}
    </div>
    {list.error != null && <ErrorNotice error={list.error} />}
    {list.isSuccess && !list.data.length && <p className="muted">{filter.flag || filter.identity ? phrasing("No messages match.", "没有符合的消息。")
      : phrasing("Nothing logged yet. Agents log what they send with a2h message log add.", "还没有记录。agent 发出消息后会用 a2h message log add 记下来。")}</p>}
    {!!list.data?.length && <div className="records-layout">
      <ol className="message-list" aria-label={phrasing("Messages", "消息")}>{list.data.map((m) => <li key={m.id}><button type="button" className="record-row" aria-current={m.id === active?.id} onClick={() => onSelect(m.id)}>
        <span className="record-summary"><b>{m.to.map(name).join(phrasing(", ", "、"))}</b>
          <span className="record-meta"><time dateTime={m.created_at}>{when.format(new Date(m.created_at))}</time>{[m.platform && platformName(m.platform)].filter(Boolean).map((x) => " · " + x).join("")}</span>
          {(m.identity === "as_user" || m.identity === "as_user_direct") && <span className="record-flags"><span className="status-chip ghost-chip">{m.identity === "as_user_direct" ? phrasing("Sent as you, no review", "代你发 · 不审核") : phrasing("Sent as you", "代你发")}</span></span>}
          {m.flags.length > 0 && <span className="record-flags">{m.flags.map((f) => <span className="status-chip blocked" key={f}>{phrasing(...flagNames[f])}</span>)}</span>}</span>
        <span className={`status-chip ${m.status === "sent" ? "sent" : m.status === "failed" ? "blocked" : ""}`}>{phrasing(...(statuses[m.status] ?? [m.status, m.status]))}</span>
      </button></li>)}</ol>
      {d && <section className="record-details" aria-label={phrasing("Message", "消息")}>
        <div className="record-detail-heading"><h2>{d.to.map(name).join(phrasing(", ", "、"))}</h2><span className="muted">{when.format(new Date(d.created_at))}</span></div>
        <pre className="panel record-text">{d.text ?? phrasing("Only a fingerprint of the text was kept.", "只留了文本的指纹，没有保存原文。")}</pre>
        <dl className="panel record-check">
          <div><dt>{phrasing("Signed", "署名")}</dt><dd>{d.identity === "as_user" ? phrasing("As you; important ones came to you first", "代你发，重要的先给你看") : d.identity === "as_user_direct" ? phrasing("As you, without review", "代你发，不用审核") : phrasing("As the agent", "署名 agent")}</dd></div>
          <div><dt>{phrasing("Checked", "检查结果")}</dt><dd>{d.verdict ? phrasing(...(verdicts[d.verdict] ?? [d.verdict, d.verdict])) : phrasing("Not checked", "没检查")}</dd></div>
          {d.check_id && <div><dt>{phrasing("Tone checked by", "语气由谁检查")}</dt><dd><JudgedBy value={d.judged_by || "none"} /></dd></div>}
          {d.approved_by && <div><dt>{phrasing("Approved", "审批")}</dt><dd>{[d.approved_by === "user" ? phrasing("By you", "你通过的") : phrasing(`By ${d.approved_by}`, `${d.approved_by} 通过的`),
            d.approved_at && when.format(new Date(d.approved_at)), d.approval_edited ? phrasing("you edited the text", "你改过正文") : ""].filter(Boolean).join(" · ")}</dd></div>}
        </dl>
      </section>}
    </div>}
  </div>
}
