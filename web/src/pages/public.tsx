// Public places (docs/api.md: groups with kind public): where readers are not
// known in advance, such as Twitter followers or WeChat Moments. Drafts to them
// are checked like any chat, with fixed guardrails: public information only,
// posted as the user, names and internal links checked, platform limits.
import { useState } from "react"
import { Eye, Lock, Pencil, Trash2 } from "lucide-react"
import type { Group } from "../api"
import { useStrings } from "../strings"
import { Button, ContextSelect } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { KindTag } from "./rules-live"
import { TryMessageLive, useJudge } from "./check-live"
import { useAllRules, useChannels, useMembers, usePacks, useRefresh, write, type Channel } from "./live"

type Named = { id: string; name: string }
export const platformName = (list: Named[] | undefined, id?: string) => list?.find((c) => c.id === id)?.name ?? id ?? ""
export const platformInitial = (list: Named[] | undefined, id?: string) => Array.from(platformName(list, id) || "#")[0].toUpperCase()

/** What a platform limits, in words: "280 characters", "title 20, body 1000". */
export function limitsText(phrasing: (en: string, zh: string) => string, c?: Channel) {
  const caps = c?.capabilities ?? {}
  const parts = [caps.title_max_chars && phrasing(`title up to ${caps.title_max_chars} characters`, `标题 ${caps.title_max_chars} 字以内`),
    caps.max_chars && phrasing(`body up to ${caps.max_chars} characters`, `正文 ${caps.max_chars} 字以内`),
    caps.hashtags && phrasing("hashtags allowed", "可以带话题标签"),
    caps.markdown === false && phrasing("plain text", "纯文本")].filter(Boolean)
  return parts.join(phrasing(", ", "，"))
}

function PublicForm({ form, set, channels }: { form: PublicFields; set: (f: PublicFields) => void; channels: Channel[] }) {
  const { phrasing } = useStrings()
  const featured = channels.filter((c) => c.capabilities?.public)
  const others = channels.filter((c) => !c.capabilities?.public)
  return <>
    <div className="edit-field"><span>{phrasing("Platform", "平台")}</span>
      <div className="platform-chips" role="radiogroup" aria-label={phrasing("Platform", "平台")}>
        {featured.map((c) => <button type="button" role="radio" aria-checked={form.platform === c.id} key={c.id} className="chip" onClick={() => set({ ...form, platform: c.id })}>{c.name}</button>)}
        {others.length > 0 && <ContextSelect compact label={phrasing("Another platform", "其他平台")} empty={phrasing("Another platform", "其他平台")}
          value={others.some((c) => c.id === form.platform) ? form.platform : ""} choices={others.map(({ id, name }) => ({ id, name }))} onChange={(id) => id && set({ ...form, platform: id })} />}
      </div></div>
    <label className="edit-field"><span>{phrasing("Name", "名字")}</span><input value={form.name} placeholder={phrasing("e.g. My Twitter", "比如：我的推特")} onChange={(e) => set({ ...form, name: e.target.value })} /></label>
    <label className="edit-field"><span>{phrasing("Who reads it", "谁会看到")}</span><textarea rows={2} value={form.note} placeholder={phrasing("e.g. followers, mostly developers", "比如：推特关注者，多是开发者")} onChange={(e) => set({ ...form, note: e.target.value })} /></label>
  </>
}
type PublicFields = { platform: string; name: string; note: string; handle: string }

/** Add a public place: platform, a name, who reads it, and your handle. */
export function NewPublicLive({ onClose }: { platforms?: unknown; onClose: (id?: string) => void }) {
  const { phrasing } = useStrings()
  const channels = useChannels()
  const refresh = useRefresh()
  const [form, setForm] = useState<PublicFields>({ platform: "", name: "", note: "", handle: "" })
  const [error, setError] = useState<unknown>()
  const channel = channels.data?.find((c) => c.id === form.platform)
  const save = async () => {
    setError(undefined)
    const id = `p_${form.platform}_${Date.now().toString(36).slice(-4)}`.replace(/[^a-z0-9_]/gi, "_")
    try {
      await write("groups", "POST", { id, name: form.name.trim(), kind: "public", platform: form.platform, audience_note: form.note.trim(), ...(form.handle.trim() ? { handle: form.handle.trim() } : {}) })
      await refresh(); onClose(id)
    } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("New public place", "新建公开发布")} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!form.platform || !form.name.trim()} onClick={() => void save()}>{phrasing("Add", "加上")}</Button></>}>
    <PublicForm form={form} set={setForm} channels={channels.data ?? []} />
    <label className="edit-field"><span>{phrasing("Your handle (optional)", "你的账号（可选）")}</span><input value={form.handle} placeholder="@" onChange={(e) => setForm({ ...form, handle: e.target.value })} /></label>
    <div className="notice impact" role="note"><div><b>{phrasing("Posts here always", "发到这里时会一直这样")}</b>
      <div>{phrasing("Use public information only, go out as you, wait for your look first, leave out names from your address book and internal links",
        "只用公开信息；用你的口吻发；发之前先给你看；不提通讯录里的人、不放内部链接")}{channel && limitsText(phrasing, channel) ? phrasing(`; ${channel.name}: ${limitsText(phrasing, channel)}.`, `；${channel.name}：${limitsText(phrasing, channel)}。`) : phrasing(".", "。")}</div></div></div>
    <p className="field-hint muted">{phrasing("Platform limits are defaults you can change on the Rules page, not the platforms' official rules.", "平台的字数限制是可以改的默认值（在「规矩」页面改），不代表平台官方规定。")}</p>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** A public place: its facts, the guardrails in plain words, the rules that apply, and trying a post. */
