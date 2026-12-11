// "How I'd say it" (docs/api.md, Voice corrections): pairs of what the agent
// wrote in the user's voice and what the user would have said, kept only on
// this machine. Recorded from a sent message, listed and removed on a person's
// page; ghostwriting for that person follows them.
import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { MessageSquareQuote, PenLine, Trash2 } from "lucide-react"
import { api } from "../api"
import { useStrings } from "../strings"
import { Button } from "./ui"
import { ErrorNotice } from "./common"
import { Modal } from "../pages/manage"
import { useRefresh, write } from "../pages/live"

export type VoiceCorrection = {
  id: string; contact?: string; group?: string; message_id?: string; approval_id?: string
  original: string; text: string; reason?: string; note?: string
  kind: "voice" | "content"; source: "approval_edit" | "after_send" | "chat"; via?: string; said?: string; created_at: string
}

export const voiceReasons: [string, string, string][] = [
  ["too_formal", "Too formal", "太正式"], ["too_long", "Too long", "太长"], ["too_short", "Too short", "太短"],
  ["not_me", "Doesn't sound like me", "不像我"], ["address", "Wrong way to address them", "称呼不对"], ["wording", "Word choice", "用词"],
  ["content", "Got the facts wrong", "说错了事"], ["other", "Something else", "其他"],
]
const reasonName = (id?: string) => voiceReasons.find(([r]) => r === id)
const sources: Record<VoiceCorrection["source"], [string, string]> = {
  approval_edit: ["Edited while checking it", "过目时改的"], after_send: ["Corrected after sending", "事后纠正"], chat: ["In a conversation", "在对话里"],
}

const voicePath = (target: string) => `voice?contact=${encodeURIComponent(target)}`
export const useVoice = (target: string, enabled = true) =>
  useQuery({ queryKey: [voicePath(target)], enabled: enabled && !!target, queryFn: ({ signal }) => api<VoiceCorrection[]>(voicePath(target), signal) })

type Part = { op: "same" | "del" | "ins"; text: string }

// Chinese compares character by character; other scripts word by word, so English reads as whole words changed.
const tokens = (s: string) => s.match(/\p{Script=Han}|[^\s\p{Script=Han}\p{P}\p{S}]+|\s+|[^]/gu) ?? []

/** A diff by character (Chinese) or word (longest common subsequence); falls back to "all removed, all added" for very long pairs. */
export function charDiff(from: string, to: string): Part[] {
  const a = tokens(from), b = tokens(to)
  if (a.length * b.length > 1_500_000) return [{ op: "del", text: from }, { op: "ins", text: to }].filter((p) => p.text) as Part[]
  const w = b.length + 1
  const lcs = new Uint16Array((a.length + 1) * w)
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--)
      lcs[i * w + j] = a[i] === b[j] ? lcs[(i + 1) * w + j + 1] + 1 : Math.max(lcs[(i + 1) * w + j], lcs[i * w + j + 1])
  const out: Part[] = []
  const push = (op: Part["op"], ch: string) => {
    const last = out[out.length - 1]
    if (last?.op === op) last.text += ch
    else out.push({ op, text: ch })
  }
  let i = 0, j = 0
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) { push("same", a[i]); i++; j++ }
    else if (lcs[(i + 1) * w + j] >= lcs[i * w + j + 1]) push("del", a[i++])
    else push("ins", b[j++])
  }
  while (i < a.length) push("del", a[i++])
  while (j < b.length) push("ins", b[j++])
  return out
}

/** The agent's version against the user's: removed text struck through, added text highlighted.
 * When little is shared, the two versions show one above the other instead. */
export function VoiceDiff({ original, text }: { original: string; text: string }) {
  const { phrasing } = useStrings()
  const parts = charDiff(original, text)
  const same = parts.filter((p) => p.op === "same").reduce((n, p) => n + Array.from(p.text).length, 0)
  const longer = Math.max(Array.from(original).length, Array.from(text).length)
  if (longer > 0 && same / longer < 0.4) return <div className="decided-diff voice-diff-split">
    <p><span className="muted">{phrasing("Agent", "原文")}</span><del>{original}</del></p>
    <p><span className="muted">{phrasing("You", "你会说")}</span><ins>{text}</ins></p>
  </div>
  return <p className="voice-diff" aria-label={phrasing(`Changed from “${original}” to “${text}”`, `从「${original}」改成「${text}」`)}>
    {parts.map((p, i) => p.op === "same" ? <span key={i}>{p.text}</span> : p.op === "del" ? <del key={i}>{p.text}</del> : <ins key={i}>{p.text}</ins>)}
  </p>
}

