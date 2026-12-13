// "You check it first" on the To do page (docs/api.md, Approvals): drafts an agent
// asked you to look at, to approve as they are, approve after editing, or send
// back with a reason; and what you already decided.
import { useEffect, useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, Check, CircleX, Eye, MessageSquareQuote, PencilLine, Undo2, X } from "lucide-react"
import { api, RequestError, type IdentityOverride } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useContacts, useGroups, useRefresh, write } from "./live"
import { identityMode } from "./signing"
import { Findings, type CheckItem, type JudgeItem } from "./check-live"
import { SaidQuote, ViaChip } from "../components/trail"
import { OverrideNote } from "../components/override"
import type { ReviewProposal } from "./review-live"

export type Approval = {
  id: string; check_id: string; status: "pending" | "approved" | "rejected"; created_at: string; note?: string; text: string
  to: { id: string; name: string }[]; scenario: { id: string; name: string } | null; channel?: string
  reasons: { rule_id: string; text: string; from?: string }[]
  decided_by?: string; decided_at?: string; reason?: string; edited: boolean; final_text?: string; send_text: string
  /** where the user decided (web, chat, cli) and their words in a conversation */
  decided_via?: string; said?: string
  /** asked for this draft alone: why it is written in the user's voice (or signed by the agent) */
  identity_override?: IdentityOverride
}

export function usePendingApprovals() {
  return useQuery({ queryKey: ["approvals?status=pending"], queryFn: ({ signal }) => api<Approval[]>("approvals?status=pending", signal) })
}

function useWhen() {
  const { locale } = useStrings()
  return useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
}

const names = (a: Approval, sep: string) => a.to.map((p) => p.name).join(sep)

/** The pending approvals, then the ones already decided. A deep link (#todo/ap_0003) opens and marks one. */
export function ApprovalsLive({ focus = "" }: { focus?: string }) {
  const { phrasing } = useStrings()
  const contacts = useContacts(), groups = useGroups()
  // Edits to a draft written in the user's voice become voice corrections (recorded by the server).
  const [learned, setLearned] = useState<{ id: string; name: string }>()
  const [proposal, setProposal] = useState<ReviewProposal>()
  const [proposalError, setProposalError] = useState<unknown>()
  const [confirming, setConfirming] = useState(false)
  const refresh = useRefresh()
  const inVoice = (a: Approval) => {
    if (a.to.length !== 1) return false
    const id = a.to[0].id
    return identityMode((contacts.data?.find((c) => c.id === id) ?? groups.data?.find((g) => g.id === id))?.knobs) !== "agent"
  }
  const pending = usePendingApprovals()
  const all = useQuery({ queryKey: ["approvals"], queryFn: ({ signal }) => api<Approval[]>("approvals", signal) })
  const decided = (all.data ?? []).filter((a) => a.status !== "pending")
  const focused = focus ? (all.data ?? []).find((a) => a.id === focus) ?? pending.data?.find((a) => a.id === focus) : undefined
  const missing = !!focus && all.isSuccess && pending.isSuccess && !focused
  useEffect(() => {
    if (!focused) return
    const t = setTimeout(() => document.getElementById(`ap-card-${focused.id}`)?.scrollIntoView({ block: "center", behavior: "smooth" }), 50)
    return () => clearTimeout(t)
  }, [focused?.id])
  return <>
    {missing && <div className="notice deep-link-missing" role="status"><b>{phrasing(`There is no draft ${focus} to look at.`, `找不到 ${focus} 这条要你过目的草稿。`)}</b>
      <span>{phrasing("It may have been withdrawn, or the link is from another a2h. Ask your agent for a fresh link if you need it.", "它可能已经被撤回，或者这个链接来自另一份 a2h。需要的话，在对话里让 agent 再给你一个链接。")}</span>
      <a href="#todo" className="directory-link">{phrasing("See everything in To do", "看看待处理里的全部")}</a></div>}
    {learned && <div className="notice voice-learned" role="status"><MessageSquareQuote size={15} aria-hidden="true" />
      <span>{phrasing(`Your edit is noted: the agent writes to ${learned.name} this way next time.`, `这次的改动会记下来，agent 下次给${learned.name}写会照着来。`)}</span>
      <a className="text-link" href={`#people/${learned.id}`}>{phrasing("How you reworded things", "你改过的说法")}<ArrowRight size={12} /></a>
      <Button className="icon-button ml-auto" aria-label={phrasing("Close", "关闭")} onClick={() => setLearned(undefined)}><X size={13} /></Button></div>}
    {proposal && <div className="notice review-proposal-created" role="status"><b>{phrasing("Rule proposed", "已生成规矩提议")}</b>
      <span>{proposal.text} · {phrasing("It takes effect after you confirm it.", "确认后才生效。")}</span>
      <Button disabled={confirming} onClick={async () => { setConfirming(true); setProposalError(undefined)
        try { await write(`review/proposals/${encodeURIComponent(proposal.id)}/confirm`, "POST", {}); await refresh(); setProposal(undefined) }
        catch (e) { setProposalError(e) } finally { setConfirming(false) }
      }}>{phrasing("Confirm rule", "确认规矩")}</Button>
      {proposalError != null && <ErrorNotice error={proposalError} />}</div>}
    {pending.error != null && <ErrorNotice error={pending.error} />}
    {!!pending.data?.length && <section className="approvals" aria-labelledby="inbox-approve">
      <h2 id="inbox-approve" className="section-title"><Eye size={16} />{phrasing("You check it first", "要你先过目")}<span className="nav-count">{pending.data.length}</span></h2>
      {pending.data.map((a) => <PendingApproval key={a.id} approval={a} focused={a.id === focus}
        onEdited={() => { if (inVoice(a)) setLearned(a.to[0]) }} onProposal={setProposal} />)}
    </section>}
    {decided.length > 0 && <details className="panel approvals-done" open={focused && focused.status !== "pending" ? true : undefined}>
      <summary><h3 id="inbox-decided"><span>{phrasing("Decided", "已处理")}</span><span className="nav-count">{decided.length}</span></h3></summary>
      <ul aria-labelledby="inbox-decided">{[...decided.slice(0, 20), ...(focused && focused.status !== "pending" && !decided.slice(0, 20).includes(focused) ? [focused] : [])].map((a) => <DecidedApproval key={a.id} approval={a} focused={a.id === focus} />)}</ul>
    </details>}
  </>
}

