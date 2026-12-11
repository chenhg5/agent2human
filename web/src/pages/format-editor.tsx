// The message format editor and previews (loaded on demand from formats.tsx): a format's
// page on the Rules page, its parts, how it looks on Lark, where it is used, and the
// rendered message drawn like Lark, like Slack, or as plain text.
import { useMemo, useRef, useState, type ReactNode } from "react"
import { useQueries, useQuery } from "@tanstack/react-query"
import { ArrowDown, ArrowUp, Braces, Check, ChevronDown, ChevronRight, Copy, GripVertical, LayoutTemplate, Plus, Trash2, X } from "lucide-react"
import { api, RequestError } from "../api"
import { useStrings } from "../strings"
import { Button, ContextSelect } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { useRefresh, write, type Members } from "./live"
import { charKinds, filledSlots, isBuiltin, itemKinds, kindNames, larkColors, pickFormat, SlotInputs, useDebounced, useFormats, useScopeChoices, useScopeName,
  type Format, type FormatDef, type Look, type Slot, type SlotKind } from "./formats"

type Preview = { channel: string; payload: unknown; text: string; format?: string }

// ---------- preview: drawn like Lark, like Slack, or plain ----------

type Platform = "lark" | "slack" | "text"
const platforms: [Platform, [string, string]][] = [["lark", ["Feishu / Lark", "飞书"]], ["slack", ["Slack", "Slack"]], ["text", ["Plain text", "纯文本"]]]

/** The rendered message for a format: saved (by id) or still being edited (def), with example or given slots. */
export function FormatPreview({ id, def, slots, title }: { id: string; def?: FormatDef; slots?: Record<string, unknown>; title?: ReactNode }) {
  const { phrasing } = useStrings()
  const [platform, setPlatform] = useState<Platform>("lark")
  const [json, setJson] = useState(false)
  const [copied, setCopied] = useState(false)
  const body = useDebounced(useMemo(() => JSON.stringify({ platform, ...(slots && { slots: filledSlots(slots) }), ...(def && { format: def }) }), [platform, slots, def]))
  const preview = useQuery<Preview>({
    queryKey: ["format-preview", id, body], placeholderData: (prev) => prev, staleTime: 60_000, retry: false,
    queryFn: ({ signal }) => api<Preview>(`formats/${encodeURIComponent(id)}/preview`, signal, JSON.parse(body)),
  })
  const p = preview.data as Preview | undefined
  const copy = async () => { try { await navigator.clipboard.writeText(JSON.stringify(p?.payload, null, 2)); setCopied(true); setTimeout(() => setCopied(false), 1500) } catch { /* no clipboard */ } }
  return <section className="format-preview" aria-label={phrasing("Preview", "预览")}>
    <div className="preview-bar">{title}
      <div className="segments" role="group" aria-label={phrasing("Platform", "平台")}>
        {platforms.map(([pl, label]) => <Button key={pl} aria-pressed={platform === pl} onClick={() => setPlatform(pl)}>{phrasing(...label)}</Button>)}</div>
      <Button className={`subtle ${json ? "active" : ""}`} aria-pressed={json} onClick={() => setJson(!json)}><Braces size={13} />{phrasing("JSON", "看 JSON")}</Button>
    </div>
    {preview.error != null && <ErrorNotice error={preview.error} />}
    {p && (json ? <div className="preview-json"><Button className="subtle preview-copy" onClick={() => void copy()}>{copied ? <Check size={13} /> : <Copy size={13} />}{copied ? phrasing("Copied", "已复制") : phrasing("Copy", "复制")}</Button>
      <pre tabIndex={0} aria-label={phrasing("Payload as JSON", "JSON 内容")}>{JSON.stringify(p.payload, null, 2)}</pre></div>
      : <div className={`preview-stage ${platform}`} aria-busy={preview.isFetching}>{platform === "lark" ? <LarkCard payload={p.payload} /> : platform === "slack" ? <SlackMessage payload={p.payload} /> : <pre className="preview-text">{p.text}</pre>}</div>)}
  </section>
}

