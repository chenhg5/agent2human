// Public places (docs/api.md: groups with kind public): where readers are not
// known in advance, such as Twitter followers or WeChat Moments. Drafts to them
// are checked like any chat, with fixed guardrails: public information only,
// posted as the user, names and internal links checked; the platform is any
// name, and what it allows is a rule on its platform layer.
import { useState } from "react"
import { Eye, Lock, Pencil, Plus, Trash2 } from "lucide-react"
import type { Group } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { KindTag } from "./rules-live"
import { TryMessageLive, useJudge } from "./check-live"
import { useAllRules, useMembers, usePacks, useRefresh, write } from "./live"
import { onPlatform, PlatformInput, platformInitial, platformProblem, usePlatformLabel } from "./platforms"

function PublicForm({ form, set }: { form: PublicFields; set: (f: PublicFields) => void }) {
  const { phrasing } = useStrings()
  return <>
    <PlatformInput value={form.platform} onChange={(platform) => set({ ...form, platform })} />
    <label className="edit-field"><span>{phrasing("Name", "名字")}</span><input value={form.name} placeholder={phrasing("e.g. My Twitter", "比如：我的推特")} onChange={(e) => set({ ...form, name: e.target.value })} /></label>
    <label className="edit-field"><span>{phrasing("Who reads it", "谁会看到")}</span><textarea rows={2} value={form.note} placeholder={phrasing("e.g. followers, mostly developers", "比如：推特关注者，多是开发者")} onChange={(e) => set({ ...form, note: e.target.value })} /></label>
  </>
}
const ready = (f: PublicFields) => !!f.platform && !platformProblem(f.platform) && !!f.name.trim()
type PublicFields = { platform: string; name: string; note: string; handle: string }

/** Add a public place: platform, a name, who reads it, and your handle. */
export function NewPublicLive({ onClose }: { platforms?: unknown; onClose: (id?: string) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [form, setForm] = useState<PublicFields>({ platform: "", name: "", note: "", handle: "" })
  const [error, setError] = useState<unknown>()
  const save = async () => {
    setError(undefined)
    const id = `p_${form.platform.toLowerCase().replace(/[^a-z0-9_]/g, "") || "place"}_${Date.now().toString(36).slice(-4)}`
    try {
      await write("groups", "POST", { id, name: form.name.trim(), kind: "public", platform: form.platform, audience_note: form.note.trim(), ...(form.handle.trim() ? { handle: form.handle.trim() } : {}) })
      await refresh(); onClose(id)
    } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("New public place", "新建公开发布")} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!ready(form)} onClick={() => void save()}>{phrasing("Add", "加上")}</Button></>}>
    <PublicForm form={form} set={setForm} />
    <label className="edit-field"><span>{phrasing("Your handle (optional)", "你的账号（可选）")}</span><input value={form.handle} placeholder="@" onChange={(e) => setForm({ ...form, handle: e.target.value })} /></label>
    <div className="notice impact" role="note"><div><b>{phrasing("Posts here always", "发到这里时会一直这样")}</b>
      <div>{phrasing("Use public information only, go out as you, wait for your look first, leave out names from your address book and internal links",
        "只用公开信息；用你的口吻发；发之前先给你看；不提通讯录里的人、不放内部链接")}{phrasing(".", "。")}</div></div></div>
    <p className="field-hint muted">{phrasing("What the platform allows (say, at most 500 characters) is a rule you add on its layer afterwards.", "这个平台允许什么（比如正文不超过 500 字），之后在它那一层加规矩就行。")}</p>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** A public place: its facts, the guardrails in plain words, the rules that apply, and trying a post. */
