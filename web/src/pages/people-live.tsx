// "People" on the real API: list, filters, batch edits, new and delete, a person's
// page with what to keep in mind, all rules, trying a message and accounts, and a
// chat's page.
import { useEffect, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, CircleCheck, Pencil, Plus, Star, Tag as TagIcon, Trash2, UserPlus, X } from "lucide-react"
import { api, type Account, type Contact, type Group, type Platform, type SetupView } from "../api"
import { familiarityName, useStrings } from "../strings"
import { Avatar, avatarURL, Button, ContextSelect, GuessMark, Panel, SearchField } from "../components/ui"
import { SplitView } from "../components/split"
import { VoiceCorrections } from "../components/voice"
import { AvatarButton, AvatarHint, useAvatarEdit } from "../components/avatar-edit"
import { FormatPickDialog, useFormats, useScopeName } from "./formats"
import { ErrorNotice, type Catalog } from "../components/common"
import { ContactEditor } from "../components/contact-edit"
import { fieldLabel } from "../components/accounts"
import { Modal } from "./manage"
import { AllRulesLive, ScopeRules } from "./rules-live"
import { useContacts, useGroups, usePersonRules, useRoles, useTags, useRefresh, useSetup, write } from "./live"
import { TryMessageLive, useJudge } from "./check-live"
import { identityMode, modeNames, SigningDialog, VoiceExamples } from "./signing"
import { NewPublicLive, PublicLive } from "./public"
import { PlatformCombo, platformInitial, usePlatformLabel } from "./platforms"
import { SaidQuote, ViaChip } from "../components/trail"


