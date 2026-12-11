// Message formats on the Rules page (docs/policy.md, Message formats; docs/api.md /api/formats).
// A format names the parts of a kind of message; a2h renders them as a Lark card,
// Slack blocks or plain text. Here: the list, a format's editor with a live preview
// drawn like each platform, where it is used, and slot inputs reused by Try a message.
import { lazy, Suspense, useEffect, useState, type ComponentProps } from "react"
import { useQuery } from "@tanstack/react-query"
import { api } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { useContacts, useGroups, useRefresh, useRoles, useTags, write } from "./live"
import { usePlatformLabel } from "./platforms"

export type SlotKind = "line" | "text" | "list" | "ask" | "links" | "fields"
export type Slot = { id: string; label: string; kind: SlotKind; required?: boolean; max_chars?: number; max_items?: number }
export type Look = { header_color?: string; fold?: string[] }
export type FormatDef = { id: string; name: string; description?: string; slots: Slot[]; look?: Record<string, Look | null>; example?: Record<string, unknown> }
export type Format = FormatDef & { used_by: string[] }

/** The formats a2h installs (a2h init); they are copied before being changed. */
export const builtinFormats = ["weekly_report", "announcement", "decision", "incident", "meeting_notes", "plain"]
export const isBuiltin = (id: string) => builtinFormats.includes(id)

export const useFormats = () => useQuery({ queryKey: ["formats"], queryFn: ({ signal }) => api<Format[]>("formats", signal) })

export const kindNames: Record<SlotKind, [string, string]> = {
  line: ["One line", "一句话"], text: ["Paragraph", "一段话"], list: ["List", "列表"], ask: ["Question", "提问"], links: ["Links", "链接"], fields: ["Key–value", "键值"],
}
export const itemKinds: SlotKind[] = ["list", "links", "fields"]
export const charKinds: SlotKind[] = ["line", "text", "list"]
// Lark card header templates (docs/policy.md), drawn roughly as Lark shows them.
export const larkColors: Record<string, string> = {
  blue: "#3370ff", wathet: "#4fb3ff", turquoise: "#13c2c2", green: "#34c724", yellow: "#e6b300", orange: "#ff8800", red: "#f54a45",
  carmine: "#e1255c", violet: "#b04cd9", purple: "#7f3bf5", indigo: "#4954e6", grey: "#8f959e", default: "",
}

export function useDebounced<T>(value: T, ms = 300) {
  const [v, setV] = useState(value)
  useEffect(() => { const t = setTimeout(() => setV(value), ms); return () => clearTimeout(t) }, [value, ms])
  return v
}

/** What a scope is called, in words. */
export function useScopeName() {
  const { phrasing } = useStrings()
  const roles = useRoles(), tags = useTags(), groups = useGroups(), contacts = useContacts(), platformLabel = usePlatformLabel()
  const scenarios = useQuery({ queryKey: ["scenarios"], queryFn: ({ signal }) => api<{ id: string; name: string }[]>("scenarios", signal) })
  return (scope: string) => {
    const [layer, ...rest] = scope.split(":"), id = rest.join(":")
    const audiences: Record<string, [string, string]> = { dm: ["All direct messages", "所有私聊"], group: ["All group chats", "所有群聊"], public: ["All public posts", "所有公开发布"] }
    if (layer === "global") return phrasing("Anywhere", "任何场合")
    if (layer === "audience") return phrasing(...(audiences[id] ?? [id, id]))
    if (layer === "role") return phrasing("Role · ", "角色 · ") + ((roles.data ?? []).find((r) => r.id === id)?.name ?? id)
    if (layer === "tag") return phrasing("Tag · ", "标签 · ") + id
    if (layer === "group") return phrasing("Chat · ", "群 · ") + ((groups.data ?? []).find((g) => g.id === id)?.name ?? id)
    if (layer === "contact") return (contacts.data ?? []).find((c) => c.id === id)?.name ?? id
    if (layer === "scenario") return phrasing("About · ", "场景 · ") + ((scenarios.data ?? []).find((s) => s.id === id)?.name ?? id)
    if (layer === "platform" || layer === "channel") return phrasing("Platform · ", "平台 · ") + platformLabel(id)
    if (layer === "familiarity" || layer === "attr" || layer === "locale") return `${layer} · ${id}`
    void tags
    return scope
  }
}