/** A little Markdown: **bold** / *bold* (Slack), [text](url) / <url|text>, and "- " or "• " lists. */
function Md({ text }: { text: string }) {
  const inline = (s: string, key: number) => {
    const out: ReactNode[] = []
    const re = /\*\*([^*]+)\*\*|\*([^*\n]+)\*|\[([^\]]+)\]\(([^)]+)\)|<(https?:[^|>]+)\|([^>]+)>/g
    let at = 0, m: RegExpExecArray | null
    while ((m = re.exec(s))) {
      out.push(s.slice(at, m.index))
      out.push(m[1] ?? m[2] ? <b key={m.index}>{m[1] ?? m[2]}</b> : <a key={m.index} href={m[4] ?? m[5]} target="_blank" rel="noreferrer">{m[3] ?? m[6]}</a>)
      at = m.index + m[0].length
    }
    out.push(s.slice(at))
    return <span key={key}>{out}</span>
  }
  const blocks: ReactNode[] = []
  let list: string[] = []
  const flush = () => { if (list.length) blocks.push(<ul key={blocks.length}>{list.map((l, i) => <li key={i}>{inline(l, i)}</li>)}</ul>); list = [] }
  text.split("\n").forEach((l) => {
    const item = l.match(/^\s*(?:[-*•]|\d+\.)\s+(.*)$/)
    if (item) list.push(item[1])
    else { flush(); blocks.push(l.trim() ? <p key={blocks.length}>{inline(l, 0)}</p> : null) }
  })
  flush()
  return <>{blocks}</>
}

type LarkEl = { tag: string; content?: string; text?: { content?: string }; elements?: LarkEl[]; header?: { title?: { content?: string } }; expanded?: boolean; behaviors?: { default_url?: string }[]; type?: string }

function LarkElement({ el }: { el: LarkEl }) {
  const [open, setOpen] = useState(!!el.expanded)
  if (el.tag === "markdown" || el.tag === "div" || el.tag === "plain_text") return <div className="lark-md"><Md text={el.content ?? el.text?.content ?? ""} /></div>
  if (el.tag === "hr") return <hr />
  if (el.tag === "button") return <a className={`lark-button ${el.type === "primary" ? "primary" : ""}`} href={el.behaviors?.[0]?.default_url} target="_blank" rel="noreferrer">{el.text?.content}</a>
  if (el.tag === "collapsible_panel") return <div className={`lark-panel ${open ? "open" : ""}`}>
    <button type="button" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}{el.header?.title?.content}</button>
    {open && <div className="lark-panel-body">{(el.elements ?? []).map((e, i) => <LarkElement key={i} el={e} />)}</div>}</div>
  if (el.tag === "action" || el.tag === "column_set") return <div className="lark-actions">{(el.elements ?? (el as { actions?: LarkEl[] }).actions ?? []).map((e, i) => <LarkElement key={i} el={e} />)}</div>
  return <div className="lark-unknown">{el.tag}</div>
}

function LarkCard({ payload }: { payload: unknown }) {
  const { phrasing } = useStrings()
  const card = payload as { header?: { template?: string; title?: { content?: string } }; body?: { elements?: LarkEl[] }; elements?: LarkEl[] }
  const color = larkColors[card.header?.template ?? "default"]
  const els = card.body?.elements ?? card.elements ?? []
  // consecutive buttons sit in one row, as Lark lays them out
  const rows: (LarkEl | LarkEl[])[] = []
  els.forEach((e) => { const last = rows[rows.length - 1]; if (e.tag === "button") { if (Array.isArray(last)) last.push(e); else rows.push([e]) } else rows.push(e) })
  return <div className="lark-chat">
    <span className="chat-avatar lark" aria-hidden="true">a2h</span>
    <div className="min-w-0"><span className="chat-name">{phrasing("a2h agent", "a2h agent")}<small>{phrasing("Bot", "机器人")}</small></span>
      <article className="lark-card" aria-label={phrasing("Feishu card", "飞书卡片")}>
        {card.header?.title?.content && <header className={color ? "colored" : ""} data-color={card.header.template ?? "default"} style={color ? { ["--lark-c" as string]: color } : undefined}>{card.header.title.content}</header>}
        <div className="lark-body">{rows.map((r, i) => Array.isArray(r) ? <div key={i} className="lark-actions">{r.map((b, j) => <LarkElement key={j} el={b} />)}</div> : <LarkElement key={i} el={r} />)}</div>
      </article></div>
  </div>
}

