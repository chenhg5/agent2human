// How messages to a person or chat are signed: as the agent, as you with the
// important ones shown to you first, or as you without review (docs/api.md,
// identity_mode). Turning ghostwriting on is confirmed with the dry run's warning.
// Also: how you usually talk to them (style examples), which ghostwriting follows.
import { useEffect, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Plus, Trash2 } from "lucide-react"
import { api } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { useRefresh, write, type Source } from "./live"

export type IdentityMode = "agent" | "as_user" | "as_user_direct"
export const modeNames: Record<IdentityMode, [string, string]> = {
  agent: ["Signed as the agent", "署名 agent"],
  as_user: ["As you; important ones come to you first", "代你发，重要的先给你看"],
  as_user_direct: ["As you, without review", "代你发，不用审核"],
}
export const modeHelp: Record<IdentityMode, [string, string]> = {
  agent: ["Messages say they come from your agent where the platform allows a footer.", "平台允许时，消息带上「由 agent 代发」之类的署名。"],
  as_user: ["Written the way you write to them, with no footer. Bad news, push-back, apologies, decisions and anything about promises, money, people or sensitive topics wait for you.",
    "用你平时跟 TA 说话的样子写，不带署名。坏消息、推回、道歉、请对方拍板，以及涉及承诺、钱、人事或敏感内容的，先给你过目。"],
  as_user_direct: ["Written the way you write to them, with no footer, and sent without coming to you first.", "用你平时跟 TA 说话的样子写，不带署名，直接发出，不先给你过目。"],
}

/** The identity mode set on a contact or chat (their own layer only), or agent. */
export function identityMode(knobs?: Record<string, unknown>): IdentityMode {
  const mode = (knobs?.identity as { mode?: string } | undefined)?.mode
  return mode === "as_user" || mode === "as_user_direct" ? mode : "agent"
}

type ApproveRule = { person?: string; group?: string; rule_id: string; text: string; kind?: string; source?: Source }
type DryRun = { warnings?: string[]; still_approve?: ApproveRule[]; details?: { warnings?: string[]; still_approve?: ApproveRule[] } }

// Warnings come as "code: text"; the user sees the text.
const plain = (w: string) => w.replace(/^[a-z_]+: /, "")

