// This week, at the top of To do: the digest (GET /api/digest?since=7d, the shape
// of `a2h digest --format json`), problems first; one line when all is well.
// Until the endpoint exists, the same digest is worked out from what the page
// already reads (messages, approvals, setup, the change log).
import { useQuery } from "@tanstack/react-query"
import { CircleAlert, CircleCheck, Eye, History, PenLine, Users } from "lucide-react"
import { api, RequestError } from "../api"
import { useStrings } from "../strings"
import { SaidQuote, ViaChip } from "../components/trail"
import { useSetup } from "./live"
import type { MessageSummary } from "./check-live"
import type { Approval } from "./approvals"
import type { ReviewDigest } from "./review-live"
import { useDescribeChange, type PolicyVersion } from "./changes"

export type Digest = {
  since: string; until: string
  sent: { total: number; agent: number; as_user: number }
  problems: { unchecked: number; approval_missing: number; text_changed_after_check: number; messages: { id: string; created_at: string; to: string[]; flags: string[]; preview?: string }[] }
  approvals: { pending: { id: string }[]; decided: { id: string; status: string; decided_via?: string; said?: string }[] }
  people_to_confirm: number
  risky_changes: PolicyVersion[]
  /** sent messages signed differently from the settings, because the user asked, for that one only */
  identity_overrides?: { id: string; created_at: string; to: string[]; mode: string; configured: string; said?: string; via: string; summary: string }[]
  review?: ReviewDigest
}

const WEEK = 7 * 24 * 3600 * 1000
const asUser = (identity?: string) => identity === "as_user" || identity === "as_user_direct"

function useDigest(): { data?: Digest; isSuccess: boolean } {
  const served = useQuery({ queryKey: ["digest?since=7d"], retry: false,
    queryFn: async ({ signal }) => {
      try { return await api<Digest>("digest?since=7d", signal) } catch (e) { if (e instanceof RequestError || e instanceof SyntaxError) return null; throw e }
    } })
  const fallback = served.isSuccess && served.data === null
  const messages = useQuery({ queryKey: ["messages?limit=500"], enabled: fallback, queryFn: ({ signal }) => api<MessageSummary[]>("messages?limit=500", signal) })
  const approvals = useQuery({ queryKey: ["approvals"], enabled: fallback, queryFn: ({ signal }) => api<Approval[]>("approvals", signal) })
  const versions = useQuery({ queryKey: ["policy/versions?since=7d"], enabled: fallback, queryFn: ({ signal }) => api<PolicyVersion[]>("policy/versions?since=7d", signal) })
  const setup = useSetup()
  if (served.data) return { data: served.data, isSuccess: true }
  if (!fallback || !messages.isSuccess || !approvals.isSuccess || !versions.isSuccess) return { isSuccess: false }
  const until = new Date(), since = new Date(until.getTime() - WEEK)
  const inWeek = (iso?: string) => !!iso && new Date(iso).getTime() >= since.getTime()
  const sent = messages.data.filter((m) => inWeek(m.created_at) && m.status === "sent")
  const flagged = messages.data.filter((m) => inWeek(m.created_at) && m.flags.length)
  const count = (f: string) => flagged.filter((m) => m.flags.includes(f as never)).length
  return { isSuccess: true, data: {
    since: since.toISOString(), until: until.toISOString(),
    sent: { total: sent.length, agent: sent.filter((m) => !asUser(m.identity)).length, as_user: sent.filter((m) => asUser(m.identity)).length },
    problems: { unchecked: count("unchecked"), approval_missing: count("approval_missing"), text_changed_after_check: count("text_changed_after_check"),
      messages: flagged.map((m) => ({ id: m.id, created_at: m.created_at, to: m.to, flags: m.flags })) },
    approvals: { pending: approvals.data.filter((a) => a.status === "pending"), decided: approvals.data.filter((a) => a.status !== "pending" && inWeek(a.decided_at)) },
    people_to_confirm: setup.data && !setup.data.done ? setup.data.progress.guessed + setup.data.progress.pending : 0,
    risky_changes: versions.data.filter((v) => v.consent && inWeek(v.created_at)),
  } }
}

