// Rule packs on the Rules page (docs/api.md: /api/packs).
// A pack is a named set of rules and settings attached where it applies: an audience
// (direct messages, group chats, public posts), a tag, a role, a chat or a person.
// Taking off, turning off or deleting a pack with rules that must hold asks first.
import { useState } from "react"
import { Pencil, Power, Trash2, X } from "lucide-react"
import { useStrings } from "../strings"
import { Button, ContextSelect } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { ScopeRules } from "./rules-live"
import { useContacts, useGroups, usePacks, useRefresh, useTags, write, type Pack } from "./live"

const audiences: [string, [string, string]][] = [["dm", ["Direct messages", "私聊"]], ["group", ["Group chats", "群"]], ["public", ["Public posts", "公开发布"]]]

type Preview = { warning?: string; affects?: number; people?: { name: string }[] }
const previewOf = (a: Preview & { details?: Preview }): Preview => ({ warning: a.warning ?? a.details?.warning, affects: a.affects ?? a.details?.affects, people: a.people ?? a.details?.people })

/** A change to a pack that may need the user's confirmation: dry run first, ask when it warns. */
function useGuarded() {
  const refresh = useRefresh()
  const [asking, setAsking] = useState<{ title: string; preview: Preview; run: () => Promise<unknown> }>()
  const [error, setError] = useState<unknown>()
  const guard = async (title: string, path: string, method: "POST" | "DELETE" | "PATCH", body?: unknown) => {
    setError(undefined)
    try {
      const preview = previewOf(await write<Preview>(path, method, body, true))
      const run = async () => { await write(`${path}${path.includes("?") ? "&" : "?"}confirm=1`, method, body); await refresh() }
      if (preview.warning) setAsking({ title, preview, run })
      else await run()
    } catch (e) { setError(e) }
  }
  return { guard, asking, setAsking, error, setError }
}

function Confirm({ asking, onClose, onError }: { asking: { title: string; preview: Preview; run: () => Promise<unknown> }; onClose: () => void; onError: (e: unknown) => void }) {
  const { phrasing } = useStrings()
  const people = asking.preview.people ?? []
  return <Modal open onOpenChange={(o) => !o && onClose()} title={asking.title} footer={<>
    <Button onClick={onClose}>{phrasing("Keep it", "不改了")}</Button>
    <Button className="danger" onClick={() => void asking.run().then(onClose, (e) => { onError(e); onClose() })}>{phrasing("Go ahead", "确定")}</Button></>}>
    <p className="notice warning-note" role="note">{asking.preview.warning}</p>
    {(asking.preview.affects ?? people.length) > 0 && <p className="muted">{phrasing(`Affects ${asking.preview.affects ?? people.length}: `, `影响 ${asking.preview.affects ?? people.length} 人：`)}{people.map((p) => p.name).join(phrasing(", ", "、"))}</p>}
  </Modal>
}

