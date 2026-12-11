// "Rules" on the real API (docs/api.md): a person's rules by source, rules by layer,
// the rule form with its impact preview, and tags.
import { useEffect, useState, type ReactNode } from "react"
import { Pencil, Plus, RotateCcw, Tag as TagIcon, Trash2 } from "lucide-react"
import { useStrings } from "../strings"
import { Button, ContextSelect, Fold, Panel } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { useAllRules, useContacts, useGroups, useMembers, usePersonRules, useRefresh, useRoles, useTags, write, type Kind, type RuleView, type Source } from "./live"

export const kindNames: Record<Kind, [string, string]> = {
  must: ["Must", "一定要"], should: ["Better to", "最好"], avoid: ["Try not to", "尽量别"], no_topic: ["Don't bring up", "不能谈"], approve: ["You check it first", "要你先过目"],
}
const kindClass: Record<Kind, string> = { must: "must", should: "better", avoid: "avoid", no_topic: "no_topic", approve: "approve" }
const layerNames: Record<string, [string, string]> = {
  global: ["Everyone", "所有人"], role: ["Role", "角色"], tag: ["Tag", "标签"], group: ["Chat", "群"], contact: ["Only for them", "只对 TA"],
  a2h: ["Built in", "a2h 内置"], locale: ["Language", "语言"], familiarity: ["Familiarity", "熟悉程度"], attr: ["Attribute", "属性"],
}
const mainLayers = ["a2h", "global", "role", "tag", "group", "contact"]

export function KindTag({ kind }: { kind: Kind }) {
  const { phrasing } = useStrings()
  return <span className={`rule-tag ${kindClass[kind]}`}>{phrasing(...kindNames[kind])}</span>
}

function SourceLabel({ source }: { source: Source }) {
  const { phrasing } = useStrings()
  const [en, zh] = layerNames[source.layer] ?? [source.layer, source.layer]
  const named = source.layer !== "global" && source.layer !== "contact" && source.layer !== "a2h"
  return <><span className={`source-kind ${source.layer === "contact" ? "person" : source.layer}`}>{phrasing(en, zh)}</span>{named && <b>{source.name}</b>}</>
}

// Shown elsewhere on the page (facts at the top) or only meaningful to the agent.
const hiddenSettings = ["clearance", "language", "timing.timezone", "honorific"]

