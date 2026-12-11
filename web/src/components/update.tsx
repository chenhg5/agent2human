// A new a2h version (GET /api/meta reads the cached check; it never goes to the
// network): a slim note under the top bar that covers nothing. The web does not
// update; the agent runs `a2h self-update` after asking the user, so the note
// gives the sentence to say. Closing it hides it for that version (this browser).
import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowUpRight, Check, Copy, Sparkles, X } from "lucide-react"
import { api } from "../api"
import { useStrings } from "../strings"

export type Meta = { version: string; latest?: string; update_available: boolean; highlights?: string; url?: string; checked_at?: string }

const KEY = "a2h-update-dismissed"
const readDismissed = () => { try { return localStorage.getItem(KEY) ?? "" } catch { return "" } }
const v = (s?: string) => !s ? "" : s.startsWith("v") ? s : `v${s}`

export function UpdateBanner() {
  const { phrasing } = useStrings()
  const meta = useQuery({ queryKey: ["meta"], staleTime: 10 * 60 * 1000, retry: false, queryFn: ({ signal }) => api<Meta>("meta", signal) })
  const [dismissed, setDismissed] = useState(readDismissed)
  const [copied, setCopied] = useState(false)
  const m = meta.data
  if (!m?.update_available || !m.latest || dismissed === m.latest) return null
  const say = phrasing("Update a2h", "更新 a2h")
  const close = () => { try { localStorage.setItem(KEY, m.latest!) } catch { /* private mode: hidden for this visit only */ } setDismissed(m.latest!) }
  const copy = () => navigator.clipboard?.writeText(say).then(() => { setCopied(true); setTimeout(() => setCopied(false), 1600) }, () => undefined)
  return <div className="update-banner" role="status" aria-label={phrasing("New version", "新版本")}>
    <Sparkles size={14} aria-hidden="true" className="update-mark" />
    <p><b>{phrasing(`a2h ${v(m.latest)} is out`, `有新版本 ${v(m.latest)}`)}</b><span className="muted">{phrasing(` (you have ${v(m.version)})`, `（当前 ${v(m.version)}）`)}</span>
      {m.highlights && <span className="update-highlights">{phrasing(": ", "：")}{m.highlights}</span>}</p>
    <span className="update-say"><span className="muted">{phrasing("Tell your agent", "在对话里跟 agent 说")}</span>
      <q>{say}</q>
      <button type="button" className="plain-icon" aria-label={copied ? phrasing("Copied", "已复制") : phrasing(`Copy “${say}”`, `复制「${say}」`)} title={phrasing("Copy", "复制")} onClick={copy}>{copied ? <Check size={13} /> : <Copy size={13} />}</button></span>
    {m.url && <a className="update-notes" href={m.url} target="_blank" rel="noreferrer noopener">{phrasing("Release notes", "发布说明")}<ArrowUpRight size={12} aria-hidden="true" /></a>}
    <button type="button" className="plain-icon update-close" aria-label={phrasing("Dismiss for this version", "这个版本不再提醒")} title={phrasing("Dismiss", "关掉")} onClick={close}><X size={14} /></button>
  </div>
}
