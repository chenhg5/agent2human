import { useRef, useState, type KeyboardEvent, type ReactNode } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { ImageUp, Trash2, X } from "lucide-react"
import { api, type Clearance, type Contact, type Familiarity } from "../api"
import { familiarityName, useStrings } from "../strings"
import { type Catalog, ErrorNotice } from "./common"
import { bumpAvatar, Button, ContextSelect, LevelPicker } from "./ui"

type Edit = {
  name: string; title: string; org: string; locale: string; notes: string
  primary_role: string; familiarity: string; reports_to: string; clearance: string
  aliases: string[]; responsibilities: string[]
}
export type SaveResult = { changed: boolean; policy_version?: { id: string } | null }

const familiarities: Familiarity[] = ["stranger", "acquaintance", "familiar", "close"]
const clearances: Clearance[] = ["public", "internal", "confidential", "restricted"]

function formOf(contact: Contact): Edit {
  const ownClearance = (contact.knobs?.clearance as string | undefined) ?? ""
  return {
    name: contact.name, title: contact.title ?? "", org: contact.org ?? "", locale: contact.locale ?? "", notes: contact.notes ?? "",
    primary_role: contact.primary_role ?? "", familiarity: contact.familiarity ?? "", reports_to: contact.reports_to ?? "",
    clearance: ownClearance, aliases: contact.aliases, responsibilities: contact.responsibilities,
  }
}

/** Only the fields that changed, so one save is one small policy change. */
function changes(before: Edit, after: Edit) {
  const out: Record<string, unknown> = {}
  for (const key of Object.keys(after) as (keyof Edit)[]) {
    const a = after[key], b = before[key]
    if (Array.isArray(a) ? a.join("\n") !== (b as string[]).join("\n") : (a as string).trim() !== (b as string)) out[key] = Array.isArray(a) ? a : (a as string).trim()
  }
  return out
}

export function ContactEditor({ contact, data, onDone }: { contact: Contact; data: Catalog; onDone: (result?: SaveResult) => void }) {
  const { phrasing, t } = useStrings()
  const queryClient = useQueryClient()
  const initial = useRef(formOf(contact)).current
  const [form, setForm] = useState(initial)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<unknown>()
  const set = <K extends keyof Edit>(key: K, value: Edit[K]) => setForm((before) => ({ ...before, [key]: value }))
  const changed = changes(initial, form)
  const dirty = Object.keys(changed).length > 0

  async function save() {
    if (!dirty) { onDone(); return }
    setSaving(true)
    setError(undefined)
    try {
      const result = await api<SaveResult>(`contacts/${encodeURIComponent(contact.id)}`, undefined, changed, "PATCH")
      await queryClient.invalidateQueries()
      onDone(result)
    } catch (error) {
      setError(error)
      setSaving(false)
    }
  }
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === "Escape" && !event.defaultPrevented) { event.preventDefault(); onDone() }
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) { event.preventDefault(); void save() }
  }
  const people = data.contacts.filter((other) => other.id !== contact.id).map(({ id, name }) => ({ id, name }))
  return <form className="contact-editor" aria-label={phrasing(`Edit ${contact.name}`, `编辑${contact.name}`)} onKeyDown={onKeyDown}
    onSubmit={(event) => { event.preventDefault(); void save() }}>
    <AvatarField contact={contact} />
    <section className="panel edit-group" role="group" aria-labelledby="edit-basics">
      <h3 id="edit-basics">{phrasing("Basics", "基本信息")}</h3>
      <Field label={phrasing("Name", "名字")}><input required value={form.name} onChange={(e) => set("name", e.target.value)} autoFocus /></Field>
      <Field label={phrasing("Title", "职位")}><input value={form.title} onChange={(e) => set("title", e.target.value)} /></Field>
      <Field label={phrasing("Organization", "公司")}><input value={form.org} onChange={(e) => set("org", e.target.value)} /></Field>
      <Field label={t("locale")}><input value={form.locale} placeholder={phrasing("Policy default, e.g. en-US", "跟随策略，例如 zh-CN")} onChange={(e) => set("locale", e.target.value)} /></Field>
      <Field label={t("notes")}><textarea rows={3} value={form.notes} onChange={(e) => set("notes", e.target.value)} /></Field>
    </section>
    <section className="panel edit-group" role="group" aria-labelledby="edit-relationship">
      <h3 id="edit-relationship">{phrasing("Relationship", "关系")}</h3>
      <Field label={phrasing("Primary role", "主角色")} select>
        <ContextSelect label={phrasing("Primary role", "主角色")} empty={phrasing("None", "无")} value={form.primary_role}
          choices={data.roles.map(({ id, name }) => ({ id, name }))} onChange={(value) => set("primary_role", value)} />
      </Field>
      <Field label={t("familiarity")} select>
        <LevelPicker label={t("familiarity")} unset={phrasing("Not set", "未设置")} value={form.familiarity}
          levels={familiarities.map((id) => ({ id, name: t(familiarityName(id)) }))} onChange={(value) => set("familiarity", value)} />
      </Field>
      <Field label={t("reportsTo")} select>
        <ContextSelect label={t("reportsTo")} empty={phrasing("Nobody", "无")} value={form.reports_to} choices={people} onChange={(value) => set("reports_to", value)} />
      </Field>
      <Field label={t("clearance")} select>
        <LevelPicker label={t("clearance")} unset={phrasing("From the role", "跟随角色")} value={form.clearance} implied={contact.clearance}
          levels={clearances.map((id) => ({ id, name: t(id) }))} onChange={(value) => set("clearance", value)} />
      </Field>
      {form.clearance && clearances.indexOf(form.clearance as Clearance) > clearances.indexOf((initial.clearance || contact.clearance) as Clearance) &&
        <p className="notice field-note" role="note">{phrasing("Raising clearance lets the agent share more with this person. Make sure that is right.", "调高知悉级别后，agent 能对这个人说得更多。请确认这是对的。")}</p>}
    </section>
    <section className="panel edit-group" role="group" aria-labelledby="edit-names">
      <h3 id="edit-names">{phrasing("How people refer to them", "称呼与职责")}</h3>
      <Field label={t("aliases")}><TagInput label={t("aliases")} values={form.aliases} onChange={(values) => set("aliases", values)} /></Field>
      <Field label={t("responsibilities")}><TagInput label={t("responsibilities")} values={form.responsibilities} onChange={(values) => set("responsibilities", values)} /></Field>
    </section>
    {error != null && <ErrorNotice error={error} />}
    <div className="editor-actions">
      <span className="muted">{phrasing("Saving creates a new policy version. ⌘↵ saves, Esc cancels.", "保存会生成新的策略版本。⌘↵ 保存，Esc 取消。")}</span>
      <Button onClick={() => onDone()} disabled={saving}>{phrasing("Cancel", "取消")}</Button>
      <Button type="submit" className="primary" disabled={saving || !dirty || !form.name.trim()}>{saving ? phrasing("Saving…", "正在保存…") : phrasing("Save", "保存")}</Button>
    </div>
  </form>
}

