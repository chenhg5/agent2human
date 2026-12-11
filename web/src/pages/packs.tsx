// Rule packs and platforms on the Rules page (docs/api.md: /api/packs, /api/channels).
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
import { limitsText } from "./public"
import { useChannels, useContacts, useGroups, usePacks, useRefresh, useTags, write, type Capabilities, type Pack } from "./live"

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

/** A platform's limits: defaults the user can change, not the platform's official rules. */
export function PlatformDetail({ id }: { id: string }) {
  const { phrasing } = useStrings()
  const channels = useChannels()
  const refresh = useRefresh()
  const channel = channels.data?.find((c) => c.id === id)
  const caps = channel?.capabilities ?? {}
  const [form, setForm] = useState<{ max_chars: string; title_max_chars: string; hashtags: boolean; markdown: boolean }>()
  const [error, setError] = useState<unknown>()
  const [saved, setSaved] = useState(false)
  if (!channel) return null
  const f = form ?? { max_chars: caps.max_chars ? String(caps.max_chars) : "", title_max_chars: caps.title_max_chars ? String(caps.title_max_chars) : "", hashtags: !!caps.hashtags, markdown: !!caps.markdown }
  const set = (patch: Partial<typeof f>) => { setSaved(false); setForm({ ...f, ...patch }) }
  const num = (v: string) => v.trim() === "" ? 0 : Number(v)
  const save = async () => {
    setError(undefined)
    const body: Capabilities = { max_chars: num(f.max_chars), title_max_chars: num(f.title_max_chars), hashtags: f.hashtags, markdown: f.markdown }
    try { await write(`channels/${encodeURIComponent(id)}`, "PATCH", body); await refresh(); setForm(undefined); setSaved(true) } catch (e) { setError(e) }
  }
  const bad = [f.max_chars, f.title_max_chars].some((v) => v.trim() !== "" && !(Number(v) > 0))
  return <>
    <header className="layer-head"><div><span className="source-kind channel">{phrasing("Platform", "平台")}</span><h2>{channel.name}</h2>
      <p className="muted">{phrasing("What posts here must fit. These are defaults you can change to match your account, not the platform's official rules.", "发到这里时的限制。这些是默认值，按你的实际情况改，不代表平台官方规定。")}</p></div></header>
    <section className="panel" aria-labelledby="platform-limits"><h3 id="platform-limits">{phrasing("Limits", "限制")}<span className="muted">{phrasing("Try a message and checks use these", "试写一条和检查都按这里")}</span></h3>
      <label className="limit-row"><span>{phrasing("Body, at most", "正文字数上限")}</span><input inputMode="numeric" value={f.max_chars} placeholder={phrasing("no limit", "不限")} onChange={(e) => set({ max_chars: e.target.value })} /><small>{phrasing("characters; longer posts are flagged", "字；超出会提示删减")}</small></label>
      <label className="limit-row"><span>{phrasing("Title, at most", "标题字数上限")}</span><input inputMode="numeric" value={f.title_max_chars} placeholder={phrasing("no title", "没有标题")} onChange={(e) => set({ title_max_chars: e.target.value })} /><small>{phrasing("only for platforms with a title", "只有带标题的平台才有")}</small></label>
      <div className="limit-row"><span>{phrasing("Hashtags", "话题标签")}</span><span className="segments" role="group" aria-label={phrasing("Hashtags", "话题标签")}>
        <Button aria-pressed={f.hashtags} onClick={() => set({ hashtags: true })}>{phrasing("Allowed", "允许")}</Button><Button aria-pressed={!f.hashtags} onClick={() => set({ hashtags: false })}>{phrasing("Not used", "不用")}</Button></span><small /></div>
      <div className="limit-row"><span>{phrasing("Format", "格式")}</span><span className="segments" role="group" aria-label={phrasing("Format", "格式")}>
        <Button aria-pressed={!f.markdown} onClick={() => set({ markdown: false })}>{phrasing("Plain text", "纯文本")}</Button><Button aria-pressed={f.markdown} onClick={() => set({ markdown: true })}>{phrasing("Formatting allowed", "可以分段加粗")}</Button></span><small /></div>
      <div className="plain-row flex items-center gap-2"><Button className="primary" disabled={!form || bad} onClick={() => void save()}>{phrasing("Save", "保存")}</Button>
        {saved && <span className="muted" role="status">{phrasing(`Saved: ${limitsText(phrasing, channel) || "no limits"}`, `已保存：${limitsText(phrasing, channel) || "不限"}`)}</span>}
        {bad && <span className="muted">{phrasing("Use a whole number, or leave it empty for no limit.", "填一个正整数，或者留空表示不限。")}</span>}</div>
      {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    </section>
    <ScopeRules scope={`channel:${id}`} title={phrasing("Rules for this platform", "这个平台的规矩")} />
  </>
}