export function PeopleLive({ current, onSelect, platforms }: { current: string; onSelect: (id: string) => void; platforms: Platform[] }) {
  const { phrasing } = useStrings()
  const contacts = useContacts(), groups = useGroups(), roles = useRoles(), tags = useTags(), platformLabel = usePlatformLabel()
  const [query, setQuery] = useState("")
  const [fromSetupLink] = useState(() => { try { return sessionStorage.getItem("people-unconfirmed") === "1" } catch { return false } })
  const [filter, setFilter] = useState(() => ({ role: "", tag: "", channel: "", unconfirmed: fromSetupLink }))
  useEffect(() => { sessionStorage.removeItem("people-unconfirmed") }, [])
  const [selected, setSelected] = useState<string[]>([])
  const [tab, setTab] = useState<"people" | "chats" | "public">("people")
  const [creatingPublic, setCreatingPublic] = useState(false)
  // Opening a chat or a public place (a link, search) shows its tab.
  useEffect(() => { const g = groups.data?.find((x) => x.id === current); if (g) setTab(g.audience === "public" ? "public" : "chats") }, [current, groups.data])
  const [creating, setCreating] = useState(false)
  if (contacts.error || groups.error) return <div className="content-state"><ErrorNotice error={contacts.error ?? groups.error} /></div>
  if (!contacts.data || !groups.data || !roles.data) return <p className="content-state muted" role="status">{phrasing("Loading…", "正在加载…")}</p>
  const roleName = (id?: string) => roles.data.find((r) => r.id === id)?.name ?? id ?? ""
  const people = contacts.data.filter((c) => (!filter.role || c.roles.some((r) => r.role === filter.role))
    && (!filter.tag || c.tags.includes(filter.tag)) && (!filter.channel || c.accounts.some((a) => a.platform === filter.channel))
    && (!filter.unconfirmed || !c.confirmed_by_user)
    && [c.name, c.title, c.org, ...c.tags, ...c.aliases].join(" ").toLowerCase().includes(query.trim().toLowerCase()))
  const matchesGroup = (g: Group) => g.name.toLowerCase().includes(query.trim().toLowerCase()) || (g.audience_note ?? "").toLowerCase().includes(query.trim().toLowerCase())
  const publics = groups.data.filter((g) => g.audience === "public" && !filter.role && !filter.tag && !filter.unconfirmed && matchesGroup(g))
  const chats = groups.data.filter((g) => g.audience !== "public" && !filter.role && !filter.tag && !filter.unconfirmed && (!filter.channel || g.accounts.some((a) => a.platform === filter.channel))
    && g.name.toLowerCase().includes(query.trim().toLowerCase()))
  // A link to someone who is not here (deleted, or from another a2h) says so instead of opening someone else.
  const missing = !!current && !contacts.data.some((c) => c.id === current) && !groups.data.some((g) => g.id === current)
  const active = missing ? undefined : contacts.data.find((c) => c.id === current) ?? (groups.data.find((g) => g.id === current) ? undefined : contacts.data[0])
  const activeGroup = active ? undefined : groups.data.find((g) => g.id === current)
  const channels = [...new Set([...contacts.data, ...groups.data].flatMap((x) => x.accounts.map((a) => a.platform)))]
  const catalog: Catalog = { contacts: contacts.data, groups: groups.data, roles: roles.data, scenarios: [], channels: [] }
  const toggle = (id: string) => setSelected((before) => before.includes(id) ? before.filter((x) => x !== id) : [...before, id])
  const unconfirmed = contacts.data.filter((c) => !c.confirmed_by_user).length
  return <SplitView id="people" list={<div className="contact-list">
      <div className="list-header">
        <div className="list-top">
          <SearchField label={phrasing("Search people and chats", "搜索人和群")} value={query} onChange={setQuery} />
        </div>
        <div className="people-filters" role="group" aria-label={phrasing("Filter", "筛选")}>
          <ContextSelect compact label={phrasing("Role", "角色")} empty={phrasing("Any role", "全部角色")} value={filter.role} choices={roles.data.map(({ id, name }) => ({ id, name }))} onChange={(role) => setFilter({ ...filter, role })} />
          <ContextSelect compact label={phrasing("Tag", "标签")} empty={phrasing("Any tag", "全部标签")} value={filter.tag} choices={(tags.data ?? []).map(({ name }) => ({ id: name, name }))} onChange={(tag) => setFilter({ ...filter, tag })} />
          <ContextSelect compact label={phrasing("Platform", "平台")} empty={phrasing("Any platform", "全部平台")} value={filter.channel} choices={channels.map((id) => ({ id, name: platformLabel(id) }))} onChange={(channel) => setFilter({ ...filter, channel })} />
          {unconfirmed > 0 && <Button className="filter-button" aria-pressed={filter.unconfirmed} onClick={() => setFilter({ ...filter, unconfirmed: !filter.unconfirmed })}>{phrasing("Unconfirmed", "未确认")} {unconfirmed}</Button>}
        </div>
        <div className="list-tabs three" role="tablist" aria-label={phrasing("Show", "显示")}>
          <Button role="tab" aria-selected={tab === "people"} onClick={() => setTab("people")}>{phrasing("People", "人")}<span className="nav-count">{people.length}</span></Button>
          <Button role="tab" aria-selected={tab === "chats"} onClick={() => setTab("chats")}>{phrasing("Group chats", "群")}<span className="nav-count">{chats.length}</span></Button>
          <Button role="tab" aria-selected={tab === "public"} onClick={() => setTab("public")}>{phrasing("Public", "公开")}<span className="nav-count">{publics.length}</span></Button>
        </div>
      </div>
      <SetupBanner fromLink={fromSetupLink} />
      {selected.length > 0 && <BatchLive ids={selected} roles={catalog.roles} tags={(tags.data ?? []).map((t) => t.name)} onDone={() => setSelected([])} />}
      <div className={`list-body ${selected.length ? "selecting" : ""}`} role="tabpanel" aria-label={tab === "people" ? phrasing("People", "人") : tab === "chats" ? phrasing("Group chats", "群") : phrasing("Public", "公开")}>
        {tab === "people" && people.map((c) => <div className="select-row" key={c.id}>
            <input type="checkbox" aria-label={phrasing(`Select ${c.name}`, `选择${c.name}`)} checked={selected.includes(c.id)} onChange={() => toggle(c.id)} />
            <button type="button" className="contact-row" aria-current={c.id === active?.id} onClick={() => onSelect(c.id)}>
              <Avatar name={c.name} src={avatarURL(c.id, c.has_avatar)} />
              <span className="min-w-0"><b>{c.name}</b><small>{[roleName(c.primary_role), c.title].filter(Boolean).join(" · ")}</small></span>
              {!c.confirmed_by_user && <span className="guess-mark ml-auto">{phrasing("Guessed", "推测")}</span>}
            </button></div>)}
        {tab === "chats" && chats.map((g) => <div className="select-row" key={g.id}>
            <button type="button" className="contact-row" aria-current={g.id === activeGroup?.id} onClick={() => onSelect(g.id)}>
              <span className="avatar" aria-hidden="true">#</span>
              <span className="min-w-0"><b>{g.name}</b><small>{phrasing(`${g.members.length} members`, `${g.members.length} 人`)}{g.purpose ? ` · ${g.purpose}` : ""}</small></span>
            </button></div>)}
        {tab === "public" && publics.map((g) => <div className="select-row" key={g.id}>
            <button type="button" className="contact-row" aria-current={g.id === activeGroup?.id} onClick={() => onSelect(g.id)}>
              <span className="avatar" aria-hidden="true">{platformInitial(platformLabel(g.platform))}</span>
              <span className="min-w-0"><b>{g.name}</b><small>{[platformLabel(g.platform), g.audience_note].filter(Boolean).join(" · ")}</small></span>
            </button></div>)}
        {tab === "public" && !publics.length && <p className="muted px-3 py-4">{phrasing("Nowhere public yet. Add your Twitter, WeChat Moments or another public place to check posts before they go out.", "还没有公开发布的地方。加上你的推特、朋友圈或别的公开平台，发之前就能先检查。")}</p>}
        {tab === "people" && !people.length && chats.length > 0 && <button type="button" className="link-button other-tab-hint" onClick={() => setTab("chats")}>{phrasing(`No people match; ${chats.length} chats do`, `没有符合的人；有 ${chats.length} 个群符合`)}</button>}
        {tab === "chats" && !chats.length && people.length > 0 && <button type="button" className="link-button other-tab-hint" onClick={() => setTab("people")}>{phrasing(`No chats match; ${people.length} people do`, `没有符合的群；有 ${people.length} 个人符合`)}</button>}
        {tab !== "public" && !people.length && !chats.length && <p className="muted px-3 py-4">{phrasing("Nobody matches.", "没有符合的人。")}</p>}
      </div>
      <div className="list-footer">{tab === "public"
        ? <Button className="list-add" onClick={() => setCreatingPublic(true)}><Plus size={15} />{phrasing("New public place", "新建公开发布")}</Button>
        : <Button className="list-add" onClick={() => setCreating(true)}><UserPlus size={15} />{phrasing("New contact", "新建联系人")}</Button>}</div>
    </div>}>
    {missing ? <div className="contact-detail"><div className="notice deep-link-missing" role="status"><b>{phrasing(`There is no one with the id ${current} here.`, `这里没有 ${current} 这个人或群。`)}</b>
        <span>{phrasing("They may have been deleted or merged, or the link is from another a2h.", "可能已经删除或合并了，或者这个链接来自另一份 a2h。")}</span>
        <a href="#people" className="directory-link">{phrasing("See everyone", "看看所有人")}</a></div></div>
      : active ? <PersonLive key={active.id} contact={active} catalog={catalog} platforms={platforms} onGone={() => onSelect("")} />
      : activeGroup?.audience === "public" ? <PublicLive key={activeGroup.id} group={activeGroup} platforms={platforms} onGone={() => onSelect("")} />
      : activeGroup ? <GroupLive key={activeGroup.id} group={activeGroup} catalog={catalog} onPerson={onSelect} />
      : <p className="content-state muted">{phrasing("No contacts yet. Add one, or ask the agent to run setup.", "还没有联系人。新建一个，或者让 agent 做一次 setup。")}</p>}
    {creatingPublic && <NewPublicLive platforms={platforms} onClose={(id) => { setCreatingPublic(false); if (id) onSelect(id) }} />}
    {creating && <NewContactLive roles={catalog.roles} platforms={platforms} onClose={(id) => { setCreating(false); if (id) onSelect(id) }} />}
  </SplitView>
}

