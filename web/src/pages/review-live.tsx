// Review levels, alignment evidence, post-send feedback and rule proposals.
import { useEffect, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, CircleAlert, Eye, ThumbsDown, ThumbsUp } from "lucide-react"
import { api } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useContacts, useRefresh, useRoles, write } from "./live"

export type ReviewLevel = "legacy" | "all" | "risky" | "sample" | "after"
export type ReviewCounts = {
  approvals: number; pending: number; unchanged: number; edited: number; rejected: number
  good: number; bad: number; unchanged_rate: number
}
export type ReviewSettings = {
  window_days: number; min_count: number; min_unchanged_percent: number
  max_rejected: number; sample_percent: number
}
export type ReviewChange = {
  scope: string; from: ReviewLevel; to: ReviewLevel; by: string; via: string
  reason: string; at: string; source?: string; counts: ReviewCounts
}
export type ReviewProposal = {
  id: string; scope: string; text: string; kind: string; source: string
  status: "proposed" | "confirmed"; at: string; rule_id?: string
}
type ReviewView = { settings: ReviewSettings; scopes: { scope: string; level: ReviewLevel; source: string; configured: boolean }[]; history: ReviewChange[] }
export type ReviewDigest = {
  suggestions: { scope: string; from: ReviewLevel; to: ReviewLevel; counts: ReviewCounts; window_days: number; distinct_contacts: number }[]
  tightened: ReviewChange[]
  after_send: { id: string; at: string; to: string[]; preview?: string }[]
}

const levels: ReviewLevel[] = ["all", "risky", "sample", "after"]

export function ReviewLevelName({ level }: { level: ReviewLevel }) {
  const { phrasing } = useStrings()
  const names: Record<ReviewLevel, [string, string]> = {
    legacy: ["Original review rules", "沿用原来的审核规矩"],
    all: ["Review every message", "每条先过目"],
    risky: ["Review risky messages", "只过目有风险的消息"],
    sample: ["Review risks and a sample", "风险照审，其他抽查"],
    after: ["Review after sending", "发出后再看"],
  }
  return <>{phrasing(...names[level])}</>
}

function ReviewLevelDescription({ level, sample }: { level: ReviewLevel; sample: number }) {
  const { phrasing } = useStrings()
  const descriptions: Record<ReviewLevel, [string, string]> = {
    legacy: ["Keep the original rules: messages marked 'must review' and risky messages sent in your name come to you first.", "沿用原来的规则：必须审的、以你名义发且有风险的消息先给你看。"],
    all: ["Every message waits for your approval before it goes out.", "每条消息发出前都等你批准。"],
    risky: ["Bad news, refusals, apologies, decisions, promises, money, personnel and uncertain checks wait for you.", "坏消息、拒绝、道歉、请人决定、承诺、钱、人事和检查存疑的消息先给你看。"],
    sample: [`Risky messages wait for you; ${sample}% of routine messages are also checked before sending.`, `有风险的照常先审；普通消息发出前再抽查 ${sample}%。`],
    after: ["Passing messages may go out first, then appear in To do for your feedback. Mandatory approval rules still apply.", "检查通过的消息可以先发，再到待处理里评价；必须过目的规矩仍然生效。"],
  }
  return <>{phrasing(...descriptions[level])}</>
}

function useScopeName() {
  const { phrasing } = useStrings()
  const contacts = useContacts(), roles = useRoles()
  return (scope: string) => {
    if (scope === "global") return phrasing("Everyone", "所有人")
    const [kind, id] = scope.split(":")
    if (kind === "contact") return contacts.data?.find((c) => c.id === id)?.name ?? id
    if (kind === "role") return roles.data?.find((r) => r.id === id)?.name ?? id
    return scope
  }
}

function countLine(c: ReviewCounts, phrasing: (en: string, zh: string) => string) {
  return phrasing(`${c.approvals} approvals · ${c.unchanged} unchanged · ${c.edited} edited · ${c.rejected} sent back · ${c.good} 👍 · ${c.bad} 👎`,
    `过目 ${c.approvals} 条 · 原样通过 ${c.unchanged} · 改后通过 ${c.edited} · 打回 ${c.rejected} · 👍 ${c.good} · 👎 ${c.bad}`)
}