export function PublicLive({ group, onGone }: { group: Group; platforms?: unknown; onGone: () => void }) {
  const { phrasing } = useStrings()
  const channels = useChannels(), packs = usePacks(), all = useAllRules()
  const audience = useMembers("audience:public"), own = useMembers(`group:${group.id}`)
  const judge = useJudge()
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const channel = channels.data?.find((c) => c.id === group.platform)
  const handle = group.accounts.find((a) => a.fields.handle)?.fields.handle
  const off = new Set([...(audience.data?.turned_off ?? []), ...(own.data?.turned_off ?? [])].map((r) => r.id))
  const reviewed = !off.has("public_review")
  // The rules that apply to a post here: anywhere, public posts, packs attached to either, and this place's own.
  const attached = (packs.data ?? []).filter((p) => !p.off && p.scopes.some((s) => s.scope === "audience:public" || s.scope === `group:${group.id}`))
  const groupsOfRules: { key: string; label: string; href: string; rules: { id: string; kind: Parameters<typeof KindTag>[0]["kind"]; text: string; off: boolean }[] }[] = [
    { key: "global", label: phrasing("Anywhere", "任何场合"), href: "#rules/global", rules: (all.data ?? []).filter((r) => r.scope === "global" && r.when !== "as_user").map((r) => ({ ...r, off: off.has(r.id) })) },
    { key: "audience", label: phrasing("Public posts", "公开发布"), href: "#rules/audience:public", rules: (all.data ?? []).filter((r) => r.scope === "audience:public").map((r) => ({ ...r, off: off.has(r.id) })) },
    ...attached.map((p) => ({ key: p.id, label: phrasing(`Rule pack · ${p.name}`, `规矩包 · ${p.name}`), href: `#rules/pack:${p.id}`, rules: p.rules.map((r) => ({ ...r, off: off.has(r.id) })) })),
    { key: "own", label: phrasing("Only here", "只在这里"), href: `#rules/group:${group.id}`, rules: (all.data ?? []).filter((r) => r.scope === `group:${group.id}`).map((r) => ({ ...r, off: false })) },
  ].filter((g) => g.rules.length)
  const fact = (label: string, value: string, fixed = false) => fixed
    ? <div className="person-fact"><span>{label}</span><b>{value} <span className="fixed-mark"><Lock size={10} />{phrasing("fixed", "固定")}</span></b></div>
    : <button type="button" className="person-fact" onClick={() => setEditing(true)} aria-label={phrasing(`${label}: ${value}. Edit`, `${label}：${value}，点击修改`)}><span>{label}</span><b>{value || "—"}</b><Pencil size={11} className="fact-edit" aria-hidden="true" /></button>
  return <article className="contact-detail person-page public-page">
    <header className="contact-header"><span className="avatar big" aria-hidden="true">{platformInitial(channels.data, group.platform)}</span>
      <div><h2>{group.name}</h2><p>{[phrasing("Public place", "公开发布"), platformName(channels.data, group.platform), handle].filter(Boolean).join(" · ")}</p></div>
      <div className="contact-edit-button flex gap-2"><Button onClick={() => setEditing(true)}><Pencil size={14} />{phrasing("Edit", "编辑")}</Button>
        <Button aria-label={phrasing(`Delete ${group.name}`, `删除${group.name}`)} onClick={() => setDeleting(true)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></div></header>
    <div className="person-facts">
      {fact(phrasing("Platform", "平台"), platformName(channels.data, group.platform))}
      {fact(phrasing("Who reads it", "谁会看到"), group.audience_note ?? "")}
      {fact(phrasing("How much it may know", "能知道到哪一级"), phrasing("Public", "公开"), true)}
      {fact(phrasing("Signed", "署名"), phrasing("You", "你本人"), true)}
    </div>
    <section className="panel" aria-labelledby="guardrails"><h3 id="guardrails">{phrasing("Posts here always", "发到这里时，一直这样")}<span className="muted">{phrasing("readers are not known in advance", "读者事先不知道是谁")}</span></h3>
      <ul className="guardrails">
        <li><Lock size={14} /><span>{phrasing("Public information only", "只用公开信息")}<small>{phrasing("How much it may know is fixed at public: no internal schedules, customers or finances. It cannot be raised.", "能知道到哪一级固定为「公开」，内部排期、客户、财务都不会写进去。不能调高。")}</small></span></li>
        <li><Lock size={14} /><span>{phrasing("Posted as you", "用你的口吻发")}<small>{phrasing("You are the one posting; no agent footer.", "你本人在发帖，不带 agent 署名。")}</small></span></li>
        <li className={reviewed ? "" : "off"}><Eye size={14} /><span>{reviewed ? phrasing("You look first", "发之前先给你看") : phrasing("Posted without your look (turned off)", "不先给你看（已关掉）")}
          <small>{phrasing("From the rule pack Public posts. ", "来自规矩包「公开发布」。")}<a className="directory-link" href="#rules/audience:public">{reviewed ? phrasing("Turn it off on the Rules page (asks first)", "要关掉去「规矩」页面（会先确认）") : phrasing("Turn it back on on the Rules page", "去「规矩」页面重新打开")}</a></small></span></li>
        <li><Lock size={14} /><span>{phrasing("No names from your address book, no internal links", "不提通讯录里的人，不放内部链接")}<small>{phrasing("Checked automatically against the names and aliases in your address book and the addresses of links; the words are marked.", "按通讯录的名字和别名、按链接地址自动检查，会在原文里标出来。")}</small></span></li>
        <li><Lock size={14} /><span>{phrasing("Within the platform's limits", "按平台的限制写")}<small>{channel && limitsText(phrasing, channel) ? `${channel.name}：${limitsText(phrasing, channel)}。` : ""}{phrasing("Defaults you can change: ", "这些是可以改的默认值：")}<a className="directory-link" href={`#rules/channel:${group.platform}`}>{phrasing("platform settings", "平台设置")}</a></small></span></li>
      </ul></section>
    <section className="panel all-rules public-rules" aria-labelledby="public-rules"><h3 id="public-rules">{phrasing("Rules for posts here", "发到这里的规矩")}<span className="muted">{phrasing("by where they come from; click one to change it", "按来源；点一条去改")}</span></h3>
      {groupsOfRules.map((g) => <div className="rule-source-group" key={g.key}>
        <div className="rule-source-head"><a className="source-link" href={g.href}><span className="source-kind">{g.label}</span></a></div>
        {g.rules.map((r) => <div className={`rule-row ${r.off ? "overridden" : ""}`} key={r.id}><a className="rule-open" href={`${g.href}/${encodeURIComponent(r.id)}`}><KindTag kind={r.kind} /><span className="rule-text">{r.text}</span></a>
          {r.off && <small>{phrasing("turned off", "已关掉")}</small>}</div>)}
      </div>)}
    </section>
    <TryMessageLive to={group.id} name={group.name} judge={judge.data} />
    {editing && <EditPublic group={group} channels={channels.data ?? []} onClose={() => setEditing(false)} />}
    {deleting && <DeletePublic group={group} onClose={(gone) => { setDeleting(false); if (gone) onGone() }} />}
  </article>
}

function EditPublic({ group, channels, onClose }: { group: Group; channels: Channel[]; onClose: () => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [form, setForm] = useState<PublicFields>({ platform: group.platform ?? "", name: group.name, note: group.audience_note ?? "", handle: "" })
  const [error, setError] = useState<unknown>()
  const save = async () => {
    try { await write(`groups/${encodeURIComponent(group.id)}`, "PATCH", { name: form.name.trim(), platform: form.platform, audience_note: form.note.trim() }); await refresh(); onClose() } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`Edit ${group.name}`, `编辑${group.name}`)} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button><Button className="primary" disabled={!form.name.trim() || !form.platform} onClick={() => void save()}>{phrasing("Save", "保存")}</Button></>}>
    <PublicForm form={form} set={setForm} channels={channels} />
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

function DeletePublic({ group, onClose }: { group: Group; onClose: (gone: boolean) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [error, setError] = useState<unknown>()
  return <Modal open onOpenChange={(o) => !o && onClose(false)} title={phrasing(`Delete ${group.name}?`, `删除「${group.name}」？`)} footer={<>
    <Button onClick={() => onClose(false)}>{phrasing("Keep", "不删了")}</Button>
    <Button className="danger" onClick={() => void write(`groups/${encodeURIComponent(group.id)}`, "DELETE").then(async () => { await refresh(); onClose(true) }, setError)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></>}>
    <p className="muted">{phrasing("Drafts can no longer be checked for it. Logged messages are kept.", "之后不能再对它检查草稿。已经记下的消息会保留。")}</p>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