type SlackBlock = { type: string; text?: { type?: string; text?: string }; fields?: { text?: string }[]; elements?: { type?: string; text?: string | { text?: string }; url?: string }[] }

function SlackMessage({ payload }: { payload: unknown }) {
  const { phrasing } = useStrings()
  const p = payload as { blocks?: SlackBlock[]; text?: string }
  return <div className="slack-chat" aria-label={phrasing("Slack message", "Slack 消息")}>
    <span className="chat-avatar slack" aria-hidden="true">a2h</span>
    <div className="min-w-0"><span className="chat-name">a2h agent<small>APP</small><time className="muted">{phrasing("now", "刚刚")}</time></span>
      {(p.blocks ?? []).length ? (p.blocks ?? []).map((b, i) => {
        if (b.type === "header") return <h4 key={i} className="slack-header">{b.text?.text}</h4>
        if (b.type === "section") return <div key={i} className="slack-section"><Md text={b.text?.text ?? ""} />
          {b.fields && <div className="slack-fields">{b.fields.map((f, j) => <div key={j}><Md text={f.text ?? ""} /></div>)}</div>}</div>
        if (b.type === "context") return <div key={i} className="slack-context">{(b.elements ?? []).map((e, j) => <span key={j}><Md text={typeof e.text === "string" ? e.text : e.text?.text ?? ""} /></span>)}</div>
        if (b.type === "divider") return <hr key={i} />
        if (b.type === "actions") return <div key={i} className="slack-actions">{(b.elements ?? []).map((e, j) => <a key={j} className="slack-button" href={e.url} target="_blank" rel="noreferrer">{typeof e.text === "string" ? e.text : e.text?.text}</a>)}</div>
        return <div key={i} className="lark-unknown">{b.type}</div>
      }) : <div className="slack-section"><Md text={p.text ?? ""} /></div>}
    </div></div>
}

// ---------- the format page on the Rules page ----------

/** Where a format is used and whom that reaches. */
function useReach(scopes: string[]) {
  const results = useQueries({ queries: scopes.map((s) => ({ queryKey: [`scopes/${encodeURIComponent(s)}/members`], queryFn: ({ signal }: { signal: AbortSignal }) => api<Members>(`scopes/${encodeURIComponent(s)}/members`, signal), retry: false })) })
  const people = new Set(results.flatMap((r) => r.data?.members.map((m) => m.id) ?? []))
  return { counts: results.map((r) => r.data?.count), people: people.size }
}