function ReasonChoice({ value, onChange }: { value: string; onChange: (reason: string) => void }) {
  const { phrasing } = useStrings()
  return <div className="reason-chips" role="group" aria-label={phrasing("What was off", "哪里不对")}>
    {voiceReasons.map(([id, en, zh]) => <Button key={id} className="filter-button" aria-pressed={value === id} onClick={() => onChange(value === id ? "" : id)}>{phrasing(en, zh)}</Button>)}
  </div>
}

function ContentNote() {
  const { phrasing } = useStrings()
  return <p className="voice-content-note" role="note">{phrasing("That's about the facts, not how you sound, so it won't be used to learn your voice. For a rule, tell your agent in a conversation.",
    "这是内容问题，不会用来学口吻；要加规矩，在对话里让 agent 加。")}</p>
}

/** On a message sent in the user's voice: say how you'd have put it, or see and change what you said. */
export function MessageVoice({ messageId, original, to, name }: { messageId: string; original: string; to: string; name: string }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const list = useVoice(to)
  const mine = list.data?.find((c) => c.message_id === messageId)
  const [open, setOpen] = useState(false)
  const [text, setText] = useState(original)
  const [reason, setReason] = useState("")
  const [note, setNote] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true); setError(undefined)
    try { await fn(); await refresh(); return true } catch (e) { setError(e); return false } finally { setBusy(false) }
  }
  if (!list.isSuccess) return list.error != null ? <ErrorNotice error={list.error} /> : null
  if (mine) return <div className="message-voice saved" aria-label={phrasing("How you'd say it", "你会这么说")}>
    <p className="voice-saved"><MessageSquareQuote size={15} aria-hidden="true" /><b>{phrasing("You'd say:", "你会这么说：")}</b><q>{mine.text}</q></p>
    <div className="voice-saved-actions">
      <ReasonChoice value={mine.reason ?? ""} onChange={(r) => void run(() => write(`voice/${encodeURIComponent(mine.id)}`, "PATCH", { reason: r }))} />
      <Button className="subtle" disabled={busy} onClick={() => void run(() => write(`voice/${encodeURIComponent(mine.id)}`, "DELETE"))}><Trash2 size={13} />{phrasing("Delete", "删除")}</Button>
    </div>
    {mine.reason === "content" && <ContentNote />}
    {error != null && <ErrorNotice error={error} />}
  </div>
  if (!open) return <div className="message-voice">
    <Button onClick={() => { setText(original); setOpen(true) }}><PenLine size={14} />{phrasing("How I'd say it", "我会这么说")}</Button>
    <span className="muted">{phrasing(`The agent writes to ${name} more like you next time.`, `agent 下次给${name}写会更像你。`)}</span>
  </div>
  return <form className="message-voice editing" aria-label={phrasing("How I'd say it", "我会这么说")} onSubmit={(e) => {
    e.preventDefault()
    void run(() => write("voice", "POST", { message: messageId, text: text.trim(), reason, note: note.trim() })).then((ok) => ok && setOpen(false))
  }}>
    <label className="voice-field"><span>{phrasing("How you'd say it", "你会怎么说")}</span>
      <textarea autoFocus rows={Math.max(3, text.split("\n").length + 1)} value={text} onChange={(e) => setText(e.target.value)} /></label>
    <div className="voice-field"><span>{phrasing("What was off", "哪里不对")}</span><ReasonChoice value={reason} onChange={setReason} /></div>
    {reason === "content" && <ContentNote />}
    <label className="voice-field"><span>{phrasing("Why (optional)", "为什么（可不填）")}</span>
      <input value={note} onChange={(e) => setNote(e.target.value)} placeholder={phrasing("e.g. We're on first-name terms", "比如：我们平时不这么客气")} /></label>
    {error != null && <ErrorNotice error={error} />}
    <div className="voice-actions">
      <Button type="submit" className="primary" disabled={busy || !text.trim() || text.trim() === original.trim()}>{phrasing("Save", "记下来")}</Button>
      <Button className="subtle" disabled={busy} onClick={() => { setOpen(false); setError(undefined) }}>{phrasing("Cancel", "取消")}</Button>
      <small className="muted">{phrasing("Kept only on this computer.", "只存在你电脑上。")}</small>
    </div>
  </form>
}