/** While setup waits for the user: what it imported, and Confirm all (the agent is waiting on it). */
function SetupBanner({ fromLink = false }: { fromLink?: boolean }) {
  const { phrasing, locale } = useStrings()
  const refresh = useRefresh()
  const setup = useSetup()
  const [error, setError] = useState<unknown>()
  const [justConfirmed, setJustConfirmed] = useState(false)
  const view = setup.data
  // Once confirmed, the banner shows only right after confirming or when a setup link brought the user here.
  if (!view || view.done && !justConfirmed && !fromLink) return null
  const { guessed, confirmed, pending } = view.progress
  const s = view.session
  return <div className={`setup-banner ${view.done ? "done" : ""}`} role="region" aria-label={phrasing("Setup", "导入")}>
    {view.done ? <div className="setup-confirmed"><p><CircleCheck size={15} />{phrasing("Setup confirmed. You can still change anyone.", "导入已确认，仍然可以随时修改。")}
      {s.confirmed_at && <span className="muted"> {new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }).format(new Date(s.confirmed_at))}</span>}
      <ViaChip via={s.confirmed_via} /></p><SaidQuote said={s.confirmed_said} /></div> : <>
      <p><b>{phrasing(`Setup imported ${guessed + confirmed} people`, `导入了 ${guessed + confirmed} 个人`)}</b>
        {phrasing(` · ${guessed} guessed${pending ? `, ${pending} the agent will ask you about` : ""}`, ` · ${guessed} 个是推测的${pending ? `，还有 ${pending} 个 agent 会问你` : ""}`)}</p>
      <Button className="primary" onClick={() => { setError(undefined); write("setup/confirm", "POST", {}).then(() => { setJustConfirmed(true); return refresh() }, setError) }}><Check size={14} />{phrasing("Confirm all", "全部确认")}</Button>
    </>}
    {error != null && <ErrorNotice error={error} />}
  </div>
}