function gapLine(c: ReviewCounts, settings: ReviewSettings, phrasing: (en: string, zh: string) => string) {
  const decided = Math.max(0, c.approvals - c.pending)
  const gaps: string[] = []
  if (decided < settings.min_count) gaps.push(phrasing(`${settings.min_count - decided} more decisions needed`, `还差 ${settings.min_count - decided} 条`))
  const rate = Math.round(c.unchanged_rate * 100)
  if (decided > 0 && rate < settings.min_unchanged_percent) gaps.push(phrasing(`${rate}% unchanged; need ${settings.min_unchanged_percent}%`, `原样通过率 ${rate}%，需要 ${settings.min_unchanged_percent}%`))
  if (c.rejected > settings.max_rejected) gaps.push(phrasing(`${c.rejected} sent back; allow ${settings.max_rejected}`, `打回 ${c.rejected} 条，最多允许 ${settings.max_rejected} 条`))
  if (c.bad > 0) gaps.push(phrasing(`${c.bad} negative ratings; need none`, `有 ${c.bad} 个差评，需要 0 个`))
  return gaps.length ? gaps.join(" · ") : phrasing("Meets the data threshold for a suggestion", "数据达到建议放开的门槛")
}

function changeReason(reason: string, phrasing: (en: string, zh: string) => string) {
  if (reason === "accepted_suggestion") return phrasing("Accepted the suggestion to loosen", "接受放开建议")
  if (reason === "bad_rating") return phrasing("Negative feedback", "收到差评")
  if (reason.startsWith("bad_rating: ")) return phrasing(`Negative feedback: ${reason.slice(12)}`, `收到差评：${reason.slice(12)}`)
  if (reason === "rejected") return phrasing("Message sent back", "消息被打回")
  if (reason.startsWith("rejected: ")) return phrasing(`Message sent back: ${reason.slice(10)}`, `消息被打回：${reason.slice(10)}`)
  return reason
}

function changedBy(by: string, phrasing: (en: string, zh: string) => string) {
  if (by === "system") return phrasing("System", "系统")
  if (by === "user") return phrasing("You", "你")
  return by
}