export function WeekDigest({ go }: { go: (hash: string) => void }) {
  const { phrasing, locale } = useStrings()
  const { data: d } = useDigest()
  const describe = useDescribeChange()
  if (!d) return null
  const day = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric" })
  const problems = d.problems.unchecked + d.problems.approval_missing + d.problems.text_changed_after_check
  const pending = d.approvals.pending.length, decided = d.approvals.decided
  const viaChat = decided.filter((a) => a.decided_via === "chat").length
  const review = d.review
  const reviewCount = (review?.suggestions.length ?? 0) + (review?.tightened.length ?? 0) + (review?.after_send.length ?? 0)
  const calm = !problems && !pending && !d.people_to_confirm && !d.risky_changes.length && !(d.identity_overrides ?? []).length && !reviewCount
  const sentLine = phrasing(`${d.sent.total} sent for you (${d.sent.agent} signed as the agent, ${d.sent.as_user} as you)`,
    `替你发了 ${d.sent.total} 条（${d.sent.agent} 条署名 agent，${d.sent.as_user} 条用你的口吻）`)
  return <section className={`week ${calm ? "calm" : ""}`} aria-labelledby="week-title">
    <div className="week-head"><h2 id="week-title">{phrasing("This week", "这周")}</h2>
      <span className="muted">{day.format(new Date(d.since))} – {day.format(new Date(d.until))}</span></div>
    {calm ? <p className="week-calm"><CircleCheck size={15} aria-hidden="true" /><span><b>{phrasing("All fine this week.", "这周一切正常。")}</b> <span className="muted">{sentLine}{phrasing(".", "。")}</span></span></p>
      : <ul className="week-items">
        {problems > 0 && <li className="bad"><CircleAlert size={15} aria-hidden="true" /><span><b>{phrasing(`${problems} sent with a problem`, `${problems} 条发出去有问题`)}</b>
          <small>{[d.problems.unchecked && phrasing(`${d.problems.unchecked} without a check`, `${d.problems.unchecked} 条没检查`),
            d.problems.approval_missing && phrasing(`${d.problems.approval_missing} without your check`, `${d.problems.approval_missing} 条没经你过目`),
            d.problems.text_changed_after_check && phrasing(`${d.problems.text_changed_after_check} changed after the check`, `${d.problems.text_changed_after_check} 条检查后又改过`)].filter(Boolean).join(phrasing(" · ", " · "))}</small></span>
          <button type="button" className="link-button" onClick={() => document.getElementById("home-problems")?.scrollIntoView({ behavior: "smooth" })}>{phrasing("See them", "去看看")}</button></li>}
        {pending > 0 && <li><Eye size={15} aria-hidden="true" /><span><b>{phrasing(`${pending} waiting for your approval`, `${pending} 条等你过目`)}</b></span>
          <button type="button" className="link-button" onClick={() => document.getElementById("inbox-approve")?.scrollIntoView({ behavior: "smooth" })}>{phrasing("Look now", "现在看")}</button></li>}
        {!!review?.tightened.length && <li className="bad"><CircleAlert size={15} aria-hidden="true" /><span><b>{phrasing(`${review.tightened.length} review levels automatically tightened`, `${review.tightened.length} 个过目档位自动收紧`)}</b></span>
          <button type="button" className="link-button" onClick={() => document.getElementById("review-tightened-title")?.scrollIntoView({ behavior: "smooth" })}>{phrasing("See why", "看原因")}</button></li>}
        {!!review?.suggestions.length && <li><Eye size={15} aria-hidden="true" /><span><b>{phrasing(`${review.suggestions.length} suggested to loosen`, `${review.suggestions.length} 个建议放开一档`)}</b></span>
          <button type="button" className="link-button" onClick={() => document.getElementById("review-suggestions-title")?.scrollIntoView({ behavior: "smooth" })}>{phrasing("Review", "去看看")}</button></li>}
        {!!review?.after_send.length && <li><Eye size={15} aria-hidden="true" /><span><b>{phrasing(`${review.after_send.length} sent messages to rate`, `${review.after_send.length} 条发出的消息待评价`)}</b></span>
          <button type="button" className="link-button" onClick={() => document.getElementById("review-after-title")?.scrollIntoView({ behavior: "smooth" })}>{phrasing("Rate them", "去评价")}</button></li>}
        {d.people_to_confirm > 0 && <li><Users size={15} aria-hidden="true" /><span><b>{phrasing(`${d.people_to_confirm} ${d.people_to_confirm === 1 ? "person" : "people"} to confirm`, `${d.people_to_confirm} 个人待确认`)}</b></span>
          <button type="button" className="link-button" onClick={() => go("setup")}>{phrasing("Confirm", "去确认")}</button></li>}
        {d.risky_changes.length > 0 && <li><History size={15} aria-hidden="true" /><span><b>{phrasing(`${d.risky_changes.length} ${d.risky_changes.length === 1 ? "change" : "changes"} you agreed to`, `${d.risky_changes.length} 次需要你同意的改动`)}</b>
          {d.risky_changes.slice(0, 3).map((v) => <span className="week-change" key={v.id}><small>{v.summary ?? describe(v)}<ViaChip via={v.via} /></small><SaidQuote said={v.said} /></span>)}</span>
          <button type="button" className="link-button" onClick={() => go("rules/changes")}>{phrasing("Change log", "改动记录")}</button></li>}
        {(d.identity_overrides ?? []).length > 0 && <li><PenLine size={15} aria-hidden="true" /><span>
          <b>{phrasing(`${d.identity_overrides!.length} signed differently, as you asked for that one`, `${d.identity_overrides!.length} 条按你的要求临时改了署名`)}</b>
          {d.identity_overrides!.slice(0, 3).map((o) => <span className="week-change" key={o.id}>
            <small>{o.summary}</small></span>)}</span>
          <button type="button" className="link-button" onClick={() => go(`messages/${d.identity_overrides![0].id}`)}>{phrasing("See it", "去看看")}</button></li>}
        <li className="quiet"><CircleCheck size={15} aria-hidden="true" /><span>{sentLine}{decided.length > 0 && phrasing(`; you decided ${decided.length} drafts${viaChat ? `, ${viaChat} in a conversation` : ""}`, `；你处理了 ${decided.length} 条过目${viaChat ? `，其中 ${viaChat} 条在对话里` : ""}`)}</span></li>
      </ul>}
  </section>
}