export function FormatDetail({ id, onOpen, onGone }: { id: string; onOpen: (id: string) => void; onGone: () => void }) {
  const { phrasing } = useStrings()
  const formats = useFormats()
  const f = formats.data?.find((x) => x.id === id)
  const [copying, setCopying] = useState(false)
  const [deleting, setDeleting] = useState(false)
  if (formats.error != null) return <ErrorNotice error={formats.error} />
  if (!f) return formats.isSuccess ? <p className="muted">{phrasing("This format no longer exists.", "这个格式已经不在了。")}</p> : null
  const builtin = isBuiltin(f.id)
  return <div className="format-page">
    <header className="layer-head"><span className="layer-icon big format" aria-hidden="true"><LayoutTemplate size={18} /></span><div className="min-w-0">
      <span className="source-kind format">{phrasing("Message format", "消息格式")}{builtin && <span className="chip static builtin-chip">{phrasing("Built in", "内置")}</span>}</span>
      <h2>{f.name}</h2>{f.description && <p className="muted">{f.description}</p>}</div>
      <div className="layer-actions">
        <Button className={builtin ? "primary" : ""} onClick={() => setCopying(true)}><Copy size={14} />{builtin ? phrasing("Copy to change", "复制一份再改") : phrasing("Copy", "复制")}</Button>
        <Button onClick={() => setDeleting(true)} aria-label={phrasing(`Delete ${f.name}`, `删除${f.name}`)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></div>
    </header>
    <UsedBy format={f} />
    {builtin ? <BuiltinView format={f} onCopy={() => setCopying(true)} /> : <FormatEditor key={f.id + JSON.stringify(f)} format={f} />}
    {copying && <CopyDialog format={f} onClose={(to) => { setCopying(false); if (to) onOpen(to) }} />}
    {deleting && <DeleteDialog format={f} onClose={(gone) => { setDeleting(false); if (gone) onGone() }} />}
  </div>
}

function UsedBy({ format }: { format: Format }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const name = useScopeName()
  const choices = useScopeChoices().filter((c) => !format.used_by.includes(c.id))
  const reach = useReach(format.used_by)
  const [error, setError] = useState<unknown>()
  const run = (p: Promise<unknown>) => { setError(undefined); p.then(refresh, setError) }
  return <section className="panel used-by" aria-labelledby="used-by">
    <h3 id="used-by">{phrasing("Where it's used", "用在哪儿")}
      {format.used_by.length > 0 && <span className="muted">{phrasing(`reaches ${reach.people} ${reach.people === 1 ? "person" : "people"}`, `会用到的有 ${reach.people} 人`)}</span>}</h3>
    {format.used_by.map((s, i) => <div key={s} className="plain-row used-row"><b>{name(s)}</b>
      <span className="muted">{reach.counts[i] !== undefined ? phrasing(`${reach.counts[i]} ${reach.counts[i] === 1 ? "person" : "people"}`, `${reach.counts[i]} 人`) : ""}</span>
      <Button className="icon-button ml-auto" aria-label={phrasing(`Stop using it on ${name(s)}`, `不再用在${name(s)}`)} onClick={() => run(pickFormat(s, null))}><X size={13} /></Button></div>)}
    {!format.used_by.length && <p className="plain-row muted">{phrasing("Not used anywhere yet. Pick a place below; messages there are then written in this format.", "还没用在任何地方。在下面选一处，发到那里的消息就按这个格式写。")}</p>}
    <div className="plain-row used-add"><ContextSelect label={phrasing("Use it on", "用在")} empty={phrasing("Use it on…", "加一处…")} value="" choices={choices}
      onChange={(scope) => scope && run(pickFormat(scope, format.id))} />
      <small className="muted">{phrasing("Messages written in your voice never use a format.", "用你口吻代发时不用格式。")}</small></div>
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
  </section>
}

function SlotSummary({ slot }: { slot: Slot }) {
  const { phrasing } = useStrings()
  const limits = [slot.max_chars && phrasing(`≤ ${slot.max_chars} chars`, `≤ ${slot.max_chars} 字`), slot.max_items && phrasing(`≤ ${slot.max_items} items`, `≤ ${slot.max_items} 条`)].filter(Boolean).join(" · ")
  return <li className="slot-summary"><b>{slot.label}</b><span className="chip static">{phrasing(...kindNames[slot.kind])}</span>
    {slot.required && <span className="chip static required">{phrasing("Required", "必填")}</span>}<small className="muted">{limits}</small></li>
}

function BuiltinView({ format, onCopy }: { format: Format; onCopy: () => void }) {
  const { phrasing } = useStrings()
  return <div className="format-work">
    <section className="panel format-structure" aria-labelledby="format-slots">
      <h3 id="format-slots">{phrasing("Parts", "格子")}<span className="muted">{format.slots.length}</span></h3>
      <ol className="slot-summaries">{format.slots.map((s) => <SlotSummary key={s.id} slot={s} />)}</ol>
      <p className="plain-row builtin-note">{phrasing("Built-in formats stay as a2h installs them. ", "内置格式保持 a2h 装好的样子。")}
        <button type="button" className="link-button" onClick={onCopy}>{phrasing("Copy it to make your own", "复制一份再改")}</button></p>
    </section>
    <FormatPreview id={format.id} title={<b>{phrasing("Preview with its example", "用示例内容预览")}</b>} />
  </div>
}

let slotSeq = 0
function FormatEditor({ format }: { format: Format }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const initial = useRef<FormatDef>({ id: format.id, name: format.name, description: format.description ?? "", slots: format.slots, look: format.look ?? {}, example: format.example ?? {} }).current
  const [def, setDef] = useState<FormatDef>(initial)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<unknown>()
  const [dragging, setDragging] = useState<number>()
  const dirty = JSON.stringify(def) !== JSON.stringify(initial)
  const lark = def.look?.lark ?? {}
  const setLark = (l: Look) => setDef({ ...def, look: { ...def.look, lark: { ...lark, ...l } } })
  const setSlot = (i: number, s: Partial<Slot>) => setDef({ ...def, slots: def.slots.map((x, j) => j === i ? { ...x, ...s } : x) })
  const move = (from: number, to: number) => {
    if (to < 0 || to >= def.slots.length || from === to) return
    const slots = [...def.slots]; const [s] = slots.splice(from, 1); slots.splice(to, 0, s); setDef({ ...def, slots })
  }
  const add = () => {
    let id = ""; do { id = `part_${def.slots.length + 1 + slotSeq++}` } while (def.slots.some((s) => s.id === id))
    setDef({ ...def, slots: [...def.slots, { id, label: phrasing("New part", "新格子"), kind: "text" }] })
  }
  const remove = (i: number) => {
    const s = def.slots[i]
    const example = { ...def.example }; delete example[s.id]
    setDef({ ...def, slots: def.slots.filter((_, j) => j !== i), example, look: { ...def.look, lark: { ...lark, fold: (lark.fold ?? []).filter((x) => x !== s.id) } } })
  }
  const save = async () => {
    setSaving(true); setError(undefined)
    try { await write(`formats/${encodeURIComponent(format.id)}`, "PATCH", { format: { ...def, example: filledSlots(def.example ?? {}) } }); await refresh() }
    catch (e) { setError(e); setSaving(false) }
  }
  const problems = error instanceof RequestError && Array.isArray((error.details as { problems?: unknown[] } | undefined)?.problems)
    ? (error.details as { problems: { path?: string; message: string }[] }).problems : []
  return <div className="format-work">
    <form className="format-editor" aria-label={phrasing(`Edit ${format.name}`, `编辑${format.name}`)} onSubmit={(e) => { e.preventDefault(); void save() }}>
      <section className="panel edit-group" role="group" aria-labelledby="format-about">
        <h3 id="format-about">{phrasing("About", "基本")}</h3>
        <label className="edit-field"><span>{phrasing("Name", "名字")}</span><input required value={def.name} onChange={(e) => setDef({ ...def, name: e.target.value })} /></label>
        <label className="edit-field"><span>{phrasing("What it's for", "说明")}</span><input value={def.description ?? ""} onChange={(e) => setDef({ ...def, description: e.target.value })} /></label>
      </section>
      <section className="panel edit-group" role="group" aria-labelledby="format-slots">
        <h3 id="format-slots">{phrasing("Parts", "格子")}<span className="muted">{phrasing("drag to reorder; the first one-line part is the card's title", "拖动排序；第一格是「一句话」时就是卡片标题")}</span></h3>
        <ol className="slot-rows">{def.slots.map((s, i) => <li key={s.id} className={`slot-row ${dragging === i ? "dragging" : ""}`} aria-label={s.label}
          onDragOver={(e) => { if (dragging !== undefined) { e.preventDefault(); if (dragging !== i) { move(dragging, i); setDragging(i) } } }}
          onDrop={(e) => { e.preventDefault(); setDragging(undefined) }}>
          <span className="slot-grip" draggable onDragStart={(e) => { setDragging(i); e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", s.id) }} onDragEnd={() => setDragging(undefined)}
            title={phrasing("Drag to reorder", "拖动排序")} aria-hidden="true"><GripVertical size={14} /></span>
          <input className="slot-label-input" aria-label={phrasing("Label", "标签")} value={s.label} onChange={(e) => setSlot(i, { label: e.target.value })} />
          <span className="slot-row-actions">
            <Button className="icon-button" aria-label={phrasing(`Move ${s.label} up`, `「${s.label}」上移`)} disabled={i === 0} onClick={() => move(i, i - 1)}><ArrowUp size={13} /></Button>
            <Button className="icon-button" aria-label={phrasing(`Move ${s.label} down`, `「${s.label}」下移`)} disabled={i === def.slots.length - 1} onClick={() => move(i, i + 1)}><ArrowDown size={13} /></Button>
            <Button className="icon-button" aria-label={phrasing(`Remove ${s.label}`, `删掉「${s.label}」`)} disabled={def.slots.length === 1} onClick={() => remove(i)}><Trash2 size={13} /></Button></span>
          <div className="slot-opts">
          <select aria-label={phrasing(`Kind of ${s.label}`, `「${s.label}」的类型`)} value={s.kind} onChange={(e) => setSlot(i, { kind: e.target.value as SlotKind, ...(itemKinds.includes(e.target.value as SlotKind) ? {} : { max_items: undefined }), ...(charKinds.includes(e.target.value as SlotKind) ? {} : { max_chars: undefined }) })}>
            {(Object.keys(kindNames) as SlotKind[]).map((k) => <option key={k} value={k}>{phrasing(...kindNames[k])}</option>)}</select>
          <label className="slot-check"><input type="checkbox" checked={!!s.required} onChange={(e) => setSlot(i, { required: e.target.checked || undefined })} />{phrasing("Required", "必填")}</label>
          {charKinds.includes(s.kind) ? <label className="slot-num"><span>{s.kind === "list" ? phrasing("chars / item", "每条字数") : phrasing("max chars", "最多字数")}</span>
            <input type="number" min={1} inputMode="numeric" value={s.max_chars ?? ""} onChange={(e) => setSlot(i, { max_chars: Number(e.target.value) || undefined })} /></label> : null}
          {itemKinds.includes(s.kind) ? <label className="slot-num"><span>{phrasing("max items", "最多条数")}</span>
            <input type="number" min={1} inputMode="numeric" value={s.max_items ?? ""} onChange={(e) => setSlot(i, { max_items: Number(e.target.value) || undefined })} /></label> : null}
          </div>
        </li>)}</ol>
        <div className="plain-row"><Button className="subtle" onClick={add}><Plus size={13} />{phrasing("Add a part", "加一格")}</Button></div>
      </section>
      <section className="panel edit-group" role="group" aria-labelledby="format-lark">
        <h3 id="format-lark">{phrasing("On Feishu / Lark", "飞书上的样子")}</h3>
        <div className="edit-field"><span>{phrasing("Header color", "标题颜色")}</span>
          <div className="color-swatches" role="radiogroup" aria-label={phrasing("Header color", "标题颜色")}>
            {Object.entries(larkColors).map(([c, hex]) => <button key={c} type="button" role="radio" aria-checked={(lark.header_color ?? "default") === c} aria-label={c} title={c}
              className={`swatch ${c === "default" ? "plain" : ""}`} style={hex ? { background: hex } : undefined} onClick={() => setLark({ header_color: c })} />)}</div></div>
        <div className="edit-field"><span>{phrasing("Folded", "折叠的格子")}</span>
          <div className="fold-choices">{def.slots.filter((s, i) => !(i === 0 && s.kind === "line")).map((s) => <label key={s.id} className="slot-check">
            <input type="checkbox" checked={(lark.fold ?? []).includes(s.id)} onChange={(e) => setLark({ fold: e.target.checked ? [...(lark.fold ?? []), s.id] : (lark.fold ?? []).filter((x) => x !== s.id) })} />{s.label}</label>)}</div></div>
      </section>
      <section className="panel edit-group" role="group" aria-labelledby="format-example">
        <h3 id="format-example">{phrasing("Example", "示例内容")}<span className="muted">{phrasing("what the preview shows", "预览里显示的内容")}</span></h3>
        <div className="plain-row"><SlotInputs format={def} values={def.example ?? {}} onChange={(example) => setDef({ ...def, example })} /></div>
      </section>
      {problems.length > 0 && <ul className="notice format-problems" role="alert">{problems.map((p, i) => <li key={i}>{p.message}</li>)}</ul>}
      {error != null && !problems.length && <ErrorNotice error={error} />}
      <div className="editor-actions">
        <span className="muted">{dirty ? phrasing("Unsaved changes; the preview already shows them.", "有改动还没保存；预览已经按改动显示。") : phrasing("Saved.", "已保存。")}</span>
        <Button disabled={!dirty || saving} onClick={() => { setDef(initial); setError(undefined) }}>{phrasing("Undo changes", "撤销改动")}</Button>
        <Button type="submit" className="primary" disabled={!dirty || saving || !def.name.trim()}>{saving ? phrasing("Saving…", "正在保存…") : phrasing("Save", "保存")}</Button>
      </div>
    </form>
    <div className="format-preview-col"><FormatPreview id={format.id} def={{ ...def, example: filledSlots(def.example ?? {}) }} title={<b>{phrasing("Preview", "预览")}</b>} /></div>
  </div>
}

const freeId = (base: string, taken: string[]) => {
  const root = base.replace(/[^a-z0-9_]/g, "_").replace(/^[^a-z]+/, "") || "format"
  let id = root.slice(0, 56), n = 2
  while (taken.includes(id)) id = `${root.slice(0, 56)}_${n++}`
  return id
}

function CopyDialog({ format, onClose }: { format: Format; onClose: (to?: string) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const formats = useFormats()
  const taken = (formats.data ?? []).map((f) => f.id)
  const [name, setName] = useState(phrasing(`${format.name} (mine)`, `${format.name}（我的）`))
  const [id, setId] = useState(() => freeId(`my_${format.id}`, taken))
  const [error, setError] = useState<unknown>()
  const save = async () => {
    setError(undefined)
    try { await write(`formats/${encodeURIComponent(format.id)}/copy`, "POST", { to: id, name: name.trim() }); await refresh(); onClose(id) } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`Copy ${format.name}`, `复制「${format.name}」`)} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!name.trim() || !/^[a-z][a-z0-9_]{0,63}$/.test(id)} onClick={() => void save()}><Copy size={14} />{phrasing("Copy", "复制")}</Button></>}>
    <p className="muted">{phrasing("The copy is yours to change; the original stays as it is, and places using it keep using it.", "副本可以随便改；原来的格式不变，用着它的地方也照旧。")}</p>
    <label className="edit-field"><span>{phrasing("Name", "名字")}</span><input autoFocus value={name} onChange={(e) => setName(e.target.value)} /></label>
    <label className="edit-field"><span>{phrasing("Id", "标识")}</span><input value={id} onChange={(e) => setId(e.target.value)} className="mono" />
    </label>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

export function NewFormatDialog({ onClose }: { onClose: (id?: string) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const formats = useFormats()
  const [name, setName] = useState("")
  const [error, setError] = useState<unknown>()
  const save = async () => {
    setError(undefined)
    const id = freeId(`format_${(formats.data ?? []).length + 1}`, (formats.data ?? []).map((f) => f.id))
    try {
      await write("formats", "POST", { id, name: name.trim(), slots: [
        { id: "title", label: phrasing("Title", "标题"), kind: "line", required: true, max_chars: 30 },
        { id: "body", label: phrasing("Body", "内容"), kind: "text", required: true, max_chars: 500 }], look: { lark: { header_color: "blue" } },
        example: { title: phrasing("A title", "一个标题"), body: phrasing("What the message says.", "消息要说的内容。") } })
      await refresh(); onClose(id)
    } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("New message format", "新建消息格式")} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!name.trim()} onClick={() => void save()}>{phrasing("Create", "新建")}</Button></>}>
    <p className="muted">{phrasing("It starts with a title and a body; add parts next. Or copy a built-in one, which is often quicker.", "先有标题和内容两格，接着再加。复制一个内置格式来改通常更快。")}</p>
    <label className="edit-field"><span>{phrasing("Name", "名字")}</span><input autoFocus value={name} placeholder={phrasing("e.g. Release note", "比如：发版说明")} onChange={(e) => setName(e.target.value)} /></label>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

function DeleteDialog({ format, onClose }: { format: Format; onClose: (gone: boolean) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const name = useScopeName()
  const [error, setError] = useState<unknown>()
  const used = format.used_by
  const remove = async () => {
    setError(undefined)
    try { await write(`formats/${encodeURIComponent(format.id)}${used.length ? "?confirm=1" : ""}`, "DELETE"); await refresh(); onClose(true) } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose(false)} title={phrasing(`Delete ${format.name}?`, `删除「${format.name}」？`)} footer={<>
    <Button onClick={() => onClose(false)}>{phrasing("Keep it", "不删了")}</Button>
    <Button className="danger" onClick={() => void remove()}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></>}>
    {used.length ? <div className="notice warning-note" role="note"><p>{phrasing("It is still used on:", "它还用在这些地方：")}</p>
      <ul className="used-list">{used.map((s) => <li key={s}>{name(s)}</li>)}</ul>
      <p>{phrasing("They stop using a format; messages there go back to plain text.", "删除后这些地方不再用格式，消息回到普通正文。")}</p></div>
      : <p className="muted">{phrasing("Nothing uses it.", "没有地方在用它。")}</p>}
    {isBuiltin(format.id) && <p className="muted">{phrasing("It is built in; a2h will not add it back.", "这是内置格式，删了 a2h 不会再加回来。")}</p>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