function Field({ label, children, select = false }: { label: string; children: ReactNode; select?: boolean }) {
  // A select labels itself (aria-label); other inputs are labelled by wrapping.
  return select ? <div className="edit-field"><span>{label}</span>{children}</div>
    : <label className="edit-field"><span>{label}</span>{children}</label>
}

function TagInput({ label, values, onChange }: { label: string; values: string[]; onChange: (values: string[]) => void }) {
  const { phrasing } = useStrings()
  const [draft, setDraft] = useState("")
  const add = () => {
    const parts = draft.split(/[,，、\n]/).map((part) => part.trim()).filter((part) => part && !values.includes(part))
    if (parts.length) onChange([...values, ...parts])
    setDraft("")
  }
  return <div className="tag-input">
    {values.map((value) => <span className="chip" key={value}>{value}
      <button type="button" aria-label={phrasing(`Remove ${value}`, `删除${value}`)} onClick={() => onChange(values.filter((item) => item !== value))}><X size={11} /></button>
    </span>)}
    <input aria-label={phrasing(`Add to ${label}`, `添加${label}`)} placeholder={phrasing("Type and press Enter", "输入后按回车")} value={draft}
      onChange={(event) => setDraft(event.target.value)} onBlur={add}
      onKeyDown={(event) => {
        if (event.key === "Enter" && !event.metaKey && !event.ctrlKey) { event.preventDefault(); add() }
        if (event.key === "Backspace" && !draft && values.length) onChange(values.slice(0, -1))
      }} />
  </div>
}

function AvatarField({ contact }: { contact: Contact }) {
  const { phrasing } = useStrings()
  const queryClient = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  async function send(file?: File) {
    setBusy(true)
    setError(undefined)
    try {
      const path = `/api/contacts/${encodeURIComponent(contact.id)}/avatar`
      const response = await fetch(path, file ? { method: "PUT", body: file, credentials: "same-origin", headers: { "Content-Type": file.type || "application/octet-stream" } }
        : { method: "DELETE", credentials: "same-origin" })
      const result = await response.json()
      if (!response.ok) throw Object.assign(new Error(result.message), { code: result.error, suggestion: result.suggestion })
      bumpAvatar(contact.id)
      await queryClient.invalidateQueries({ queryKey: ["contacts"] })
    } catch (error) {
      setError(error)
    } finally {
      setBusy(false)
      if (input.current) input.current.value = ""
    }
  }
  return <div className="avatar-field">
    <div>
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => input.current?.click()} disabled={busy}><ImageUp size={14} />{contact.has_avatar ? phrasing("Change photo", "换头像") : phrasing("Add photo", "上传头像")}</Button>
        {contact.has_avatar && <Button className="subtle" onClick={() => void send()} disabled={busy}><Trash2 size={14} />{phrasing("Remove", "移除")}</Button>}
      </div>
      <p className="muted field-hint">{phrasing("PNG, JPEG or WebP, up to 256 KB. Kept on this computer only; saved right away.", "PNG、JPEG 或 WebP，不超过 256 KB。只存在本机，选好就保存。")}</p>
      <input ref={input} type="file" accept="image/png,image/jpeg,image/webp" hidden aria-label={phrasing("Choose a photo", "选择头像")}
        onChange={(event) => { const file = event.target.files?.[0]; if (file) void send(file) }} />
      {error != null && <ErrorNotice error={error} />}
    </div>
  </div>
}