/** A person's whole rule set, grouped by where each rule comes from. */
export function AllRulesLive({ id, name }: { id: string; name: string }) {
  const { phrasing } = useStrings()
  const sourceName = (source: Source) => source.layer === "contact" ? phrasing("Only for them", "只对 TA")
    : source.layer === "global" ? source.name : `${phrasing(...(layerNames[source.layer] ?? [source.layer, source.layer]))} · ${source.name}`
  const data = usePersonRules(id)
  const refresh = useRefresh()
  const [adding, setAdding] = useState<string>()
  const [error, setError] = useState<unknown>()
  if (data.error) return <ErrorNotice error={data.error} />
  if (!data.data) return null
  const { rules, sources, knobs } = data.data
  const scopes = [...sources.map((s) => s.source), ...rules.map((r) => r.only_in ?? r.rule.source)]
    .filter((s, i, all) => all.findIndex((x) => x.scope === s.scope) === i)
  const groupOf = (r: (typeof rules)[number]) => (r.only_in ?? r.rule.source).scope
  const ordered = [...scopes].sort((a, b) => mainLayers.indexOf(a.layer) - mainLayers.indexOf(b.layer))
  const main = ordered.filter((s) => mainLayers.includes(s.layer))
  const more = ordered.filter((s) => !mainLayers.includes(s.layer) && rules.some((r) => groupOf(r) === s.scope))
  if (!main.some((s) => s.layer === "contact")) main.push({ layer: "contact", id, scope: `contact:${id}`, name })
  const toggle = (rule: RuleView, on: boolean) => {
    setError(undefined)
    write(`people/${encodeURIComponent(id)}/rules/${encodeURIComponent(rule.id)}/off`, on ? "DELETE" : "POST").then(() => refresh(), setError)
  }
  const block = (source: Source) => {
    const list = rules.filter((r) => groupOf(r) === source.scope)
    const editable = source.layer !== "a2h" && source.layer !== "locale" && source.layer !== "familiarity" && source.layer !== "attr"
    return <div className="rule-source-group" key={source.scope}>
      <div className="rule-source-head"><SourceLabel source={source} />
        {list[0]?.only_in && <small className="muted">{phrasing("only when writing in this chat", "只在这个群里说话时适用")}</small>}
        {editable && <Button className="subtle ml-auto" onClick={() => setAdding(source.scope)}><Plus size={13} />{phrasing("Add", "加一条")}</Button>}</div>
      {list.map(({ rule, status, by }) => <div className={`rule-row ${status}`} key={rule.id}>
        <KindTag kind={rule.kind} /><span>{rule.text}{rule.why && <small className="rule-why"> · {rule.why}</small>}</span>
        {status === "overridden" && <small>{by ? phrasing(`Turned off by ${by.name}`, `被「${by.name}」关掉了`) : phrasing("Overridden", "被覆盖")}</small>}
        {status === "off" && <><small className="off-mark">{phrasing("Turned off for them", "对 TA 关掉了")}</small>
          <Button className="subtle" onClick={() => toggle(rule, true)}><RotateCcw size={12} />{phrasing("Turn back on", "恢复")}</Button></>}
        {status === "active" && rule.can_turn_off && source.layer !== "contact" && <Button className="subtle rule-off" onClick={() => toggle(rule, false)}>{phrasing("Turn off for them", "对 TA 关掉")}</Button>}
      </div>)}
      {!list.length && <p className="rule-row muted">{phrasing("Nothing here yet.", "还没有。")}</p>}
    </div>
  }
  return <section className="panel all-rules" aria-labelledby="all-rules">
    <h3 id="all-rules">{phrasing(`All rules for ${name}`, `${name}的全部规矩`)}<span className="muted">{phrasing("by where they come from", "按来源")}</span></h3>
    {main.map(block)}
    {more.length > 0 && <Fold className="rules-more" title={phrasing("More: language, familiarity", "更多：语言、熟悉程度")}>{more.map(block)}</Fold>}
    {knobs.length > 0 && <div className="rule-source-group"><div className="rule-source-head"><b>{phrasing("Settings", "设置")}</b></div>
      {knobs.filter((k) => !hiddenSettings.includes(k.path)).map((k) => <SettingRow key={k.path} setting={k} sourceName={sourceName} />)}</div>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    {adding && <RuleDialog scope={adding} onClose={() => setAdding(undefined)} />}
  </section>
}

/** One setting: the value in effect and where it comes from; the wider layers it overrides fold away. */
function SettingRow({ setting, sourceName }: { setting: PersonRulesKnob; sourceName: (s: Source) => string }) {
  const { phrasing, settingName, settingValue } = useStrings()
  const [open, setOpen] = useState(false)
  const value = (v: unknown) => typeof v === "number" && scaled.includes(setting.path) ? `${v} / 5` : settingValue(v as never)
  const overridden = [...(setting.overridden ?? [])].reverse() // narrowest first, as they were overridden
  return <div className="setting-row">
    <div className="kv"><span title={setting.path}>{settingName(setting.path)}</span><b>{value(setting.value)}</b>
      <span className="setting-source"><small className="muted">{sourceName(setting.source)}</small>
        {overridden.length > 0 && <button type="button" className="link-button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {phrasing(`overrides ${overridden.length} ${overridden.length === 1 ? "layer" : "layers"}`, `覆盖了 ${overridden.length} 层`)}</button>}</span></div>
    {open && <ul className="overridden-list">{overridden.map((o) => <li key={o.source.scope}><span className="muted">{sourceName(o.source)}</span><s>{value(o.value)}</s></li>)}</ul>}
  </div>
}
const scaled = ["formality", "directness", "warmth"]
type PersonRulesKnob = { path: string; value: unknown; source: Source; overridden?: { value: unknown; source: Source }[] }

/** Add or edit a rule: one sentence, a kind, where it applies, an optional why. */
export function RuleDialog({ scope, rule, onClose }: { scope: string; rule?: RuleView; onClose: () => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const roles = useRoles(), tags = useTags(), groups = useGroups(), contacts = useContacts()
  const [form, setForm] = useState({ text: rule?.text ?? "", kind: rule?.kind ?? "must" as Kind, scope: rule?.scope ?? scope, why: rule?.why ?? "" })
  const [error, setError] = useState<unknown>()
  const members = useMembers(form.scope)
  const scopes = [{ id: "global", name: phrasing("Everyone", "所有人") },
    ...(roles.data ?? []).map((r) => ({ id: `role:${r.id}`, name: `${phrasing("Role", "角色")} · ${r.name}` })),
    ...(tags.data ?? []).map((t) => ({ id: `tag:${t.name}`, name: `${phrasing("Tag", "标签")} · ${t.name}` })),
    ...(groups.data ?? []).map((g) => ({ id: `group:${g.id}`, name: `${phrasing("Chat", "群")} · ${g.name}` })),
    ...(contacts.data ?? []).map((c) => ({ id: `contact:${c.id}`, name: `${phrasing("Only for", "只对")} ${c.name}` }))]
  const save = async () => {
    setError(undefined)
    const body = { text: form.text.trim(), kind: form.kind, scope: form.scope, ...(form.why.trim() ? { why: form.why.trim() } : {}) }
    try { await (rule ? write(`rules/${encodeURIComponent(rule.id)}`, "PATCH", body) : write("rules", "POST", body)); await refresh(); onClose() } catch (e) { setError(e) }
  }
  const count = members.data?.count ?? 0
  return <Modal open onOpenChange={(o) => !o && onClose()} title={rule ? phrasing("Edit the rule", "改这条规矩") : phrasing("Add a rule", "加一条规矩")} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!form.text.trim()} onClick={() => void save()}>{rule ? phrasing("Save", "保存") : phrasing("Add", "加上")}</Button></>}>
    <label className="edit-field"><span>{phrasing("In one sentence", "一句话")}</span><input autoFocus value={form.text} onChange={(e) => setForm({ ...form, text: e.target.value })} /></label>
    <div className="edit-field"><span>{phrasing("Kind", "类型")}</span>
      <div className="segments kind-choice" role="group" aria-label={phrasing("Kind", "类型")}>
        {(Object.keys(kindNames) as Kind[]).map((k) => <Button key={k} aria-pressed={form.kind === k} onClick={() => setForm({ ...form, kind: k })}>{phrasing(...kindNames[k])}</Button>)}
      </div></div>
    <div className="edit-field"><span>{phrasing("Applies to", "挂在哪")}</span><ContextSelect label={phrasing("Applies to", "挂在哪")} empty="—" value={form.scope} choices={scopes} onChange={(s) => s && setForm({ ...form, scope: s })} /></div>
    <label className="edit-field"><span>{phrasing("Why (optional)", "为什么（可选）")}</span><input value={form.why} placeholder={phrasing("Helps you remember later", "以后回头看时有用")} onChange={(e) => setForm({ ...form, why: e.target.value })} /></label>
    {!form.scope.startsWith("contact:") && members.data && <div className="notice impact" role="note"><div>
      <b>{phrasing(`Affects ${count} ${count === 1 ? "person" : "people"}`, `会影响 ${count} 个人`)}</b>
      <div>{members.data.members.map((m) => m.name).join(phrasing(", ", "、"))}</div></div></div>}
    <p className="field-hint muted">{phrasing("a2h works out by itself whether a rule can be checked automatically.", "能不能自动检查由 a2h 自己判断，不用你选。")}</p>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** One scope's rules with add, edit and delete (built-in rules are read only). */
export function ScopeRules({ scope, title, action }: { scope: string; title: ReactNode; action?: ReactNode }) {
  const { phrasing } = useStrings()
  const rules = useAllRules()
  const refresh = useRefresh()
  const [editing, setEditing] = useState<RuleView | "new">()
  const [removing, setRemoving] = useState<RuleView>()
  const list = (rules.data ?? []).filter((r) => r.scope === scope)
  return <section className="panel scope-rules">
    <h3>{title}{action}<Button className="subtle ml-auto" onClick={() => setEditing("new")}><Plus size={13} />{phrasing("Add a rule", "加一条")}</Button></h3>
    {list.map((r) => <div className="rule-row" key={r.id}><KindTag kind={r.kind} /><span>{r.text}{r.why && <small className="rule-why"> · {r.why}</small>}</span>
      {r.builtin ? <small>{phrasing("Built in", "内置")}</small> : <span className="flex gap-1">
        <Button className="icon-button" aria-label={phrasing(`Edit: ${r.text}`, `改：${r.text}`)} onClick={() => setEditing(r)}><Pencil size={13} /></Button>
        <Button className="icon-button" aria-label={phrasing(`Delete: ${r.text}`, `删除：${r.text}`)} onClick={() => setRemoving(r)}><Trash2 size={13} /></Button></span>}
    </div>)}
    {!list.length && <p className="rule-row muted">{rules.isPending ? phrasing("Loading…", "正在加载…") : phrasing("No rules here yet.", "这里还没有规矩。")}</p>}
    {editing && <RuleDialog scope={scope} rule={editing === "new" ? undefined : editing} onClose={() => setEditing(undefined)} />}
    {removing && <RemoveRule rule={removing} onClose={() => setRemoving(undefined)} onDone={refresh} />}
  </section>
}

function RemoveRule({ rule, onClose, onDone }: { rule: RuleView; onClose: () => void; onDone: () => Promise<unknown> }) {
  const { phrasing } = useStrings()
  const path = `rules/${encodeURIComponent(rule.id)}`
  const [preview, setPreview] = useState<{ turned_off_for: string[] }>()
  const [error, setError] = useState<unknown>()
  useEffect(() => { write<{ turned_off_for: string[] }>(path, "DELETE", undefined, true).then(setPreview, setError) }, [path])
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("Delete this rule?", "删除这条规矩？")} footer={<>
    <Button onClick={onClose}>{phrasing("Keep", "不删了")}</Button>
    <Button className="danger" disabled={!preview} onClick={() => void write(path, "DELETE").then(async () => { await onDone(); onClose() }, setError)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></>}>
    <p><KindTag kind={rule.kind} /> {rule.text}</p>
    <p className="muted">{phrasing(`It applies to ${rule.affects} ${rule.affects === 1 ? "person" : "people"}.`, `它现在对 ${rule.affects} 个人生效。`)}
      {!!preview?.turned_off_for.length && phrasing(` It is also cleared from ${preview.turned_off_for.length} people's “turned off” list.`, `也会从 ${preview.turned_off_for.length} 个人的「关掉」列表里去掉。`)}</p>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** The rules page: where rules hang, widest first, each with who it covers. */
export function RulesLive({ extra, initial = "global" }: { extra: ReactNode; initial?: string }) {
  const { phrasing } = useStrings()
  const roles = useRoles(), tags = useTags(), groups = useGroups(), contacts = useContacts(), rules = useAllRules()
  const [current, setCurrent] = useState(initial)
  const [managing, setManaging] = useState(false)
  const count = (scope: string) => (rules.data ?? []).filter((r) => r.scope === scope).length
  const rolePeople = (id: string) => (contacts.data ?? []).filter((c) => c.roles.some((r) => (roles.data ?? []).find((x) => x.id === r.role)?.chain.includes(id))).length
  const layers: { type: string; items: { scope: string; name: string; people: number }[] }[] = [
    { type: "global", items: [{ scope: "global", name: phrasing("Everyone", "所有人"), people: contacts.data?.length ?? 0 }] },
    { type: "role", items: (roles.data ?? []).map((r) => ({ scope: `role:${r.id}`, name: r.name, people: rolePeople(r.id) })) },
    { type: "tag", items: (tags.data ?? []).map((t) => ({ scope: `tag:${t.name}`, name: t.name, people: t.members })) },
    { type: "group", items: (groups.data ?? []).map((g) => ({ scope: `group:${g.id}`, name: g.name, people: g.members.length })) },
  ]
  const active = layers.flatMap((l) => l.items).find((i) => i.scope === current)
  return <div className="contacts-view">
    <div className="contact-list"><div className="list-body layer-list">
      {layers.map((layer) => <section key={layer.type}>
        <h2 className="nav-group">{phrasing(...layerNames[layer.type])}{layer.type === "tag" && <button type="button" className="link-button" onClick={() => setManaging(true)}>{phrasing("Manage tags", "管理标签")}</button>}</h2>
        {layer.items.map((i) => <button type="button" key={i.scope} className="contact-row" aria-current={i.scope === current} onClick={() => setCurrent(i.scope)}>
          <span className="min-w-0"><b>{i.name}</b><small>{phrasing(`${count(i.scope)} rules · affects ${i.people}`, `${count(i.scope)} 条 · 影响 ${i.people} 人`)}</small></span></button>)}
        {!layer.items.length && <p className="muted px-3 py-1 text-xs">{phrasing("None yet", "还没有")}</p>}
      </section>)}
      <section><h2 className="nav-group">{phrasing("More", "更多")}</h2>
        <button type="button" className="contact-row" aria-current={current === "more"} onClick={() => setCurrent("more")}><span><b>{phrasing("Topics, signing, format", "不能说的事、署名、格式")}</b></span></button></section>
    </div></div>
    <div className="contact-detail">{active ? <LayerDetail scope={active.scope} name={active.name} /> : extra}</div>
    {managing && <TagsDialog onClose={() => setManaging(false)} />}
  </div>
}

function LayerDetail({ scope, name }: { scope: string; name: string }) {
  const { phrasing } = useStrings()
  const members = useMembers(scope)
  const type = scope.split(":")[0]
  return <>
    <header className="layer-head"><div><span className={`source-kind ${type}`}>{phrasing(...(layerNames[type] ?? [type, type]))}</span><h2>{name}</h2>
      <p className="muted">{members.data ? phrasing(`Affects ${members.data.count}: `, `影响 ${members.data.count} 人：`) + members.data.members.map((m) => m.name).join(phrasing(", ", "、")) : ""}</p></div></header>
    <ScopeRules scope={scope} title={phrasing("Rules", "规矩")} />
  </>
}

function TagsDialog({ onClose }: { onClose: () => void }) {
  const { phrasing } = useStrings()
  const tags = useTags()
  const refresh = useRefresh()
  const [name, setName] = useState("")
  const [renaming, setRenaming] = useState<{ from: string; to: string }>()
  const [removing, setRemoving] = useState<{ name: string; untagged: { name: string }[]; rules_removed: string[] }>()
  const [error, setError] = useState<unknown>()
  const run = async (fn: () => Promise<unknown>) => { setError(undefined); try { await fn(); await refresh() } catch (e) { setError(e) } }
  const path = (tag: string) => `tags/${encodeURIComponent(tag)}`
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("Tags", "标签")} footer={<Button className="primary" onClick={onClose}>{phrasing("Done", "完成")}</Button>}>
    <div className="tag-manage">{(tags.data ?? []).map((t) => <div className="kv" key={t.name}>
      {renaming?.from === t.name
        ? <form className="example-form" onSubmit={(e) => { e.preventDefault(); void run(async () => { await write(path(t.name), "PATCH", { name: renaming.to.trim() }); setRenaming(undefined) }) }}>
          <input autoFocus aria-label={phrasing("New name", "新名字")} value={renaming.to} onChange={(e) => setRenaming({ ...renaming, to: e.target.value })} /><Button type="submit">{phrasing("Rename", "改名")}</Button></form>
        : <span className="chip"><TagIcon size={11} />{t.name}</span>}
      <small className="muted">{phrasing(`${t.members} people · ${t.rules} rules`, `${t.members} 人 · ${t.rules} 条规矩`)}</small>
      <span className="flex gap-1"><Button className="subtle" onClick={() => setRenaming({ from: t.name, to: t.name })}>{phrasing("Rename", "改名")}</Button>
        <Button className="subtle" aria-label={phrasing(`Delete ${t.name}`, `删除${t.name}`)} onClick={() => void run(async () => setRemoving({ name: t.name, ...await write<{ untagged: { name: string }[]; rules_removed: string[] }>(path(t.name), "DELETE", undefined, true) }))}><Trash2 size={13} /></Button></span>
    </div>)}</div>
    {removing && <div className="notice impact" role="alert"><Trash2 size={15} /><div>
      <b>{phrasing(`Delete “${removing.name}”?`, `删除「${removing.name}」？`)}</b>
      <div>{phrasing(`${removing.untagged.length} people lose the tag${removing.untagged.length ? ` (${removing.untagged.map((p) => p.name).join(", ")})` : ""}; ${removing.rules_removed.length} rules go with it.`,
        `${removing.untagged.length} 个人会失去这个标签${removing.untagged.length ? `（${removing.untagged.map((p) => p.name).join("、")}）` : ""}，${removing.rules_removed.length} 条规矩一起删除。`)}</div>
      <div className="flex gap-2 mt-2"><Button className="danger" onClick={() => void run(async () => { await write(path(removing.name), "DELETE"); setRemoving(undefined) })}>{phrasing("Delete", "删除")}</Button>
        <Button onClick={() => setRemoving(undefined)}>{phrasing("Keep", "不删了")}</Button></div></div></div>}
    <form className="example-form" onSubmit={(e) => { e.preventDefault(); if (name.trim()) void run(async () => { await write("tags", "POST", { name: name.trim() }); setName("") }) }}>
      <input aria-label={phrasing("New tag", "新标签")} placeholder={phrasing("New tag", "新标签")} value={name} onChange={(e) => setName(e.target.value)} /><Button type="submit" disabled={!name.trim()}><Plus size={14} />{phrasing("Add", "新建")}</Button></form>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

export { Panel }
