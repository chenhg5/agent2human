// What to keep in mind, try a message, the checking model, to do and messages,
// on the real API (docs/api.md: guide, draft check, judge, messages, setup).
import { useEffect, useRef, useState, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, CircleAlert, CircleCheck, CircleX, Eye } from "lucide-react"
import { api, type IdentityOverride, type MessageFlag } from "../api"
import { useStrings } from "../strings"
import { Button, ContextSelect } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useContacts, useGroups, useRefresh, write, type Source } from "./live"
import { filledSlots, FormatPreview, SlotInputs, type FormatDef } from "./formats"
import { modeWord, OverrideNote } from "../components/override"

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
  identity_override?: IdentityOverride
}
export type JudgeSettings = { configured: boolean; type: string; provider?: string; model?: string; base_url?: string; key_env?: string; command?: string[]; timeout_seconds?: number; pass_above?: number; fail_below?: number; key_present: boolean; judged_by?: string; types: string[] }

const layerNames: Record<string, [string, string]> = {
  global: ["Anywhere", "任何场合"], audience: ["Audience", "对象"], pack: ["Rule pack", "规矩包"], role: ["Role", "角色"], tag: ["Tag", "标签"], group: ["Chat", "群"], contact: ["Only for them", "只对 TA"],
  locale: ["Language", "语言"], familiarity: ["Familiarity", "熟悉程度"], group_kind: ["Kind of chat", "群的类型"], merged: ["Combined", "合并"], scenario: ["Removed scenario", "已去掉的场景"], channel: ["Platform", "平台"], platform: ["Platform", "平台"],
}

/** Who judged tone, from judged_by: model:<id>, decision:<id>, decision:typesafe/<model>, command:<name>, subagent,
 * agent_self or none; a partly judged check that a subagent finished joins two with "+". */
export function JudgedBy({ value }: { value?: string }) {
  const { phrasing } = useStrings()
  const parts = (value || "none").split("+")
  const one = (part: string, reviewer: boolean) => {
    const [kind, name = ""] = part.split(/:(.*)/s)
    const typesafe = kind === "decision" && name.startsWith("typesafe/")
    const labels: Record<string, [string, string]> = {
      model: [`Model · ${name}`, `模型 · ${name}`], decision: typesafe ? [`Jev · ${name.slice(9)}`, `Jev · ${name.slice(9)}`] : [`Decision model · ${name}`, `决策模型 · ${name}`],
      command: [`Command · ${name}`, `外部命令 · ${name}`],
      subagent: reviewer ? ["reviewed by a subagent", "subagent 复核"] : ["A subagent", "subagent"], agent_self: ["The agent itself", "agent 自己"], agent: ["The agent itself", "agent 自己"], none: ["Not checked", "没检查"],
    }
    return phrasing(...(labels[kind] ?? [part, part]))
  }
  const [kind] = parts[0].split(":")
  const notes: Record<string, [string, string]> = {
    agent_self: ["Judged in the same context that wrote the message: weaker than a separate judge", "在写这条消息的同一个上下文里判断的，可信度比独立判断弱"],
    agent: ["Judged in the same context that wrote the message: weaker than a separate judge", "在写这条消息的同一个上下文里判断的，可信度比独立判断弱"],
    subagent: ["A separate agent judged it, not the one that wrote it", "由另起的 agent 判断，不是写消息的那个"],
  }
  const title = parts.length > 1 ? phrasing(`${one(parts[0], false)} judged what it was sure of; a subagent judged the rest`, `${one(parts[0], false)} 判了有把握的几条，其余由 subagent 复核`)
    : notes[kind] ? phrasing(...notes[kind]) : undefined
  const css = kind === "agent" ? "agent_self" : kind === "model" ? "model" : kind
  return <span className={`judged-by ${css}`} title={title}>{parts.map((p, i) => one(p, i > 0)).join(" + ")}</span>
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
      {failed.map((c) => <li key={c.rule_id}>{c.type === "format_slots" || c.type === "card_valid"
          // a format's problems name the part: "Format: Title"
          ? <b>{checkName(c.type)}{(c.evidence ?? []).some((e) => e.snippet) && phrasing(": ", "：")}{(c.evidence ?? []).filter((e) => e.snippet).map((e) => e.snippet).join(phrasing(", ", "、"))}</b>
          : <><b>{checkName(c.type)}</b>{c.evidence?.filter((e) => e.snippet).map((e, i) => <q key={i}>{e.snippet}</q>)}</>}
        {c.evidence?.filter((e) => e.note).map((e, i) => <p className="evidence-note muted" key={i}>{e.note}</p>)}
        {c.suggestion && <div className="suggestion"><ArrowRight size={14} /><span>{c.suggestion}</span></div>}</li>)}
      {judgeFailed.map((j) => <li key={j.rule_id}><b>{j.text ?? j.question}</b>{j.answer?.quote && <q>{j.answer.quote}</q>}
        {j.answer?.reason && <div className="suggestion"><ArrowRight size={14} /><span>{j.answer.reason}</span></div>}</li>)}
    </ul>
  </>
}