function PendingApproval({ approval: a, focused = false, onEdited, onProposal }: { approval: Approval; focused?: boolean; onEdited?: () => void; onProposal?: (proposal: ReviewProposal) => void }) {
  const { phrasing } = useStrings()
  const when = useWhen()
  const refresh = useRefresh()
  const [mode, setMode] = useState<"view" | "edit" | "reject">("view")
  const [text, setText] = useState(a.text)
  const [reason, setReason] = useState("")
  const [makeRule, setMakeRule] = useState(false)
  const [ruleText, setRuleText] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [failed, setFailed] = useState<{ text: string; checks: CheckItem[]; judge?: JudgeItem[] }>()
  const heading = `approval-${a.id}`
  const run = async (path: string, body?: unknown) => {
    setBusy(true); setError(undefined); setFailed(undefined)
    try {
      const result = await write<{ rule_proposal?: ReviewProposal }>(`approvals/${a.id}/${path}`, "POST", body)
      if (result.rule_proposal) onProposal?.(result.rule_proposal)
      if (path === "approve" && body) onEdited?.()
      await refresh()
    } catch (e) {
      const details = e instanceof RequestError && e.code === "edited_text_fails" ? e.details as { checks: CheckItem[]; judge?: JudgeItem[] } : undefined
      if (details) setFailed({ text, checks: details.checks ?? [], judge: details.judge })
      else setError(e)
    } finally {
      setBusy(false)
    }
  }
  return <article id={`ap-card-${a.id}`} className={`panel approval-card ${focused ? "focused" : ""}`} aria-labelledby={heading} aria-current={focused || undefined}>
    <h3 id={heading}>{phrasing(`To ${names(a, ", ")}`, `给${names(a, "、")}`)}
      {a.scenario && <span className="chip static">{a.scenario.name}</span>}
      <time className="muted ml-auto" dateTime={a.created_at}>{when.format(new Date(a.created_at))}</time></h3>
    <ul className="approval-reasons" aria-label={phrasing("Why you check it", "为什么要你过目")}>
      {a.reasons.map((r) => <li key={r.rule_id + r.text}><Eye size={14} />{r.text}</li>)}</ul>
    {a.identity_override && <p className="plain-row approval-override"><OverrideNote override={a.identity_override} /></p>}
    {a.note && <p className="plain-row approval-note"><b>{phrasing("The agent says", "agent 说")}</b><q className="agent-note-text">{a.note.trim()}</q></p>}
    <div className="plain-row">
      {mode === "edit"
        ? <textarea aria-label={phrasing("Edited message", "改后的正文")} rows={Math.max(3, text.split("\n").length + 1)} value={text}
          onChange={(e) => { setText(e.target.value); setFailed(undefined) }} />
        : <p className="approval-text">{a.text}</p>}
    </div>
    {failed && <div className="plain-row try-result" role="alert">
      <div className="try-verdict blocked"><span className="verdict-icon"><CircleX /></span><b>{phrasing("The edited message doesn't pass; it is still waiting", "改后的这版没过，还在等你处理")}</b></div>
      <Findings text={failed.text} checks={failed.checks} judge={failed.judge} />
    </div>}
    {mode === "reject" && <div className="plain-row"><label className="edit-field reject-reason"><span>{phrasing("Why", "退回原因")}</span>
      <textarea rows={2} value={reason} onChange={(e) => setReason(e.target.value)} placeholder={phrasing("One sentence, so the agent knows what to change", "写一句话，让 agent 知道怎么改")} /></label></div>}
    {mode !== "view" && <div className="plain-row review-rule-input"><label className="review-rule-check"><input type="checkbox" checked={makeRule} onChange={(e) => setMakeRule(e.target.checked)} />{phrasing("Do this every time", "以后都这样")}</label>
      {makeRule && <label className="edit-field"><span>{phrasing("Rule in one sentence", "一句话写规矩")}</span><input value={ruleText} onChange={(e) => setRuleText(e.target.value)} placeholder={phrasing("For example: include the rollback plan", "例如：要写明回滚方案")} /></label>}</div>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    <div className="plain-row approval-actions">
      {mode === "view" && <>
        <Button className="primary" disabled={busy} onClick={() => void run("approve")}><Check size={14} />{phrasing("Approve", "通过")}</Button>
        <Button disabled={busy} onClick={() => setMode("edit")}><PencilLine size={14} />{phrasing("Edit, then approve", "改了再通过")}</Button>
        <Button className="subtle" disabled={busy} onClick={() => setMode("reject")}><Undo2 size={14} />{phrasing("Send back", "退回")}</Button>
      </>}
      {mode === "edit" && <>
        <Button className="primary" disabled={busy || !text.trim() || text === a.text || (makeRule && !ruleText.trim())} onClick={() => void run("approve", { text, ...(makeRule && { make_rule: ruleText }) })}><Check size={14} />{phrasing("Approve the edited message", "改好了，通过")}</Button>
        <Button className="subtle" disabled={busy} onClick={() => { setMode("view"); setText(a.text); setFailed(undefined); setError(undefined) }}>{phrasing("Cancel", "取消")}</Button>
      </>}
      {mode === "reject" && <>
        <Button className="danger" disabled={busy || !reason.trim() || (makeRule && !ruleText.trim())} onClick={() => void run("reject", { reason, ...(makeRule && { make_rule: ruleText }) })}><Undo2 size={14} />{phrasing("Send back", "退回")}</Button>
        <Button className="subtle" disabled={busy} onClick={() => { setMode("view"); setReason(""); setError(undefined) }}>{phrasing("Cancel", "取消")}</Button>
      </>}
    </div>
  </article>
}

function DecidedApproval({ approval: a, focused = false }: { approval: Approval; focused?: boolean }) {
  const { phrasing } = useStrings()
  const when = useWhen()
  const who = !a.decided_by || a.decided_by === "user" ? phrasing("You", "你") : a.decided_by
  const status = a.status === "rejected" ? phrasing("Sent back", "已退回") : a.edited ? phrasing("Approved after editing", "改过后通过") : phrasing("Approved", "已通过")
  return <li id={`ap-card-${a.id}`} className={`decided-row ${focused ? "focused" : ""}`} aria-current={focused || undefined}>
    <div className="decided-head"><b>{phrasing(`To ${names(a, ", ")}`, `给${names(a, "、")}`)}</b>
      <span className={`status-chip ${a.status === "rejected" ? "blocked" : "sent"}`}>{status}</span>
      <small className="muted">{who}{a.decided_at && ` · ${when.format(new Date(a.decided_at))}`}</small><ViaChip via={a.decided_via} /></div>
    <SaidQuote said={a.said} />
    {a.status === "rejected" && a.reason && <p className="decided-reason">{phrasing("Why: ", "原因：")}{a.reason}</p>}
    {a.edited
      ? <div className="decided-diff"><p><span className="muted">{phrasing("Was", "原来")}</span><del>{a.text}</del></p><p><span className="muted">{phrasing("Sent as", "改成")}</span><ins>{a.final_text}</ins></p></div>
      : <p className="decided-text muted">{a.text}</p>}
  </li>
}