export function PublicLive({ group, onGone }: { group: Group; platforms?: unknown; onGone: () => void }) {
  const { phrasing } = useStrings()
  const packs = usePacks(), all = useAllRules(), label = usePlatformLabel()
  const audience = useMembers("audience:public"), own = useMembers(`group:${group.id}`)
  const judge = useJudge()
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const platform = group.platform ?? ""
  const platformRules = platform ? (all.data ?? []).filter((r) => onPlatform(r, platform)) : []
  const platformHref = `#rules/platform:${encodeURIComponent(platform)}`
  const handle = group.accounts.find((a) => a.fields.handle)?.fields.handle
  const off = new Set([...(audience.data?.turned_off ?? []), ...(own.data?.turned_off ?? [])].map((r) => r.id))
  const reviewed = !off.has("public_review")
  // The rules that apply to a post here: anywhere, public posts, packs attached to either, and this place's own.
  const attached = (packs.data ?? []).filter((p) => !p.off && p.scopes.some((s) => s.scope === "audience:public" || s.scope === `group:${group.id}`))
  const groupsOfRules: { key: string; label: string; href: string; rules: { id: string; kind: Parameters<typeof KindTag>[0]["kind"]; text: string; off: boolean }[] }[] = [
    { key: "global", label: phrasing("Anywhere", "任何场合"), href: "#rules/global", rules: (all.data ?? []).filter((r) => r.scope === "global" && r.when !== "as_user").map((r) => ({ ...r, off: off.has(r.id) })) },
    { key: "audience", label: phrasing("Public posts", "公开发布"), href: "#rules/audience:public", rules: (all.data ?? []).filter((r) => r.scope === "audience:public").map((r) => ({ ...r, off: off.has(r.id) })) },
    ...attached.map((p) => ({ key: p.id, label: phrasing(`Rule pack · ${p.name}`, `规矩包 · ${p.name}`), href: `#rules/pack:${p.id}`, rules: p.rules.map((r) => ({ ...r, off: off.has(r.id) })) })),
    { key: "platform", label: phrasing(`Platform · ${label(platform)}`, `平台 · ${label(platform)}`), href: platformHref, rules: platformRules.map((r) => ({ ...r, off: off.has(r.id) })) },
    { key: "own", label: phrasing("Only here", "只在这里"), href: `#rules/group:${group.id}`, rules: (all.data ?? []).filter((r) => r.scope === `group:${group.id}`).map((r) => ({ ...r, off: false })) },
  ].filter((g) => g.rules.length)
  const fact = (label: string, value: string, fixed = false) => fixed
    ? <div className="person-fact"><span>{label}</span><b>{value} <span className="fixed-mark"><Lock size={10} />{phrasing("fixed", "固定")}</span></b></div>
    : <button type="button" className="person-fact" onClick={() => setEditing(true)} aria-label={phrasing(`${label}: ${value}. Edit`, `${label}：${value}，点击修改`)}><span>{label}</span><b>{value || "—"}</b><Pencil size={11} className="fact-edit" aria-hidden="true" /></button>
  return <article className="contact-detail person-page public-page">
    <header className="contact-header"><span className="avatar big" aria-hidden="true">{platformInitial(label(platform))}</span>
      <div><h2>{group.name}</h2><p>{[phrasing("Public place", "公开发布"), label(platform), handle].filter(Boolean).join(" · ")}</p></div>
      <div className="contact-edit-button flex gap-2"><Button onClick={() => setEditing(true)}><Pencil size={14} />{phrasing("Edit", "编辑")}</Button>
        <Button aria-label={phrasing(`Delete ${group.name}`, `删除${group.name}`)} onClick={() => setDeleting(true)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></div></header>
    <div className="person-facts">
      {fact(phrasing("Platform", "平台"), label(platform))}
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
        <li className="platform-guard"><span className="guard-icon" aria-hidden="true">{platformInitial(label(platform))}</span><span>{phrasing(`What ${label(platform)} allows`, `${label(platform)} 上的规矩`)}
          {platformRules.length > 0 ? <ul className="platform-rules">{platformRules.map((r) => <li key={r.id}><a className="rule-open" href={`${platformHref}/${encodeURIComponent(r.id)}`}><KindTag kind={r.kind} /><span>{r.text}</span></a></li>)}</ul>
            : <small>{phrasing("None yet. a2h presets nothing for a platform: add what it allows, such as a length limit.", "还没有。a2h 不替任何平台预设规矩：它允许什么（比如字数），由你来加。")}</small>}
          <a className="directory-link add-platform-rule" href={platformHref}><Plus size={12} />{phrasing("Add a rule for this platform", "给这个平台加规矩")}</a></span></li>
      </ul></section>
    <section className="panel all-rules public-rules" aria-labelledby="public-rules"><h3 id="public-rules">{phrasing("Rules for posts here", "发到这里的规矩")}<span className="muted">{phrasing("by where they come from; click one to change it", "按来源；点一条去改")}</span></h3>
      {groupsOfRules.map((g) => <div className="rule-source-group" key={g.key}>
        <div className="rule-source-head"><a className="source-link" href={g.href}><span className="source-kind">{g.label}</span></a></div>
        {g.rules.map((r) => <div className={`rule-row ${r.off ? "overridden" : ""}`} key={r.id}><a className="rule-open" href={`${g.href}/${encodeURIComponent(r.id)}`}><KindTag kind={r.kind} /><span className="rule-text">{r.text}</span></a>
          {r.off && <small>{phrasing("turned off", "已关掉")}</small>}</div>)}
      </div>)}
    </section>
    <TryMessageLive to={group.id} name={group.name} judge={judge.data} />
    {editing && <EditPublic group={group} onClose={() => setEditing(false)} />}
    {deleting && <DeletePublic group={group} onClose={(gone) => { setDeleting(false); if (gone) onGone() }} />}
  </article>
}

function EditPublic({ group, onClose }: { group: Group; onClose: () => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [form, setForm] = useState<PublicFields>({ platform: group.platform ?? "", name: group.name, note: group.audience_note ?? "", handle: "" })
  const [error, setError] = useState<unknown>()
  const save = async () => {
    try { await write(`groups/${encodeURIComponent(group.id)}`, "PATCH", { name: form.name.trim(), platform: form.platform, audience_note: form.note.trim() }); await refresh(); onClose() } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`Edit ${group.name}`, `编辑${group.name}`)} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button><Button className="primary" disabled={!ready(form)} onClick={() => void save()}>{phrasing("Save", "保存")}</Button></>}>
    <PublicForm form={form} set={setForm} />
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