/** Every layer a format can be picked on. */
export function useScopeChoices() {
  const { phrasing } = useStrings()
  const roles = useRoles(), tags = useTags(), groups = useGroups(), contacts = useContacts(), platformLabel = usePlatformLabel()
  const scenarios = useQuery({ queryKey: ["scenarios"], queryFn: ({ signal }) => api<{ id: string; name: string }[]>("scenarios", signal) })
  const name = useScopeName()
  const platforms = [...new Set([...(contacts.data ?? []).flatMap((c) => c.accounts.map((a) => a.platform)), ...(groups.data ?? []).map((g) => g.platform).filter(Boolean) as string[], "lark", "slack"])]
  void platformLabel
  return [
    "audience:dm", "audience:group", "audience:public",
    ...platforms.map((p) => `platform:${p}`),
    ...(roles.data ?? []).map((r) => `role:${r.id}`),
    ...(tags.data ?? []).map((t) => `tag:${t.name}`),
    ...(groups.data ?? []).map((g) => `group:${g.id}`),
    ...(scenarios.data ?? []).map((s) => `scenario:${s.id}`),
    ...(contacts.data ?? []).map((c) => `contact:${c.id}`),
  ].map((id) => ({ id, name: id.startsWith("contact:") ? phrasing("Only for ", "只对 ") + name(id) : name(id) }))
}

export const pickFormat = (scope: string, id: string | null) => write(`layers/${encodeURIComponent(scope)}/knobs`, "PATCH", { format: { template: id } })

// ---------- slot values: the inputs for one slot, for an example or a draft ----------

type Ask = { question?: string; options?: string[]; deadline?: string }
const lines = (s: string) => s.split("\n").map((l) => l.trim()).filter(Boolean)
const toRaw = (kind: SlotKind, v: unknown): string => {
  if (v == null) return ""
  if (kind === "list") return (v as string[]).join("\n")
  if (kind === "links") return (v as { title: string; url: string }[]).map((l) => `${l.title} | ${l.url}`).join("\n")
  if (kind === "fields") return Object.entries(v as Record<string, string>).map(([k, x]) => `${k}: ${x}`).join("\n")
  return String(v)
}
const fromRaw = (kind: SlotKind, raw: string): unknown => {
  if (kind === "list") return lines(raw)
  if (kind === "links") return lines(raw).map((l) => { const [title, ...url] = l.split("|"); return { title: title.trim(), url: url.join("|").trim() } })
  if (kind === "fields") return Object.fromEntries(lines(raw).map((l) => { const i = l.search(/[:：]/); return i < 0 ? [l, ""] : [l.slice(0, i).trim(), l.slice(i + 1).trim()] }))
  return raw
}
const empty = (v: unknown): boolean => v == null || v === "" || (Array.isArray(v) && !v.length) || (typeof v === "object" && !Array.isArray(v) && !Object.values(v as object).some((x) => !empty(x)))
export const filledSlots = (values: Record<string, unknown>) => Object.fromEntries(Object.entries(values).filter(([, v]) => !empty(v)))

function SlotInput({ slot, value, onChange, problem }: { slot: Slot; value: unknown; onChange: (v: unknown) => void; problem?: string }) {
  const { phrasing } = useStrings()
  const [raw, setRaw] = useState(() => toRaw(slot.kind, value))
  const set = (r: string) => { setRaw(r); onChange(fromRaw(slot.kind, r)) }
  const label = <span className="slot-label">{slot.label}{slot.required && <i className="slot-required" aria-label={phrasing("required", "必填")}>*</i>}
    <small className="muted">{phrasing(...kindNames[slot.kind])}</small></span>
  const count = slot.kind === "line" || slot.kind === "text" ? Array.from(raw).length : itemKinds.includes(slot.kind) ? lines(raw).length : 0
  const limit = slot.kind === "line" || slot.kind === "text" ? slot.max_chars : slot.max_items
  const meter = limit ? <small className={`slot-meter ${count > limit ? "over" : ""}`}>{count}/{limit}</small> : null
  const placeholder: Partial<Record<SlotKind, [string, string]>> = {
    list: ["One item per line", "一行一条"], links: ["Title | https://… — one per line", "标题 | https://…，一行一个"], fields: ["Name: value — one per line", "名称：值，一行一对"],
  }
  if (slot.kind === "ask") {
    const a = (value ?? {}) as Ask
    const set2 = (patch: Ask) => onChange({ ...a, ...patch })
    return <fieldset className={`slot-input ask ${problem ? "has-problem" : ""}`}><legend>{label}</legend>
      <input aria-label={phrasing(`${slot.label}: question`, `${slot.label}：问题`)} placeholder={phrasing("The question", "要问的问题")} value={a.question ?? ""} onChange={(e) => set2({ question: e.target.value })} />
      <textarea rows={2} aria-label={phrasing(`${slot.label}: options`, `${slot.label}：选项`)} placeholder={phrasing("Options, one per line", "选项，一行一个")} value={(a.options ?? []).join("\n")} onChange={(e) => set2({ options: e.target.value.split("\n") })} />
      <input aria-label={phrasing(`${slot.label}: deadline`, `${slot.label}：截止`)} placeholder={phrasing("By when", "什么时候之前")} value={a.deadline ?? ""} onChange={(e) => set2({ deadline: e.target.value })} />
      {problem && <small className="slot-problem" role="note">{problem}</small>}
    </fieldset>
  }
  return <label className={`slot-input ${problem ? "has-problem" : ""}`}>
    <span className="slot-head">{label}{meter}</span>
    {slot.kind === "line" ? <input value={raw} onChange={(e) => set(e.target.value)} />
      : <textarea rows={slot.kind === "text" ? 3 : Math.max(2, raw.split("\n").length)} value={raw} placeholder={placeholder[slot.kind] ? phrasing(...placeholder[slot.kind]!) : undefined} onChange={(e) => set(e.target.value)} />}
    {problem && <small className="slot-problem" role="note">{problem}</small>}
  </label>
}