/** Try a message: hard rules answer at once; the judge's answer replaces it when it comes back. */
type TryBrief = { format: { identity: string; footer: string; template?: FormatDef | null; template_note?: string } }

export function TryMessageLive({ to, name, judge, ghost = "agent" }: { to: string; name: string; judge?: JudgeSettings; ghost?: "agent" | "as_user" | "as_user_direct" }) {
  const { phrasing } = useStrings()
  // How this one message is signed: their setting, or the other way for this message only
  // (never "without review": that can only be set on the person or chat).
  const [sign, setSign] = useState<"" | "agent" | "as_user">("")
  const other = ghost === "agent" ? "as_user" : "agent"
  const briefPath = `brief?to=${encodeURIComponent(to)}${sign ? `&identity=${sign}` : ""}`
  const brief = useQuery<TryBrief>({ queryKey: [briefPath], placeholderData: (prev) => prev, queryFn: ({ signal }) => api<TryBrief>(briefPath, signal) })
  const mode = (sign || ghost) as string
  // With a message format in effect (signed by the agent), the message is written part by part (slots).
  const fmt = brief.data?.format.template ?? undefined
  const footer = brief.data?.format.footer ?? ""
  const [slots, setSlots] = useState<Record<string, unknown>>({})
  const filled = filledSlots(slots)
  const slotKey = fmt ? JSON.stringify(filled) : ""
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
    if (fmt ? !Object.keys(filled).length : !text.trim()) { setHard(undefined); return }
    const timer = setTimeout(async () => {
      const body = { to: [to], ...(sign && { identity: sign }), draft: fmt ? { slots: filled } : { text } }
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
  }, [text, slotKey, fmt?.id, to, sign, judge?.configured])
  const report = full ?? hard
  const titles: Record<Report["verdict"], [string, string]> = {
    ok: ["Good to send", "能发"], revise: ["Revise first", "改一下再发"], blocked: ["Don't send", "不能发"],
    unjudged: judging ? ["Hard rules are fine; tone not judged yet", "硬规则没问题，语气还没判断"]
      : report && report.summary.judged > 0 ? ["Hard rules are fine; some tone items wait for review", "硬规则没问题，有几条语气等复核"]
      : ["Hard rules are fine; tone not checked", "硬规则没问题，语气没检查"],
  }
  const icons = { ok: <CircleCheck />, revise: <CircleAlert />, blocked: <CircleX />, unjudged: <CircleAlert /> }
  const why = report?.judge_error?.code
  const s = report?.summary
  return <section className="panel try-message" aria-labelledby="try-message">
    <h3 id="try-message">{phrasing("Try a message", "试写一条")}<span className="muted">{phrasing(`to ${name}`, `给${name}`)}</span></h3>
    <div className="plain-row try-sign"><span className="try-sign-label">{phrasing("How this one is signed", "这条怎么署名")}</span>
      <div className="segments" role="radiogroup" aria-label={phrasing("How this one is signed", "这条怎么署名")}>
        <button type="button" role="radio" className="btn" aria-checked={!sign} onClick={() => setSign("")}>
          {phrasing(`Their setting: ${modeWord(phrasing, ghost)}`, `按 TA 的设置：${modeWord(phrasing, ghost)}`)}</button>
        <button type="button" role="radio" className="btn" aria-checked={sign === other} onClick={() => setSign(other)}>
          {phrasing(`This one only: ${modeWord(phrasing, other)}`, `只这一条：${modeWord(phrasing, other)}`)}</button>
      </div>
      {sign && <small className="muted">{other === "as_user" ? phrasing("Written the way you write to them, no footer, plain text; no message format.", "用你的口吻写，不带署名，只出纯文本，不用消息格式。")
        : phrasing("Signed by the agent, with its footer; a message format and cards can be used.", "由 agent 署名，带署名尾巴，可以用消息格式和卡片。")}</small>}
    </div>
    {mode !== "agent" && <p className="plain-row ghost-note">{mode === "as_user_direct"
      ? phrasing("Sent as you, without your review: it is also checked for whether it reads like you and for agent-style writing.", "代你发，不经你过目：还会检查读起来像不像你本人，以及有没有 agent 腔。")
      : phrasing("Sent as you: it is also checked for whether it reads like you and for agent-style writing.", "代你发：还会检查读起来像不像你本人，以及有没有 agent 腔。")}</p>}
    {brief.data?.format.template_note && <p className="plain-row muted format-note">{brief.data.format.template_note}</p>}
    {fmt ? <div className="plain-row try-slots">
      <p className="muted format-note">{phrasing(`Messages to ${name} use the ${fmt.name} format: fill in its parts.`, `给${name}的消息用「${fmt.name}」格式，按格子写。`)}
        <a className="directory-link" href={`#rules/format:${fmt.id}`}>{phrasing("See the format", "看这个格式")}</a></p>
      <SlotInputs format={fmt} values={slots} onChange={setSlots} problems={slotProblems(report)} />
    </div> : <div className="plain-row"><textarea aria-label={phrasing("Your message", "要发的话")} rows={3} value={text}
      placeholder={phrasing("Paste or write a message to see whether it can go out.", "贴一段话，看能不能发。")} onChange={(e) => setText(e.target.value)} /></div>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    {report && (fmt ? Object.keys(filled).length > 0 : text.trim()) && <div className="plain-row try-result">
      <div className={`try-verdict ${report.verdict}`} role="status"><span className="verdict-icon">{icons[report.verdict]}</span><b>{phrasing(...titles[report.verdict])}</b></div>
      <Findings text={report.text} checks={report.checks} judge={report.judge} />
      {report.gate.approval === "required" && <p className="notice approval-note"><Eye size={15} /><span><b>{phrasing("You check it first", "要你先过目")}</b> · {report.gate.reasons.map((r) => r.text).join(phrasing("; ", "；"))}</span></p>}
      {report.identity_override && <p className="plain-row-inner"><OverrideNote override={report.identity_override} /></p>}
      {s && mode !== "agent" && <dl className="checked-what voice-checks">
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
        <div><dt>{phrasing("Tone and judgment", "语气和分寸")}</dt><dd>{s.judged > 0 && s.judged < s.judgment
          ? <><JudgedBy value={report.judged_by} />{phrasing(` judged ${s.judged}${s.judgment_failed ? ` (${s.judgment_failed} not right)` : ""} · ${s.judgment - s.judged} waiting for a subagent to review`,
            ` 判了 ${s.judged} 条${s.judgment_failed ? `（${s.judgment_failed} 条有问题）` : ""} · ${s.judgment - s.judged} 条等 subagent 复核`)}</>
          : s.judged > 0
          ? <>{s.judgment_failed ? phrasing(`${s.judged} checked · ${s.judgment_failed} not right · `, `检查了 ${s.judged} 条 · ${s.judgment_failed} 条有问题 · `) : phrasing(`${s.judged} checked · all fine · `, `检查了 ${s.judged} 条 · 都没问题 · `)}<JudgedBy value={report.judged_by} /></>
          : why === "skipped_blocked" ? phrasing(`${s.judgment} not checked: the message already can't go out`, `${s.judgment} 条没检查：已经不能发了`)
          : judging ? phrasing(`${s.judgment} being judged; this updates when the answer comes back.`, `${s.judgment} 条正在判断，回来后这里会更新。`)
          : why === "judge_timeout" ? phrasing(`${s.judgment} not judged: the judge did not answer in time. The agent will have a subagent judge them.`, `${s.judgment} 条没判断：判断器没有按时回来。agent 会起一个 subagent 来判断。`)
          : why === "judge_key_missing" || why === "judge_failed" || why === "judge_bad_answer" ? <>{phrasing(`${s.judgment} not judged: ${report.judge_error?.message}. `, `${s.judgment} 条没判断：${report.judge_error?.message}。`)}<a href="#settings" className="directory-link">{phrasing("Check the settings", "看看设置")}</a></>
          : <>{phrasing(`${s.judgment} not checked: no checking model yet. `, `${s.judgment} 条没检查：还没配检查模型。`)}<a href="#settings" className="directory-link">{phrasing("Set one up", "去设置")}</a></>}</dd></div>
      </dl>}
      {s && s.judged > 0 && <JudgeBreakdown items={report.judge} judgedBy={report.judged_by} open={s.judged < s.judgment} />}
      {fmt ? <FormatPreview id={fmt.id} slots={slots} title={<b>{phrasing("How it will look", "发出去的样子")}</b>} />
        : <section className="sent-look" aria-label={phrasing("How it will look", "发出去的样子")}><b>{phrasing("How it will look", "发出去的样子")}</b>
          <div className="sent-look-body"><p>{report.text}</p>
            {footer ? <p className="sent-footer">{footer}</p> : <small className="muted">{phrasing("In your voice: no footer.", "用你的口吻：不带署名。")}</small>}</div></section>}
    </div>}
  </section>
}

/** Item by item: what the judge decided and what it left for a subagent to review. */
function JudgeBreakdown({ items, judgedBy, open }: { items: JudgeItem[]; judgedBy: string; open: boolean }) {
  const { phrasing } = useStrings()
  const waiting = items.filter((j) => j.status === "not_judged").length
  // what still needs someone first, then what failed, then what passed
  const rank = (j: JudgeItem) => j.status === "not_judged" ? 0 : j.status === "fail" ? 1 : 2
  const tag = (j: JudgeItem): [string, [string, string]] => j.status === "pass" ? ["pass", ["Passes", "通过"]] : j.status === "fail" ? ["fail", ["Not right", "不行"]]
    : j.answer ? ["review", ["To review", "等复核"]] : ["review", ["Not judged", "没判断"]]
  return <details className="judge-breakdown" open={open}>
    <summary>{phrasing("Item by item", "逐条看")} · <JudgedBy value={judgedBy} />{waiting > 0 && <span className="muted">{phrasing(` · ${waiting} waiting for review`, ` · ${waiting} 条等复核`)}</span>}</summary>
    <ul>{[...items].sort((a, b) => rank(a) - rank(b)).map((j) => { const [css, label] = tag(j)
      return <li key={j.rule_id} className={css}><span className={`judge-tag ${css}`}>{phrasing(...label)}</span>
        <span className="min-w-0"><b>{j.text ?? j.question}</b>{j.answer?.reason && <small>{j.answer.reason}</small>}</span></li> })}</ul>
  </details>
}

export function useJudge() {
  return useQuery({ queryKey: ["judge"], queryFn: ({ signal }) => api<JudgeSettings>("judge", signal) })
}

const TYPESAFE = { model: "jev-1.14.0", base_url: "https://api.typesafe.ai", key_env: "TYPESAFE_API_KEY", pass_above: 0.65, fail_below: 0.05 }

/** TypeSafe's two thresholds on p (how sure Jev is that the draft meets a rule), as a scale with three zones. */
function Thresholds({ pass, fail, onChange }: { pass: number; fail: number; onChange: (pass: number, fail: number) => void }) {
  const { phrasing } = useStrings()
  const pct = (x: number) => `${x * 100}%`
  const round = (x: number) => Math.round(x * 100) / 100
  return <div className="edit-field thresholds"><span>{phrasing("When Jev decides", "Jev 什么时候自己判")}</span><span className="field-stack">
    <div className="threshold-scale" aria-hidden="true">
      <span className="zone fail" style={{ width: pct(fail) }} />
      <span className="zone review" style={{ left: pct(fail), width: pct(pass - fail) }} />
      <span className="zone pass" style={{ left: pct(pass), width: pct(1 - pass) }} />
    </div>
    <div className="threshold-legend" aria-hidden="true">
      <span><i className="fail" />{phrasing(`Not OK: p ≤ ${fail.toFixed(2)}`, `判不行：p ≤ ${fail.toFixed(2)}`)}</span>
      <span><i className="review" />{phrasing("In between: a subagent reviews", "中间：交给 subagent 复核")}</span>
      <span><i className="pass" />{phrasing(`Passes: p ≥ ${pass.toFixed(2)}`, `通过：p ≥ ${pass.toFixed(2)}`)}</span>
    </div>
    <label className="threshold-row"><span>{phrasing("How sure before it passes", "多有把握才算通过")}</span>
      <input type="range" min={0.01} max={1} step={0.01} value={pass} onChange={(e) => onChange(Math.max(round(Number(e.target.value)), round(fail + 0.01)), fail)} />
      <span className="threshold-value" aria-hidden="true">{pass.toFixed(2)}</span></label>
    <label className="threshold-row"><span>{phrasing("How sure before it says no", "多有把握才判不行")}</span>
      <input type="range" min={0} max={0.99} step={0.01} value={fail} onChange={(e) => onChange(pass, Math.min(round(Number(e.target.value)), round(pass - 0.01)))} />
      <span className="threshold-value" aria-hidden="true">{fail.toFixed(2)}</span></label>
    <small className="muted">{phrasing("p is how likely Jev thinks the message meets the rule. Defaults 0.65 and 0.05: Jev rejects only what it is very sure of, so it rarely raises a false alarm; raise the second to let it decide more by itself.",
      "p 是 Jev 认为消息符合这条规矩的可能性。默认 0.65 和 0.05：只有非常确定的才直接判不行，很少误报；把第二个调高，Jev 会自己判得更多，误报也会多一些。")}
      {(pass !== TYPESAFE.pass_above || fail !== TYPESAFE.fail_below) && <> <button type="button" className="link-button" onClick={() => onChange(TYPESAFE.pass_above, TYPESAFE.fail_below)}>{phrasing("Back to the defaults", "恢复默认")}</button></>}</small>
  </span></div>
}

/** Settings: the judge, one of three kinds, each with only its own fields. */
export function JudgeSettingsLive() {
  const { phrasing, chinese } = useStrings()
  const judge = useJudge()
  const refresh = useRefresh()
  const [form, setForm] = useState<{ type: string; provider: string; decider: string; model: string; base_url: string; key_env: string; command: string; timeout: string; pass_above: number; fail_below: number }>()
  const [trying, setTrying] = useState(false)
  const [test, setTest] = useState<{ ok: boolean; judged_by: string; latency_ms: number; error?: { message: string } }>()
  const [error, setError] = useState<unknown>()
  const current = judge.data
  useEffect(() => {
    if (current && !form) setForm({ type: current.type || "llm", provider: current.type === "llm" && current.provider || "anthropic",
      decider: current.type === "decision" && current.provider || "generic", model: current.model ?? "", base_url: current.base_url ?? "",
      key_env: current.key_env ?? "", command: (current.command ?? []).join(" "), timeout: String(current.timeout_seconds ?? 8),
      pass_above: current.pass_above ?? TYPESAFE.pass_above, fail_below: current.fail_below ?? TYPESAFE.fail_below })
  }, [current, form])
  if (!form) return <section className="panel"><h3>{phrasing("Checking model", "检查模型")}</h3>{judge.error != null && <div className="plain-row"><ErrorNotice error={judge.error} /></div>}</section>
  const set = (patch: Partial<typeof form>) => setForm({ ...form, ...patch })
  const typesafe = form.type === "decision" && form.decider === "typesafe"
  // Switching to TypeSafe fills its defaults where the fields are empty or still hold the other provider's.
  const pickDecider = (decider: string) => decider === "typesafe"
    ? set({ decider, model: form.model && form.decider === "typesafe" ? form.model : TYPESAFE.model, base_url: form.base_url && form.decider === "typesafe" ? form.base_url : TYPESAFE.base_url,
      key_env: form.key_env || TYPESAFE.key_env })
    : set({ decider, ...(form.decider === "typesafe" && { model: "", base_url: "" }) })
  const tryNow = async () => {
    setError(undefined); setTest(undefined); setTrying(true)
    try { setTest(await api(`judge/test?lang=${chinese ? "zh" : "en"}`, undefined, {})) } catch (e) { setError(e) } finally { setTrying(false) }
  }
  const save = async () => {
    setError(undefined); setTest(undefined)
    const body = form.type === "command"
      ? { type: "command", command: form.command.trim().split(/\s+/).filter(Boolean), timeout_seconds: Number(form.timeout) || 8 }
      : { type: form.type, ...(form.type === "llm" && { provider: form.provider }), ...(form.type === "decision" && { provider: form.decider }),
        model: form.model.trim(), key_env: form.key_env.trim(),
        ...(form.base_url.trim() && { base_url: form.base_url.trim() }), timeout_seconds: Number(form.timeout) || 8,
        ...(typesafe && { pass_above: form.pass_above, fail_below: form.fail_below }) }
    try {
      await write("judge", "PUT", body); await refresh()
      setTest(await api(`judge/test?lang=${chinese ? "zh" : "en"}`, undefined, {}))
    } catch (e) { setError(e) }
  }
  const kinds: [string, [string, string], [string, string]][] = [
    ["llm", ["Language model", "普通大模型"], ["Anthropic or any OpenAI-compatible API. a2h writes the prompt and asks for JSON.", "Anthropic，或任何 OpenAI 兼容的接口。a2h 自己组织提示词，要求返回 JSON。"]],
    ["decision", ["Decision model", "决策模型"], ["A decision model such as Jev gets each question with the possible answers and picks one, with a reason.", "像 Jev 这样的决策模型：把每个问题和候选答案交给它，它选一个并给出理由。"]],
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
      {form.type === "decision" && <div className="edit-field"><span>{phrasing("Provider", "服务商")}</span><span className="field-stack">
        <span className="segments" role="group" aria-label={phrasing("Provider", "服务商")}>
          {([["generic", ["Generic protocol", "通用协议"]], ["typesafe", ["TypeSafe (Jev)", "TypeSafe（Jev）"]]] as [string, [string, string]][]).map(([id, label]) =>
            <Button key={id} aria-pressed={form.decider === id} onClick={() => pickDecider(id)}>{phrasing(...label)}</Button>)}</span>
        <small className="muted">{typesafe ? phrasing("TypeSafe's Jev answers each rule with how sure it is. Very sure ones are decided; the rest go to a subagent to review.", "TypeSafe 的 Jev 对每条规矩给出把握有多大：很有把握的直接判，其余交给 subagent 复核。")
          : phrasing("Any service that speaks a2h's decision protocol (docs/judge.md).", "任何支持 a2h 决策协议的服务（见 docs/judge.md）。")}</small></span></div>}
      {form.type === "llm" && field(phrasing("Service", "服务"), <select aria-label={phrasing("Service", "服务")} value={form.provider} onChange={(e) => set({ provider: e.target.value })}><option value="anthropic">Anthropic</option><option value="openai">{phrasing("OpenAI-compatible", "OpenAI 兼容")}</option></select>)}
      {form.type !== "command" && <>
        {field(phrasing("Model", "模型"), <input value={form.model} onChange={(e) => set({ model: e.target.value })} placeholder={typesafe ? TYPESAFE.model : form.type === "decision" ? "decider-1" : "claude-haiku-4-5"} />,
          typesafe ? phrasing("A fixed version: the thresholds below are tuned for it.", "固定版本：下面的阈值是按这个版本调的。") : undefined)}
        {field(phrasing("Key in variable", "key 所在的环境变量"), <input className="mono" value={form.key_env} onChange={(e) => set({ key_env: e.target.value })} placeholder={typesafe ? TYPESAFE.key_env : "ANTHROPIC_API_KEY"} />,
          [phrasing("Only the variable's name is stored, not the key itself.", "只填变量名，不保存 key 本身。"),
            current?.configured && current.key_env === form.key_env ? (current.key_present ? phrasing("It is set where a2h runs.", "a2h 运行的环境里有这个变量。") : phrasing("It is not set where a2h runs.", "a2h 运行的环境里没有这个变量。")) : ""].filter(Boolean).join(" "))}
        {(form.type === "decision" || form.provider === "openai") && field(phrasing("Address", "接口地址"), <input value={form.base_url} onChange={(e) => set({ base_url: e.target.value })} placeholder={typesafe ? TYPESAFE.base_url : "https://api.example.com/v1"} />)}
        {typesafe && <Thresholds pass={form.pass_above} fail={form.fail_below} onChange={(pass_above, fail_below) => set({ pass_above, fail_below })} />}
      </>}
      {form.type === "command" && field(phrasing("Command", "命令"), <input className="mono" value={form.command} onChange={(e) => set({ command: e.target.value })} placeholder="/usr/local/bin/my-judge --json" />)}
      {field(phrasing("Give up after", "超时"), <input className="short-input" inputMode="numeric" value={form.timeout} onChange={(e) => set({ timeout: e.target.value })} />,
        phrasing("Seconds. After that the message shows “tone not judged yet” and the agent falls back to a subagent; nothing retries.", "单位是秒。超时后显示「语气还没判断」，由 agent 改用 subagent；不重试。"))}
      <p className="field-hint muted">{phrasing("Only the name of an environment variable is stored, never the key. Only the message, the questions and how you relate to the recipient are sent.",
        "只保存环境变量的名字，不保存密钥。发出去的只有消息正文、要判断的问题，以及你和收件人的关系。")}</p>
      <div className="flex flex-wrap items-center gap-2"><Button className="primary" onClick={() => void save()}>{phrasing("Save and try once", "保存并试一次")}</Button>
        {current?.configured && <Button disabled={trying} onClick={() => void tryNow()}>{trying ? phrasing("Trying…", "正在试…") : phrasing("Try it", "试一下")}</Button>}
        {current?.configured && <Button onClick={() => { setError(undefined); setTest(undefined); write("judge", "DELETE").then(() => { setForm(undefined); return refresh() }, setError) }}>{phrasing("Turn off", "关掉")}</Button>}
        {test && <span className={`status-chip ${test.ok ? "sent" : "blocked"}`} role="status">{test.ok ? phrasing(`Works · ${test.latency_ms} ms`, `能用 · ${test.latency_ms} 毫秒`) : test.error?.message ?? phrasing("Did not work", "没成功")}</span>}</div>
      {error != null && <ErrorNotice error={error} />}
    </div>
  </section>
}

export type MessageSummary = { id: string; created_at: string; to: string[]; platform: string; scenario: string; method: string; status: string; flags: MessageFlag[]; identity?: string; identity_override?: IdentityOverride }
export type MessageDetail = MessageSummary & { text: string | null; check_id?: string; verdict?: Report["verdict"]; judged_by?: string
  approved_by?: string; approved_at?: string; approval_id?: string; approval_edited?: boolean; policy_version?: string; approval_via?: string; approval_said?: string }
export const flagNames: Record<MessageFlag, [string, string]> = {
  approval_missing: ["Sent without your check", "没经你过目就发了"], unchecked: ["Sent without a check", "没检查就发了"], text_changed_after_check: ["Changed after the check", "检查后又改过"],
}

export function useNames() {
  const contacts = useContacts(), groups = useGroups()
  return (id: string) => contacts.data?.find((c) => c.id === id)?.name ?? groups.data?.find((g) => g.id === id)?.name ?? id
}

/** Problems with the parts of a format, by slot id (evidence of the format_slots check). */
function slotProblems(report?: Report) {
  const out: Record<string, string> = {}
  for (const c of report?.checks ?? []) if (c.type === "format_slots" && !c.pass)
    for (const e of c.evidence ?? []) { const id = e.in?.replace(/^slots\./, ""); if (id && e.note) out[id] = out[id] ? `${out[id]}；${e.note}` : e.note }
  return out
}