export function PackDetail({ id, focus, onGone }: { id: string; focus?: string; onGone: () => void }) {
  const { phrasing, settingName, settingValue } = useStrings()
  const packs = usePacks(), tags = useTags()
  const refresh = useRefresh()
  const { guard, asking, setAsking, error, setError } = useGuarded()
  const [editing, setEditing] = useState(false)
  const pack = packs.data?.find((p) => p.id === id)
  if (!pack) return packs.isPending ? null : <p className="muted">{phrasing("This pack no longer exists.", "这个规矩包已经不在了。")} <button type="button" className="link-button" onClick={onGone}>{phrasing("Back to Anywhere", "回到「任何场合」")}</button></p>
  const path = `packs/${encodeURIComponent(pack.id)}`
  const on = (scope: string) => pack.scopes.some((s) => s.scope === scope)
  const attach = (scope: string) => { setError(undefined); write(`${path}/scopes/${encodeURIComponent(scope)}`, "POST").then(refresh, setError) }
  const detach = (scope: string, name: string) => void guard(phrasing(`Take “${pack.name}” off ${name}?`, `从「${name}」卸下「${pack.name}」？`), `${path}/scopes/${encodeURIComponent(scope)}`, "DELETE")
  const others = pack.scopes.filter((s) => s.layer !== "audience")
  const knobs = flatten(pack.knobs ?? {})
  return <>
    <header className="layer-head"><div><span className="source-kind pack">{phrasing("Rule pack", "规矩包")}</span><h2>{pack.name}{pack.off && <span className="status-chip blocked pack-off">{phrasing("Off", "已停用")}</span>}</h2>
      {pack.description && <p className="muted">{pack.description}</p>}</div>
      <div className="ml-auto flex gap-2">
        <Button onClick={() => setEditing(true)}><Pencil size={14} />{phrasing("Name and description", "改名和说明")}</Button>
        <Button onClick={() => pack.off ? void write(path, "PATCH", { off: false }).then(refresh, setError) : void guard(phrasing(`Turn off “${pack.name}”?`, `停用「${pack.name}」？`), path, "PATCH", { off: true })}>
          <Power size={14} />{pack.off ? phrasing("Turn on", "启用") : phrasing("Turn off", "停用")}</Button>
        <Button onClick={() => void guard(phrasing(`Delete “${pack.name}”?`, `删除「${pack.name}」？`), path, "DELETE")}>
          <Trash2 size={14} />{phrasing("Delete", "删除")}</Button></div></header>
    <p className="layer-path"><span>{phrasing("Its rules sit where it is attached: ", "包里的规矩按挂上的那一层排位：")}</span><b>{phrasing("Anywhere", "任何场合")}</b><span className="arrow">→</span><b>{phrasing("DMs / groups / public", "私聊 / 群 / 公开")}</b><span className="arrow">→</span>{phrasing("platform", "平台")}<span className="arrow">→</span>{phrasing("roles, tags", "角色·标签")}<span className="arrow">→</span>{phrasing("a person or chat", "具体的人或群")}</p>
    <section className="panel" aria-labelledby="pack-where"><h3 id="pack-where">{phrasing("Where it applies", "挂在哪")}<span className="muted">{phrasing("switch on for the audiences it should apply to", "打开就对那一类对象生效")}</span></h3>
      <div className="attach-grid">{audiences.map(([a, label]) => <AttachSwitch key={a} scope={`audience:${a}`} label={phrasing(...label)} on={on(`audience:${a}`)}
        onChange={(v) => v ? attach(`audience:${a}`) : detach(`audience:${a}`, phrasing(...label))} />)}</div>
      <div className="plain-row attach-more"><span className="muted">{phrasing("Also on: ", "也挂在：")}</span>
        {others.map((s) => <span className="chip" key={s.scope}>{s.layer === "tag" ? phrasing(`tag ${s.name}`, `标签 ${s.name}`) : s.name}
          <button type="button" className="chip-x" aria-label={phrasing(`Take it off ${s.name}`, `从${s.name}卸下`)} onClick={() => detach(s.scope, s.name)}><X size={11} /></button></span>)}
        <ContextSelect compact label={phrasing("Attach to a tag", "挂到标签上")} empty={phrasing("Attach to a tag", "挂到标签上")} value=""
          choices={(tags.data ?? []).filter((t) => !on(`tag:${t.name}`)).map((t) => ({ id: `tag:${t.name}`, name: t.name }))} onChange={(scope) => scope && attach(scope)} /></div>
      {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    </section>
    <ScopeRules scope={`pack:${pack.id}`} title={phrasing("Rules in this pack", "包里的规矩")} focus={focus} />
    {knobs.length > 0 && <section className="panel pack-knobs" aria-labelledby="pack-knobs"><h3 id="pack-knobs">{phrasing("Settings in this pack", "包里的设置")}</h3>
      {knobs.map(([k, v]) => <div className="kv" key={k}><span>{settingName(k)}</span><span>{typeof v === "number" && ["formality", "directness", "warmth"].includes(k) ? `${v} / 5` : settingValue(v as never)}</span><span /></div>)}</section>}
    {editing && <PackForm pack={pack} onClose={() => setEditing(false)} />}
    {asking && <Confirm asking={asking} onClose={() => setAsking(undefined)} onError={setError} />}
  </>
}

function AttachSwitch({ scope, label, on, onChange }: { scope: string; label: string; on: boolean; onChange: (on: boolean) => void }) {
  const { phrasing } = useStrings()
  const count = useAudienceCount(scope.slice("audience:".length))
  return <button type="button" role="switch" aria-checked={on} className={`attach ${on ? "on" : ""}`} onClick={() => onChange(!on)}>
    <span><b>{label}</b><small className="muted">{count}</small></span><span className="toggle" aria-hidden="true" /></button>
}

/** How many an audience covers, in words: people for DMs, chats for groups, places for public posts. */
export function useAudienceCount(audience: string) {
  const { phrasing } = useStrings()
  const contacts = useContacts(), groups = useGroups()
  const chats = (groups.data ?? []).filter((g) => g.audience !== "public").length
  const places = (groups.data ?? []).filter((g) => g.audience === "public").length
  const people = contacts.data?.length ?? 0
  return audience === "dm" ? phrasing(`${people} people`, `${people} 人`) : audience === "group" ? phrasing(`${chats} chats`, `${chats} 个群`) : phrasing(`${places} public places`, `${places} 个公开发布的地方`)
}

const flatten = (o: Record<string, unknown>, prefix = ""): [string, unknown][] =>
  Object.entries(o).flatMap(([k, v]) => v && typeof v === "object" && !Array.isArray(v) ? flatten(v as Record<string, unknown>, `${prefix}${k}.`) : [[`${prefix}${k}`, v] as [string, unknown]])

function PackForm({ pack, onClose }: { pack?: Pack; onClose: (id?: string) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [form, setForm] = useState({ name: pack?.name ?? "", description: pack?.description ?? "" })
  const [error, setError] = useState<unknown>()
  const save = async () => {
    setError(undefined)
    try {
      if (pack) await write(`packs/${encodeURIComponent(pack.id)}`, "PATCH", { name: form.name.trim(), description: form.description.trim() })
      else { const id = `pack_${Date.now().toString(36)}`; await write("packs", "POST", { id, name: form.name.trim(), description: form.description.trim() }); await refresh(); onClose(id); return }
      await refresh(); onClose()
    } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={pack ? phrasing("Edit the pack", "改规矩包") : phrasing("New rule pack", "新建规矩包")} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button><Button className="primary" disabled={!form.name.trim()} onClick={() => void save()}>{pack ? phrasing("Save", "保存") : phrasing("Create", "新建")}</Button></>}>
    <label className="edit-field"><span>{phrasing("Name", "名字")}</span><input autoFocus value={form.name} placeholder={phrasing("e.g. Customer service", "比如：客服回复")} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
    <label className="edit-field"><span>{phrasing("What it is for", "是做什么的")}</span><textarea rows={2} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} /></label>
    {!pack && <p className="field-hint muted">{phrasing("Then add rules to it and switch it on where it should apply.", "建好后往里加规矩，再打开它要生效的地方。")}</p>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}
export const NewPackDialog = ({ onClose }: { onClose: (id?: string) => void }) => <PackForm onClose={onClose} />