/** On a person's page: what you reworded for them, to remove one by one or all at once. */
export function VoiceCorrections({ id, name, ghost }: { id: string; name: string; ghost: boolean }) {
  const { phrasing, locale } = useStrings()
  const refresh = useRefresh()
  const list = useVoice(id)
  const [clearing, setClearing] = useState(false)
  const [error, setError] = useState<unknown>()
  const items = list.data ?? []
  if (!ghost && !items.length) return null
  const when = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" })
  const remove = (vc: VoiceCorrection) => { setError(undefined); void write(`voice/${encodeURIComponent(vc.id)}`, "DELETE").then(refresh, setError) }
  return <section className="panel voice-corrections" aria-labelledby="voice-corrections">
    <h3 id="voice-corrections">{phrasing("How you reworded things", "你改过的说法")}{items.length > 0 && <span className="nav-count">{items.length}</span>}
      {items.length > 0 && <Button className="subtle ml-auto" onClick={() => setClearing(true)}><Trash2 size={13} />{phrasing("Delete all", "全部删除")}</Button>}</h3>
    <p className="plain-row muted">{phrasing(`These stay on your computer only; they help the agent write to ${name} more like you.`, `这些只存在你电脑上，用来让 agent 给${name}写得更像你。`)}</p>
    {list.error != null && <div className="plain-row"><ErrorNotice error={list.error} /></div>}
    {list.isSuccess && !items.length && <p className="plain-row voice-empty">{phrasing("On a message sent as you, click “How I'd say it”, and the agent writes it your way next time.",
      "用你口吻发的消息，点「我会这么说」，agent 下次就照着写。")}</p>}
    {items.length > 0 && <ul className="voice-list">{items.map((vc) => {
      const r = reasonName(vc.reason)
      return <li key={vc.id} className="voice-item" title={vc.id}>
        <VoiceDiff original={vc.original} text={vc.text} />
        <div className="voice-meta">
          {r && <span className="chip static">{phrasing(r[1], r[2])}</span>}
          {vc.kind === "content" && <span className="chip static content-kind">{phrasing("Facts, not voice", "内容问题，不学口吻")}</span>}
          <span>{phrasing(...sources[vc.source])}</span>
          <time dateTime={vc.created_at}>{when.format(new Date(vc.created_at))}</time>
          {vc.message_id && <a className="text-link" href={`#messages/${vc.message_id}`}>{phrasing("Message", "原消息")}</a>}
          <Button className="icon-button ml-auto" aria-label={phrasing(`Delete: ${vc.text}`, `删掉：${vc.text}`)} onClick={() => remove(vc)}><Trash2 size={13} /></Button>
        </div>
        {vc.note && <p className="voice-note">{vc.note}</p>}
      </li>
    })}</ul>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    {clearing && <Modal open onOpenChange={(o) => !o && setClearing(false)} title={phrasing(`Delete all ${items.length} for ${name}?`, `删除${name}的全部 ${items.length} 条？`)} footer={<>
      <Button onClick={() => setClearing(false)}>{phrasing("Keep", "不删了")}</Button>
      <Button className="danger" onClick={() => void write(`voice?contact=${encodeURIComponent(id)}&confirm=1`, "DELETE").then(async () => { setClearing(false); await refresh() }, setError)}>
        <Trash2 size={14} />{phrasing("Delete all", "全部删除")}</Button></>}>
      <p>{phrasing(`The agent stops following how you reworded things for ${name}. Messages and rules stay as they are.`, `agent 不再照着你给${name}改过的说法写。消息和规矩不受影响。`)}</p>
    </Modal>}
  </section>
}