function BatchLive({ ids, roles, tags, onDone }: { ids: string[]; roles: Catalog["roles"]; tags: string[]; onDone: () => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [error, setError] = useState<unknown>()
  const [tag, setTag] = useState("")
  const [done, setDone] = useState("")
  const send = async (change: Record<string, string[]>, message: string) => {
    setError(undefined); setDone("")
    try { await write("contacts/batch", "POST", { ids, ...change }); await refresh(); setDone(message) } catch (e) { setError(e) }
  }
  return <div className="batch-bar" role="toolbar" aria-label={phrasing("Selected people", "已选的人")}>
    <div className="batch-head"><b>{phrasing(`${ids.length} selected`, `已选 ${ids.length} 人`)}</b>
      <Button className="subtle" onClick={onDone}>{phrasing("Clear selection", "取消选择")}</Button></div>
    <form className="batch-row" onSubmit={(e) => { e.preventDefault(); const t = tag.trim(); if (t) { void send({ add_tags: [t] }, phrasing(`Added “${t}” to ${ids.length}`, `已给 ${ids.length} 人加上「${t}」`)); setTag("") } }}>
      <span className="batch-label">{phrasing("Add tag", "加标签")}</span>
      <input list="batch-tags" aria-label={phrasing("Tag to add", "要加的标签")} placeholder={phrasing("Type or pick a tag", "输入或选一个标签")} value={tag} onChange={(e) => setTag(e.target.value)} />
      <datalist id="batch-tags">{tags.map((t) => <option key={t} value={t} />)}</datalist>
      <Button type="submit" disabled={!tag.trim()}>{phrasing("Add", "加上")}</Button>
    </form>
    <div className="batch-row"><span className="batch-label">{phrasing("Remove tag", "去掉标签")}</span>
      <ContextSelect compact label={phrasing("Remove tag", "去掉标签")} empty={phrasing("Pick a tag", "选一个标签")} value="" choices={tags.map((t) => ({ id: t, name: t }))}
        onChange={(t) => t && void send({ remove_tags: [t] }, phrasing(`Removed “${t}” from ${ids.length}`, `已从 ${ids.length} 人去掉「${t}」`))} /></div>
    <div className="batch-row"><span className="batch-label">{phrasing("Add role", "加角色")}</span>
      <ContextSelect compact label={phrasing("Add role", "加角色")} empty={phrasing("Pick a role", "选一个角色")} value="" choices={roles.map(({ id, name }) => ({ id, name }))}
        onChange={(r) => r && void send({ add_roles: [r] }, phrasing(`Added the role to ${ids.length}`, `已给 ${ids.length} 人加上这个角色`))} /></div>
    {done && <p className="batch-done" role="status"><Check size={13} />{done}</p>}
    {error != null && <div className="batch-error"><ErrorNotice error={error} /></div>}
  </div>
}

function PersonLive({ contact, catalog, platforms, onGone }: { contact: Contact; catalog: Catalog; platforms: Platform[]; onGone: () => void }) {
  const { phrasing, t } = useStrings()
  const client = useQueryClient()
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const judge = useJudge()
  const roleName = (id?: string) => catalog.roles.find((r) => r.id === id)?.name ?? id ?? ""
  const guessed = contact.guessed ?? {}
  const mode = identityMode(contact.knobs)
  const [signing, setSigning] = useState(false)
  const [picking, setPicking] = useState(false)
  const personRules = usePersonRules(contact.id)
  const formats = useFormats()
  const fmtKnob = personRules.data?.knobs.find((k) => k.path === "format.template")
  const fmtId = typeof fmtKnob?.value === "string" ? fmtKnob.value : undefined
  const fmtName = formats.data?.find((f) => f.id === fmtId)?.name ?? fmtId
  const sourceLabel = (src?: { layer: string; scope: string; name: string }) => !src ? undefined : src.layer === "contact" ? phrasing("only for them", "只对 TA") : src.layer === "global" ? phrasing("anywhere", "任何场合") : scopeName(src.scope)
  const scopeName = useScopeName()
  const confirm = async () => { await api(`contacts/${encodeURIComponent(contact.id)}/confirm`, undefined, undefined, "POST"); await client.invalidateQueries() }
  const fact = (label: string, value: string, field?: string, open = () => setEditing(true)) => <button type="button" className="person-fact" onClick={open}
    aria-label={phrasing(`${label}: ${value || "—"}. Edit`, `${label}：${value || "—"}，点击修改`)}><span>{label}</span><b>{value || "—"}</b>
    {field && guessed[field] && <GuessMark evidence={contact.evidence} />}<Pencil size={11} className="fact-edit" aria-hidden="true" /></button>
  return <article className="contact-detail person-page">
    {editing ? <EditingHeader contact={contact} /> : <header className={`contact-header ${contact.title || contact.org || contact.tags.length ? "" : "name-only"}`}>
      <Avatar name={contact.name} large src={avatarURL(contact.id, contact.has_avatar)} />
      <div><h2>{contact.name}</h2><p>{[contact.title, contact.org].filter(Boolean).join(" · ")}</p>
        <div className="contact-tags">{contact.tags.map((tag) => <span className="chip" key={tag}><TagIcon size={11} />{tag}</span>)}</div></div>
      {!editing && <div className="contact-edit-button flex gap-2"><Button onClick={() => setEditing(true)}><Pencil size={14} />{phrasing("Edit", "编辑")}</Button>
        <Button aria-label={phrasing(`Delete ${contact.name}`, `删除${contact.name}`)} onClick={() => setDeleting(true)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></div>}
    </header>}
    {editing ? <ContactEditor contact={contact} data={catalog} onDone={() => setEditing(false)} /> : <>
      <div className="person-facts">
        {fact(phrasing("Relationship", "关系"), roleName(contact.primary_role), "role")}
        {fact(phrasing("How well you know them", "熟悉程度"), contact.familiarity ? t(familiarityName(contact.familiarity)) : "", "familiarity")}
        {fact(phrasing("How much they may know", "能知道到哪一级"), t(contact.clearance), "clearance")}
        {fact(phrasing("Signed", "署名"), phrasing(...modeNames[mode]), undefined, () => setSigning(true))}
        {fact(phrasing("Message format", "消息格式"), mode !== "agent" ? (fmtName ? phrasing(`None while sent as you (${fmtName})`, `代你发时不用（${fmtName}）`) : phrasing("None", "不用"))
          : fmtName ? fmtName + (fmtKnob && fmtKnob.source.layer !== "contact" ? ` · ${sourceLabel(fmtKnob.source)}` : "") : phrasing("None", "不用"), undefined, () => setPicking(true))}
      </div>
      {Object.keys(guessed).length > 0 && <div className="guess-banner"><div><b>{phrasing("Some of this was guessed by setup", "部分信息是 setup 推测的")}</b>
        <ul>{contact.evidence?.map((e) => <li key={e}>{e}</li>)}</ul></div><Button onClick={() => void confirm()}><Check size={14} />{phrasing("Looks right", "没问题")}</Button></div>}
      <AboutPerson contact={contact} onEdit={() => setEditing(true)} />
      <AllRulesLive id={contact.id} name={contact.name} />
      <VoiceExamples id={contact.id} name={contact.name} ghost={mode !== "agent"} />
      <VoiceCorrections id={contact.id} name={contact.name} ghost={mode !== "agent"} />
      <TryMessageLive to={contact.id} name={contact.name} judge={judge.data} ghost={mode} format={mode === "agent" ? fmtId : undefined} />
      <div className="person-more">
        <AccountsLive owner={contact} platforms={platforms} />
        <Panel title={phrasing("Chats", "所在的群")}>{contact.groups.map((g) => <p className="plain-row" key={g.group}>{g.name}{g.key && <small className="chip ml-2">{t("keyMember")}</small>}</p>)}
          {!contact.groups.length && <p className="plain-row muted">{phrasing("None", "没有")}</p>}</Panel>
      </div>
    </>}
    {deleting && <DeleteLive contact={contact} onClose={(gone) => { setDeleting(false); if (gone) onGone() }} />}
    {signing && <SigningDialog kind="contacts" id={contact.id} name={contact.name} mode={mode} onClose={() => setSigning(false)} />}
    {picking && <FormatPickDialog name={contact.name} current={fmtId} from={sourceLabel(fmtKnob?.source)} ghost={mode !== "agent"} onClose={() => setPicking(false)}
      targets={[{ scope: `contact:${contact.id}`, label: phrasing(`Only for ${contact.name}`, `只对${contact.name}`) },
        ...(fmtKnob && fmtKnob.source.layer !== "contact" ? [{ scope: fmtKnob.source.scope, label: scopeName(fmtKnob.source.scope) }] : [])]} />}
  </article>
}

/** What the edit form keeps that the facts do not show: other names, responsibilities and notes. */
function AboutPerson({ contact, onEdit }: { contact: Contact; onEdit: () => void }) {
  const { phrasing, t } = useStrings()
  const aliases = contact.aliases ?? [], duties = contact.responsibilities ?? [], notes = contact.notes?.trim()
  if (!aliases.length && !duties.length && !notes) return null
  return <section className="panel about-person" aria-labelledby="about-person">
    <h3 id="about-person">{phrasing(`About ${contact.name}`, `关于${contact.name}`)}
      <Button className="subtle ml-auto" onClick={onEdit}><Pencil size={13} />{phrasing("Change", "修改")}</Button></h3>
    {aliases.length > 0 && <div className="kv about-row"><span>{t("aliases")}</span><span className="about-chips">{aliases.map((a) => <span key={a} className="chip static">{a}</span>)}</span></div>}
    {duties.length > 0 && <div className="kv about-row"><span>{t("responsibilities")}</span><span className="about-chips">{duties.map((d) => <span key={d} className="chip static">{d}</span>)}</span></div>}
    {notes && <div className="kv about-row"><span>{t("notes")}</span><p className="about-notes">{notes}</p></div>}
  </section>
}

/** The header while editing: the photo is a button, and a picture can be dropped or pasted onto it. */
function EditingHeader({ contact }: { contact: Contact }) {
  const edit = useAvatarEdit(contact)
  return <header className={`contact-header editing ${edit.dragging ? "dragging" : ""}`} {...edit.drop}>
    <AvatarButton contact={contact} edit={edit} />
    <div><h2>{contact.name}</h2><AvatarHint contact={contact} edit={edit} /></div>
  </header>
}

/** Accounts per platform: several each, one primary, add and remove. */
function AccountsLive({ owner, platforms }: { owner: Contact; platforms: Platform[] }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const [adding, setAdding] = useState(false)
  const [platform, setPlatform] = useState(platforms[0]?.id ?? "")
  const [value, setValue] = useState("")
  const [primary, setPrimary] = useState(false)
  const [error, setError] = useState<unknown>()
  const base = `contacts/${encodeURIComponent(owner.id)}/accounts`
  const idField = platforms.find((p) => p.id === platform)?.id_fields[0]?.name ?? "user_id"
  const run = async (fn: () => Promise<unknown>) => { setError(undefined); try { await fn(); await refresh() } catch (e) { setError(e) } }
  const makePrimary = (account: Account) => run(async () => {
    // Fields come back masked; fetch the clear values of this one platform to send them back unchanged.
    const clear = await api<Account[]>(`${base}?${new URLSearchParams({ reveal: "1", platform: account.platform })}`)
    const same = clear.find((a) => (a.label ?? "") === (account.label ?? "")) ?? account
    await write(`${base}/${encodeURIComponent(account.platform)}`, "PUT", { label: account.label, fields: same.fields, primary: true })
  })
  return <Panel title={<>{phrasing("Accounts", "账号")}<Button className="subtle ml-auto" onClick={() => setAdding(!adding)}><Plus size={13} />{phrasing("Add", "加一个")}</Button></>}>
    {owner.accounts.map((a) => {
      const name = platforms.find((p) => p.id === a.platform)?.name ?? a.platform
      const [field, shown] = Object.entries(a.fields).find(([f]) => a.masked?.includes(f)) ?? Object.entries(a.fields)[0] ?? ["", ""]
      const label = fieldLabel(a.platform, field)
      return <div className="kv account-line" key={a.platform + (a.label ?? "")}>
        <span>{name}{a.label && <small className="muted"> · {a.label}</small>}</span>
        <span><code>{shown}</code> <small className="muted">{label ? phrasing(...label) : field}</small></span>
        <span className="flex items-center gap-1">{a.primary ? <span className="chip"><Star size={11} fill="currentColor" />{phrasing("Main", "主账号")}</span>
          : <Button className="subtle" onClick={() => void makePrimary(a)}>{phrasing("Make main", "设为主账号")}</Button>}
          <Button className="icon-button" aria-label={phrasing(`Remove ${name} account`, `删除${name}账号`)}
            onClick={() => void run(() => write(`${base}/${encodeURIComponent(a.platform)}${a.label ? `?label=${encodeURIComponent(a.label)}` : ""}`, "DELETE"))}><X size={13} /></Button></span>
      </div>
    })}
    {!owner.accounts.length && <p className="plain-row muted">{phrasing("No accounts yet.", "还没有账号。")}</p>}
    {adding && <form className="plain-row account-add" onSubmit={(e) => { e.preventDefault(); void run(async () => {
      await write(`${base}/${encodeURIComponent(platform)}`, "PUT", { fields: { [idField]: value.trim() }, primary }); setValue(""); setAdding(false) }) }}>
      <PlatformCombo label={phrasing("Platform", "平台")} value={platform} known={platforms.map(({ id, name }) => ({ id, name }))} onChange={setPlatform} />
      <input aria-label={idField} placeholder={idField} value={value} onChange={(e) => setValue(e.target.value)} />
      <label className="primary-account"><input type="checkbox" checked={primary} onChange={(e) => setPrimary(e.target.checked)} />{phrasing("Main", "主账号")}</label>
      <Button type="submit" className="primary" disabled={!value.trim()}>{phrasing("Add", "加上")}</Button>
    </form>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
  </Panel>
}

function DeleteLive({ contact, onClose }: { contact: Contact; onClose: (gone: boolean) => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const path = `contacts/${encodeURIComponent(contact.id)}`
  const [preview, setPreview] = useState<{ rules_removed: string[]; messages_kept: number }>()
  const [error, setError] = useState<unknown>()
  useEffect(() => { write<{ rules_removed: string[]; messages_kept: number }>(path, "DELETE", undefined, true).then(setPreview, setError) }, [path])
  return <Modal open onOpenChange={(o) => !o && onClose(false)} title={phrasing(`Delete ${contact.name}?`, `删除${contact.name}？`)} footer={<>
    <Button onClick={() => onClose(false)}>{phrasing("Keep", "不删了")}</Button>
    <Button className="danger" disabled={!preview} onClick={() => void write(path, "DELETE").then(async () => { await refresh(); onClose(true) }, setError)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></>}>
    {preview ? <ul className="delete-effects">
      <li>{preview.rules_removed.length ? phrasing(`The ${preview.rules_removed.length} rules only for them are deleted too.`, `只对 TA 的 ${preview.rules_removed.length} 条规矩会一起删除。`) : phrasing("They have no rules of their own.", "TA 没有只对自己的规矩。")}</li>
      <li>{phrasing("Their accounts, tags and chat memberships go with them.", "TA 的账号、标签和所在群的成员关系一起去掉。")}</li>
      <li>{phrasing(`Message records stay (${preview.messages_kept}).`, `消息记录保留（${preview.messages_kept} 条）。`)}</li>
    </ul> : !error && <p className="muted">{phrasing("Checking what goes with them…", "正在看会影响什么…")}</p>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

function NewContactLive({ roles, platforms, onClose }: { roles: Catalog["roles"]; platforms: Platform[]; onClose: (id?: string) => void }) {
  const { phrasing, t } = useStrings()
  const refresh = useRefresh()
  const [form, setForm] = useState({ name: "", honorific: "", role: "", tags: "", familiarity: "" })
  const [accounts, setAccounts] = useState([{ platform: platforms[0]?.id ?? "email", value: "", primary: true }])
  const [error, setError] = useState<unknown>()
  const idField = (platform: string) => platforms.find((p) => p.id === platform)?.id_fields[0]?.name ?? "user_id"
  const create = async () => {
    setError(undefined)
    try {
      const result = await write<{ contact: Contact }>("contacts", "POST", {
        name: form.name.trim(), ...(form.honorific.trim() && { honorific: form.honorific.trim() }),
        ...(form.role && { roles: [form.role], primary_role: form.role }), ...(form.familiarity && { familiarity: form.familiarity }),
        ...(form.tags.trim() && { tags: form.tags.split(/[,，、]/).map((s) => s.trim()).filter(Boolean) }),
        accounts: accounts.filter((a) => a.value.trim()).map((a) => ({ platform: a.platform, fields: { [idField(a.platform)]: a.value.trim() }, primary: a.primary })),
      })
      await refresh()
      onClose(result.contact.id)
    } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("New contact", "新建联系人")} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button><Button className="primary" disabled={!form.name.trim()} onClick={() => void create()}>{phrasing("Create", "创建")}</Button></>}>
    <label className="edit-field"><span>{phrasing("Name", "名字")} *</span><input autoFocus value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
    <label className="edit-field"><span>{phrasing("Call them", "称呼")}</span><input value={form.honorific} onChange={(e) => setForm({ ...form, honorific: e.target.value })} /></label>
    <div className="edit-field"><span>{phrasing("Relationship", "关系")}</span><ContextSelect label={phrasing("Relationship", "关系")} empty={phrasing("None", "无")} value={form.role} choices={roles.map(({ id, name }) => ({ id, name }))} onChange={(role) => setForm({ ...form, role })} /></div>
    <div className="edit-field"><span>{phrasing("How well you know them", "熟悉程度")}</span><ContextSelect label={phrasing("How well you know them", "熟悉程度")} empty={phrasing("Not set", "未设置")} value={form.familiarity}
      choices={(["stranger", "acquaintance", "familiar", "close"] as const).map((id) => ({ id, name: t(familiarityName(id)) }))} onChange={(familiarity) => setForm({ ...form, familiarity })} /></div>
    <label className="edit-field"><span>{phrasing("Tags", "标签")}</span><input placeholder={phrasing("Comma separated", "用逗号分开")} value={form.tags} onChange={(e) => setForm({ ...form, tags: e.target.value })} /></label>
    <div className="edit-field accounts-field"><span>{phrasing("Accounts", "账号")}</span><div className="account-rows">
      {accounts.map((a, i) => <div className="account-row" key={i}>
        <PlatformCombo label={phrasing("Platform", "平台")} value={a.platform} known={platforms.map(({ id, name }) => ({ id, name }))}
          onChange={(platform) => setAccounts(accounts.map((x, j) => j === i ? { ...x, platform } : x))} />
        <input aria-label={idField(a.platform)} placeholder={idField(a.platform)} value={a.value} onChange={(e) => setAccounts(accounts.map((x, j) => j === i ? { ...x, value: e.target.value } : x))} />
        <label className="primary-account"><input type="radio" name="primary" checked={a.primary} onChange={() => setAccounts(accounts.map((x, j) => ({ ...x, primary: j === i })))} />{phrasing("Main", "主账号")}</label>
      </div>)}
      <Button className="subtle" onClick={() => setAccounts([...accounts, { platform: platforms[0]?.id ?? "email", value: "", primary: false }])}><Plus size={13} />{phrasing("Add an account", "加一个账号")}</Button>
    </div></div>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

function GroupLive({ group, catalog, onPerson }: { group: Group; catalog: Catalog; onPerson: (id: string) => void }) {
  const { phrasing, t } = useStrings()
  const refresh = useRefresh()
  const [error, setError] = useState<unknown>()
  const base = `groups/${encodeURIComponent(group.id)}/members`
  const run = async (fn: () => Promise<unknown>) => { setError(undefined); try { await fn(); await refresh() } catch (e) { setError(e) } }
  const outside = catalog.contacts.filter((c) => !group.members.some((m) => m.contact === c.id))
  const judge = useJudge()
  const groupMode = identityMode(group.knobs)
  const [signing, setSigning] = useState(false)
  const [picking, setPicking] = useState(false)
  const formats = useFormats()
  const groupFmt = (group.knobs?.format as { template?: string } | undefined)?.template
  const groupFmtName = formats.data?.find((f) => f.id === groupFmt)?.name ?? groupFmt
  return <article className="contact-detail person-page">
    {signing && <SigningDialog kind="groups" id={group.id} name={group.name} mode={groupMode} onClose={() => setSigning(false)} />}
    <header className="contact-header"><span className="avatar big" aria-hidden="true">#</span>
      <div><h2>{group.name}</h2><p>{[t(group.kind), group.purpose].filter(Boolean).join(" · ")}</p></div></header>
    <div className="person-facts"><div className="person-fact"><span>{phrasing("How much it may know", "能知道到哪一级")}</span><b>{t(group.clearance)}</b></div>
      <div className="person-fact"><span>{phrasing("Members", "成员")}</span><b>{group.members.length}</b></div>
      <button type="button" className="person-fact" onClick={() => setSigning(true)} aria-label={phrasing(`Signed: ${phrasing(...modeNames[groupMode])}. Change`, `署名：${phrasing(...modeNames[groupMode])}，点击修改`)}>
        <span>{phrasing("Signed", "署名")}</span><b>{phrasing(...modeNames[groupMode])}</b><Pencil size={11} className="fact-edit" aria-hidden="true" /></button>
      <button type="button" className="person-fact" onClick={() => setPicking(true)} aria-label={phrasing(`Message format: ${groupFmtName ?? "none"}. Change`, `消息格式：${groupFmtName ?? "不用"}，点击修改`)}>
        <span>{phrasing("Message format", "消息格式")}</span><b>{groupMode !== "agent" ? phrasing("None while sent as you", "代你发时不用") : groupFmtName ?? phrasing("None set here", "这里没设")}</b><Pencil size={11} className="fact-edit" aria-hidden="true" /></button></div>
    {picking && <FormatPickDialog name={group.name} current={groupFmt} ghost={groupMode !== "agent"} onClose={() => setPicking(false)}
      targets={[{ scope: `group:${group.id}`, label: group.name }]} />}
    <ScopeRules scope={`group:${group.id}`} title={phrasing("Rules in this chat", "在这个群里的规矩")} />
    <TryMessageLive to={group.id} name={group.name} judge={judge.data} ghost={groupMode} format={groupMode === "agent" ? groupFmt : undefined} />
    <Panel title={phrasing("Members", "成员")}>
      {group.members.map((m) => <div className="kv" key={m.contact}>
        <a href={`#people/${m.contact}`} className="directory-link" onClick={(e) => { e.preventDefault(); onPerson(m.contact) }}>{m.name}</a>
        <span className="muted">{m.role ?? ""}</span>
        <span className="flex gap-1"><Button className="subtle" aria-pressed={m.key} onClick={() => void run(() => write(`${base}/${encodeURIComponent(m.contact)}`, "PUT", { role: m.role, key: !m.key }))}>
          <Star size={13} fill={m.key ? "currentColor" : "none"} />{t("keyMember")}</Button>
          <Button className="icon-button" aria-label={phrasing(`Remove ${m.name}`, `移出${m.name}`)} onClick={() => void run(() => write(`${base}/${encodeURIComponent(m.contact)}`, "DELETE"))}><X size={13} /></Button></span>
      </div>)}
      {outside.length > 0 && <div className="plain-row"><ContextSelect label={phrasing("Add a member", "加成员")} empty="—" value="" choices={outside.map(({ id, name }) => ({ id, name }))}
        onChange={(id) => id && void run(() => write(`${base}/${encodeURIComponent(id)}`, "PUT", {}))} /></div>}
      {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    </Panel>
  </article>
}