/** One input per slot; problems from a check are shown under their slot. */
export function SlotInputs({ format, values, onChange, problems = {} }: { format: FormatDef; values: Record<string, unknown>; onChange: (v: Record<string, unknown>) => void; problems?: Record<string, string> }) {
  return <div className="slot-inputs">{format.slots.map((s) => <SlotInput key={`${format.id}:${s.id}:${s.kind}`} slot={s} value={values[s.id]} problem={problems[s.id]}
    onChange={(v) => onChange({ ...values, [s.id]: v })} />)}</div>
}

// ---------- picking a format for a person or a chat ----------

/** The format in effect for a person or chat (from their settings), and a dialog to change it. */
export function FormatPickDialog({ name, targets, current, from, ghost, onClose }: {
  name: string; targets: { scope: string; label: string }[]; current?: string; from?: string; ghost: boolean; onClose: () => void
}) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const formats = useFormats()
  const [scope, setScope] = useState(targets[0].scope)
  const [choice, setChoice] = useState(current ?? "")
  const [error, setError] = useState<unknown>()
  const save = async (v: string | null) => { setError(undefined); try { await pickFormat(scope, v); await refresh(); onClose() } catch (e) { setError(e) } }
  const currentName = formats.data?.find((f) => f.id === current)?.name
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`Message format for ${name}`, `给${name}的消息格式`)} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={choice === (current ?? "")} onClick={() => void save(choice || null)}>{phrasing("Save", "保存")}</Button></>}>
    <p className="muted">{currentName ? phrasing(`Now ${currentName}${from ? `, from ${from}` : ""}.`, `现在用「${currentName}」${from ? `，来自「${from}」` : ""}。`) : phrasing("Now none: messages are plain text.", "现在不用格式，消息是普通正文。")}</p>
    {ghost && <p className="notice field-note" role="note">{phrasing("Messages to them are written in your voice, and those never use a format.", "给 TA 的消息用你口吻代发，代发时不用格式。")}</p>}
    {targets.length > 1 && <div className="edit-field"><span>{phrasing("Change it for", "改在哪")}</span>
      <div className="segments" role="group" aria-label={phrasing("Change it for", "改在哪")}>
        {targets.map((t) => <Button key={t.scope} aria-pressed={scope === t.scope} onClick={() => setScope(t.scope)}>{t.label}</Button>)}</div></div>}
    <div className="signing-choices format-choices" role="radiogroup" aria-label={phrasing("Format", "格式")}>
      <label className={`signing-choice ${choice === "" ? "chosen" : ""}`}><input type="radio" name="format-pick" checked={choice === ""} onChange={() => setChoice("")} />
        <span><b>{phrasing("No format", "不用格式")}</b><small>{phrasing("Plain text, as the agent writes it.", "agent 照常写正文。")}</small></span></label>
      {(formats.data ?? []).map((f) => <label key={f.id} className={`signing-choice ${choice === f.id ? "chosen" : ""}`}>
        <input type="radio" name="format-pick" checked={choice === f.id} onChange={() => setChoice(f.id)} />
        <span><b>{f.name}{isBuiltin(f.id) && <small className="chip static builtin-chip">{phrasing("Built in", "内置")}</small>}</b>
          <small>{f.slots.map((s) => s.label).join(" · ")}</small></span></label>)}
    </div>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

// The editor and the previews load on demand, so the first screen stays small.
const editor = () => import("./format-editor")
const LazyDetail = lazy(() => editor().then((m) => ({ default: m.FormatDetail })))
const LazyPreview = lazy(() => editor().then((m) => ({ default: m.FormatPreview })))
const LazyNew = lazy(() => editor().then((m) => ({ default: m.NewFormatDialog })))
export function FormatDetail(props: ComponentProps<typeof LazyDetail>) { return <Suspense fallback={null}><LazyDetail {...props} /></Suspense> }
export function FormatPreview(props: ComponentProps<typeof LazyPreview>) { return <Suspense fallback={null}><LazyPreview {...props} /></Suspense> }
export function NewFormatDialog(props: ComponentProps<typeof LazyNew>) { return <Suspense fallback={null}><LazyNew {...props} /></Suspense> }