export function SigningDialog({ kind, id, name, mode, start, onClose }: { kind: "contacts" | "groups"; id: string; name: string; mode: IdentityMode; start?: IdentityMode; onClose: () => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [choice, setChoice] = useState<IdentityMode>(start ?? mode)
  const [preview, setPreview] = useState<{ warnings: string[]; approve: ApproveRule[] }>()
  const [alsoOff, setAlsoOff] = useState<string[]>([])
  const [error, setError] = useState<unknown>()
  const [busy, setBusy] = useState(false)
  const path = `${kind}/${encodeURIComponent(id)}`
  const ghost = choice !== "agent"
  useEffect(() => {
    setPreview(undefined); setAlsoOff([]); setError(undefined)
    if (choice === mode || !ghost) return
    write<DryRun>(path, "PATCH", { identity_mode: choice }, true).then((r) => {
      const warnings = (r.warnings ?? r.details?.warnings ?? []).filter((w) => !w.startsWith("still_approve:")).map(plain)
      setPreview({ warnings, approve: r.still_approve ?? r.details?.still_approve ?? [] })
    }, setError)
  }, [choice, mode, ghost, path])
  const save = async () => {
    setBusy(true); setError(undefined)
    try {
      await write(ghost ? `${path}?confirm=1` : path, "PATCH", { identity_mode: choice })
      for (const rule of alsoOff) await write(`people/${encodeURIComponent(id)}/rules/${encodeURIComponent(rule)}/off?confirm=1`, "POST")
      await refresh(); onClose()
    } catch (e) { setError(e) } finally { setBusy(false) }
  }
  const sourceName = (s?: Source) => !s ? "" : s.layer === "contact" ? phrasing("only for them", "只对 TA") : s.layer === "global" ? phrasing("anywhere", "任何场合") : s.name
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`How messages to ${name} are signed`, `给${name}的消息怎么署名`)} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button>
    <Button className={ghost && choice !== mode ? "danger" : "primary"} disabled={busy || choice === mode || (ghost && !preview)} onClick={() => void save()}>
      {ghost && choice !== mode ? phrasing("Yes, send as me", "确定，代我发") : phrasing("Save", "保存")}</Button></>}>
    <div className="signing-choices" role="radiogroup" aria-label={phrasing("Signing", "署名")}>
      {(Object.keys(modeNames) as IdentityMode[]).map((m) => <label key={m} className={`signing-choice ${choice === m ? "chosen" : ""}`}>
        <input type="radio" name="signing" value={m} checked={choice === m} onChange={() => setChoice(m)} />
        <span><b>{phrasing(...modeNames[m])}</b><small>{phrasing(...modeHelp[m])}</small></span></label>)}
    </div>
    {preview && <div className="notice warning-note" role="note">{preview.warnings.map((w) => <p key={w}>{w}</p>)}</div>}
    {preview && preview.approve.length > 0 && <fieldset className="still-approve">
      <legend>{kind === "contacts" ? phrasing("These rules still send messages to you first. Turn them off for them too?", "这些「要你先过目」的规矩还在生效。要不要对 TA 也关掉？")
        : phrasing("These rules still send messages in this chat to you first; change them on the Rules page.", "这些「要你先过目」的规矩在这个群里还会生效；要改的话去「规矩」页面。")}</legend>
      {preview.approve.map((r) => kind === "contacts" ? <label key={r.rule_id} className="check-row">
        <input type="checkbox" checked={alsoOff.includes(r.rule_id)} onChange={(e) => setAlsoOff(e.target.checked ? [...alsoOff, r.rule_id] : alsoOff.filter((x) => x !== r.rule_id))} />
        <span>{r.text}{r.source && <small className="muted"> · {sourceName(r.source)}</small>}</span>
        <small className="muted ml-auto">{phrasing("Turn off for them too", "对 TA 也关掉")}</small></label>
        : <p key={r.rule_id} className="check-row"><span>{r.text}{r.source && <small className="muted"> · {sourceName(r.source)}</small>}</span></p>)}
    </fieldset>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

type Example = { id: string; contact?: string; text: string; created_at: string }

/** How you usually talk to them: examples ghostwriting follows. */
export function VoiceExamples({ id, name, ghost }: { id: string; name: string; ghost: boolean }) {
  const { phrasing } = useStrings()
  const path = `style?contact=${encodeURIComponent(id)}`
  const style = useQuery({ queryKey: [path], queryFn: ({ signal }) => api<{ examples: Example[] }>(path, signal) })
  const refresh = useRefresh()
  const [text, setText] = useState("")
  const [error, setError] = useState<unknown>()
  const mine = (style.data?.examples ?? []).filter((e) => e.contact === id)
  const add = async () => {
    setError(undefined)
    try { await write("style/examples", "POST", { text: text.trim(), contact: id }); setText(""); await refresh() } catch (e) { setError(e) }
  }
  return <section className="panel voice-examples" aria-labelledby="voice-examples">
    <h3 id="voice-examples">{phrasing(`How you usually talk to ${name}`, `你平时怎么跟${name}说话`)}</h3>
    <p className="plain-row muted">{ghost
      ? phrasing("Messages sent as you follow these: paste a few things you have actually written to them.", "代你发的消息会照着这些写：贴几句你真的跟 TA 说过的话，代笔会更像你。")
      : phrasing("Used when messages to them are sent as you: paste a few things you have actually written to them.", "代你发消息时会照着这些写：贴几句你真的跟 TA 说过的话，代笔会更像你。")}</p>
    {mine.map((e) => <div className="plain-row example-row" key={e.id}><q>{e.text}</q>
      <Button className="icon-button" aria-label={phrasing(`Remove: ${e.text}`, `删掉：${e.text}`)} onClick={() => void write(`style/examples/${encodeURIComponent(e.id)}`, "DELETE").then(refresh, setError)}><Trash2 size={13} /></Button></div>)}
    {style.isSuccess && !mine.length && <p className="plain-row muted">{phrasing("No examples for them yet.", "还没有跟 TA 说话的样例。")}</p>}
    <div className="plain-row example-add">
      <input aria-label={phrasing("Something you wrote to them", "一句你跟 TA 说过的话")} placeholder={phrasing("e.g. Got it, I'll look tonight", "比如：收到，我今晚看下")} value={text}
        onChange={(e) => setText(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter" && text.trim()) void add() }} />
      <Button disabled={!text.trim()} onClick={() => void add()}><Plus size={13} />{phrasing("Add", "加上")}</Button>
    </div>
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
  </section>
}