/** Settings: one editable scope, the threshold controls, evidence for every scope and the audit trail. */
export function ReviewSettingsLive() {
  const { phrasing, locale } = useStrings()
  const name = useScopeName()
  const refresh = useRefresh()
  const review = useQuery({ queryKey: ["review"], queryFn: ({ signal }) => api<ReviewView>("review", signal) })
  const stats = useQuery({ queryKey: ["review/stats"], queryFn: ({ signal }) => api<Record<string, ReviewCounts>>("review/stats", signal) })
  const [scope, setScope] = useState("global")
  const [level, setLevel] = useState<ReviewLevel>("all")
  const [reason, setReason] = useState("")
  const [settings, setSettings] = useState<ReviewSettings>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [saved, setSaved] = useState(false)
  const current = review.data?.scopes.find((s) => s.scope === scope)
  useEffect(() => { if (current) setLevel(current.level === "legacy" ? "all" : current.level) }, [current?.level, scope])
  useEffect(() => { if (review.data?.settings) setSettings(review.data.settings) }, [review.data?.settings])
  const change = async (path: string, body: unknown) => {
    setBusy(true); setError(undefined); setSaved(false)
    try { await write(path, "PUT", body); await refresh(); setSaved(true) }
    catch (e) { setError(e) }
    finally { setBusy(false) }
  }
  const digits = (n: number) => new Intl.NumberFormat(locale).format(n)
  return <section className="panel review-settings" aria-labelledby="review-settings-title">
    <h3 id="review-settings-title">{phrasing("Review and alignment", "过目与对齐")}</h3>
    <p className="plain-row muted">{phrasing("Checks that block a message and rules that require approval still apply at every level.", "拦截消息的检查和必须过目的规矩，在每个档位都照常生效。")}</p>
    {review.error != null && <ErrorNotice error={review.error} />}
    {stats.error != null && <ErrorNotice error={stats.error} />}
    {review.data && <>
      <div className="review-level-guide plain-row" aria-label={phrasing("What each level means", "各档位的意思")}>
        {(["legacy", ...levels] as ReviewLevel[]).map((item) => <p key={item}><b><ReviewLevelName level={item} /></b><small className="muted"><ReviewLevelDescription level={item} sample={review.data!.settings.sample_percent} /></small></p>)}
      </div>
      <div className="review-edit plain-row">
        <label>{phrasing("Where", "范围")}<select aria-label={phrasing("Review scope", "过目范围")} value={scope} onChange={(e) => { setScope(e.target.value); setReason("") }}>
          {review.data.scopes.map((s) => <option value={s.scope} key={s.scope}>{name(s.scope)}</option>)}</select></label>
        <label>{phrasing("Level", "档位")}<select aria-label={phrasing("Review level", "过目档位")} value={level} onChange={(e) => setLevel(e.target.value as ReviewLevel)}>
          {levels.map((item) => <option value={item} key={item}>{item}: {item === "all" ? phrasing("Review every message", "每条先过目") : item === "risky" ? phrasing("Risky only", "只审风险") : item === "sample" ? phrasing("Risks + sample", "风险加抽查") : phrasing("After sending", "事后看")}</option>)}</select></label>
        <label className="review-reason">{phrasing("Why change it?", "为什么改？")}<input value={reason} onChange={(e) => setReason(e.target.value)} placeholder={phrasing("Optional note for the change log", "可选，写进改动记录")} /></label>
        <Button disabled={busy || current?.level === level} onClick={() => void change("review/level", { scope, level, reason })}>{phrasing("Save level", "保存档位")}</Button>
      </div>
      {current && <p className="plain-row muted review-current">{phrasing("Now: ", "现在：")}<b><ReviewLevelName level={current.level} /></b>{!current.configured && <span> · {phrasing(`inherited from ${name(current.source)}`, `沿用${name(current.source)}的档位`)}</span>}</p>}
      <div className="plain-row review-thresholds">
        <b>{phrasing("When to suggest loosening", "什么时候建议放开")}</b>
        <div className="review-number-grid">{([[
          "window_days", "Days", "天", 1, 365], ["min_count", "Decisions", "条过目决定", 1, 10000],
          ["min_unchanged_percent", "Unchanged %", "原样通过率 %", 0, 100], ["max_rejected", "Sent back at most", "最多打回", 0, 10000],
          ["sample_percent", "Sample %", "抽查比例 %", 0, 100],
        ] as const).map(([key, en, zh, min, max]) => <label key={key}>{phrasing(en, zh)}<input type="number" min={min} max={max} value={settings?.[key] ?? ""}
          onChange={(e) => setSettings((old) => old && { ...old, [key]: Number(e.target.value) })} /></label>)}</div>
        <Button disabled={busy || !settings} onClick={() => settings && void change("review/settings", settings)}>{phrasing("Save thresholds", "保存门槛")}</Button>
      </div>
      <div className="plain-row review-scopes"><b>{phrasing("Alignment by scope", "各范围的对齐数据")}</b>
        <p className="muted">{phrasing(`Last ${digits(review.data.settings.window_days)} days. Pending approvals are excluded from the unchanged rate.`, `最近 ${digits(review.data.settings.window_days)} 天；待处理的不计入原样通过率。`)}</p>
        {review.data.scopes.map((s) => { const c = stats.data?.[s.scope] ?? { approvals: 0, pending: 0, unchanged: 0, edited: 0, rejected: 0, good: 0, bad: 0, unchanged_rate: 0 }
          return <div className="review-scope-row" key={s.scope}><div><b>{name(s.scope)}</b><span className="status-chip"><ReviewLevelName level={s.level} /></span></div>
            <small>{countLine(c, phrasing)} · {c.approvals - c.pending > 0 ? phrasing(`unchanged rate ${Math.round(c.unchanged_rate * 100)}%`, `原样通过率 ${Math.round(c.unchanged_rate * 100)}%`) : phrasing("No decisions yet", "还没有数据")}</small>
            <small className="muted">{gapLine(c, review.data!.settings, phrasing)}</small></div> })}
      </div>
      <div className="plain-row review-history"><b>{phrasing("Level changes", "档位变化")}</b>
        {!review.data.history.length && <p className="muted">{phrasing("No changes yet.", "还没有改过档位。")}</p>}
        {[...review.data.history].reverse().slice(0, 20).map((h, i) => <div className={`review-history-row ${h.by === "system" ? "automatic" : ""}`} key={`${h.at}-${i}`}>
          <b>{name(h.scope)} · <ReviewLevelName level={h.from} /> → <ReviewLevelName level={h.to} /></b>
          {h.by === "system" && <span className="status-chip blocked">{phrasing("Automatically tightened", "自动收紧")}</span>}
          <small>{changedBy(h.by, phrasing)} · {changeReason(h.reason, phrasing)} · {new Intl.DateTimeFormat(locale, { dateStyle: "short", timeStyle: "short" }).format(new Date(h.at))}</small>
          <small className="muted">{countLine(h.counts, phrasing)}</small></div>)}
      </div>
    </>}
    {saved && <p className="plain-row" role="status">{phrasing("Saved.", "已保存。")}</p>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
  </section>
}

export function ReviewProposalsLive() {
  const { phrasing } = useStrings()
  const name = useScopeName()
  const refresh = useRefresh()
  const proposals = useQuery({ queryKey: ["review/proposals"], queryFn: ({ signal }) => api<ReviewProposal[]>("review/proposals", signal) })
  const [busy, setBusy] = useState("")
  const [error, setError] = useState<unknown>()
  const pending = (proposals.data ?? []).filter((p) => p.status === "proposed")
  if (!pending.length && !proposals.error) return null
  return <section className="home-section review-proposals" aria-labelledby="review-proposals-title">
    <h2 id="review-proposals-title" className="section-title">{phrasing("Rules to confirm", "待确认的规矩")}<span className="nav-count">{pending.length}</span></h2>
    <p className="muted">{phrasing("A proposed rule takes effect only after you confirm it.", "规矩提议要你确认后才生效。")}</p>
    {proposals.error != null && <ErrorNotice error={proposals.error} />}
    {pending.map((p) => <div className="panel review-proposal" key={p.id}><b>{p.text}</b><small className="muted">{name(p.scope)}</small>
      <Button disabled={busy === p.id} onClick={async () => { setBusy(p.id); setError(undefined); try { await write(`review/proposals/${encodeURIComponent(p.id)}/confirm`, "POST", {}); await refresh() } catch (e) { setError(e) } finally { setBusy("") } }}>{phrasing("Confirm rule", "确认规矩")}</Button></div>)}
    {error != null && <ErrorNotice error={error} />}
  </section>
}

export function ReviewTodo({ review }: { review?: ReviewDigest }) {
  const { phrasing } = useStrings()
  const name = useScopeName()
  const refresh = useRefresh()
  const [busy, setBusy] = useState("")
  const [error, setError] = useState<unknown>()
  const [proposal, setProposal] = useState<ReviewProposal>()
  return <>
    {!!review?.suggestions.length && <section className="home-section" aria-labelledby="review-suggestions-title"><h2 id="review-suggestions-title" className="section-title"><ArrowRight size={16} />{phrasing("Suggested to loosen", "建议放开一档")}</h2>
      {review.suggestions.map((s) => <div className="panel review-suggestion" key={s.scope}><div><b>{name(s.scope)} · <ReviewLevelName level={s.from} /> → <ReviewLevelName level={s.to} /></b>
        <small>{countLine(s.counts, phrasing)} · {phrasing(`${Math.round(s.counts.unchanged_rate * 100)}% unchanged in ${s.window_days} days`, `${s.window_days} 天内原样通过率 ${Math.round(s.counts.unchanged_rate * 100)}%`)}</small>
        <small className="muted">{phrasing(`Evidence from ${s.distinct_contacts} ${s.distinct_contacts === 1 ? "person" : "people"}`, `已覆盖 ${s.distinct_contacts} 位联系人`)}</small></div>
        <Button disabled={busy === s.scope} onClick={async () => { setBusy(s.scope); setError(undefined); try { await write("review/level", "PUT", { scope: s.scope, level: s.to, reason: "accepted_suggestion" }); await refresh() } catch (e) { setError(e) } finally { setBusy("") } }}>{phrasing("Loosen one level", "放开一档")}</Button></div>)}
    </section>}
    {!!review?.tightened.length && <section className="home-section" aria-labelledby="review-tightened-title"><h2 id="review-tightened-title" className="section-title"><CircleAlert size={16} />{phrasing("Automatically tightened", "自动收紧")}</h2>
      {review.tightened.map((h, i) => <div className="notice review-tightened" role="status" key={`${h.at}-${i}`}><b>{name(h.scope)} · <ReviewLevelName level={h.from} /> → <ReviewLevelName level={h.to} /></b><span>{changeReason(h.reason, phrasing)} · {countLine(h.counts, phrasing)}</span></div>)}
    </section>}
    {!!review?.after_send.length && <section className="home-section" aria-labelledby="review-after-title"><h2 id="review-after-title" className="section-title"><Eye size={16} />{phrasing("Look after sending", "事后看一眼")}<span className="nav-count">{review.after_send.length}</span></h2>
      <p className="muted">{phrasing("These messages went out without prior review. Your feedback helps align the next ones.", "这些消息发出前没有过目。你的评价会帮助下次写得更准。")}</p>
      {review.after_send.map((m) => <ReviewRateCard key={m.id} item={m} name={name} onProposal={setProposal} />)}
    </section>}
    {proposal && <div className="notice review-proposal-created" role="status"><b>{phrasing("Rule proposed", "已生成规矩提议")}</b><span>{proposal.text} · {name(proposal.scope)}。{phrasing("It takes effect after you confirm it below.", "确认后才生效，请在下方确认。")}</span></div>}
    {error != null && <ErrorNotice error={error} />}
    <ReviewProposalsLive />
  </>
}

function ReviewRateCard({ item, name, onProposal }: { item: ReviewDigest["after_send"][number]; name: (scope: string) => string; onProposal: (p: ReviewProposal) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [bad, setBad] = useState(false)
  const [reason, setReason] = useState("")
  const [better, setBetter] = useState("")
  const [makeRule, setMakeRule] = useState(false)
  const [rule, setRule] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const rate = async (good: boolean) => {
    setBusy(true); setError(undefined)
    try {
      const result = await write<{ rule_proposal?: ReviewProposal }>("review/ratings", "POST", { message_id: item.id, good,
        ...(!good && { reason, ...(better.trim() && { better_text: better }), ...(makeRule && { make_rule: rule }) }) })
      if (result.rule_proposal) onProposal(result.rule_proposal)
      await refresh()
    } catch (e) { setError(e) }
    finally { setBusy(false) }
  }
  return <article className="panel review-rate-card"><b>{phrasing(`To ${item.to.map((id) => name(`contact:${id}`)).join(", ")}`, `给${item.to.map((id) => name(`contact:${id}`)).join("、")}`)}</b>
    <p className="review-rate-text">{item.preview || phrasing("Text not kept", "没有保存原文")}</p>
    {!bad ? <div className="review-rate-actions"><Button disabled={busy} onClick={() => void rate(true)}><ThumbsUp size={14} />{phrasing("Looks good", "没问题")}</Button>
      <Button disabled={busy} onClick={() => setBad(true)}><ThumbsDown size={14} />{phrasing("Needs a change", "要改")}</Button></div>
      : <div className="review-rate-form"><label>{phrasing("What was wrong?", "哪里不对？")}<textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={2} /></label>
        <label>{phrasing("How would you say it? (optional)", "你会怎么说？（可选）")}<textarea value={better} onChange={(e) => setBetter(e.target.value)} rows={2} /></label>
        <label className="review-rule-check"><input type="checkbox" checked={makeRule} onChange={(e) => setMakeRule(e.target.checked)} />{phrasing("Do this every time", "以后都这样")}</label>
        {makeRule && <label>{phrasing("Rule in one sentence", "一句话写规矩")}<input value={rule} onChange={(e) => setRule(e.target.value)} /></label>}
        <div className="review-rate-actions"><Button className="danger" disabled={busy || !reason.trim() || (makeRule && !rule.trim())} onClick={() => void rate(false)}>{phrasing("Save feedback", "保存评价")}</Button>
          <Button className="subtle" onClick={() => setBad(false)}>{phrasing("Cancel", "取消")}</Button></div></div>}
    {error != null && <ErrorNotice error={error} />}
  </article>
}
