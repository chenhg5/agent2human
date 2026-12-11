import { useEffect, useRef, useState } from "react"
import { Check, CircleCheck, Eye, EyeOff, Pencil, TriangleAlert } from "lucide-react"
import { ContactEditor, type SaveResult } from "./contact-edit"
import { api, type Attribute, type Contact, type Platform } from "../api"
import { familiarityName, useStrings } from "../strings"
import { type Catalog, DirectoryLink, Empty, ErrorNotice, matches, nameOf } from "./common"
import { ClearancePanel } from "./clearance"
import { AccountsPanel } from "./accounts"
import { Avatar, avatarURL, Button, GuessMark, Panel, SearchField } from "./ui"
import { useQueryClient } from "@tanstack/react-query"

function flatten(value?: Record<string, unknown>, prefix = ""): [string, unknown][] {
  return Object.entries(value ?? {}).flatMap(([key, entry]) => {
    const path = prefix + key
    return entry && typeof entry === "object" ? flatten(entry as Record<string, unknown>, `${path}.`) : [[path, entry]]
  })
}

const identityNames: Record<string, [string, string]> = {
  phone: ["Phone", "手机"], email: ["Email", "邮箱"], lark_open_id: ["Lark open ID", "飞书开放标识"],
  lark_union_id: ["Lark union ID", "飞书联合标识"], slack_user_id: ["Slack user ID", "Slack 用户标识"],
}

export function ContactsView({ data, current, onSelect, onGroup, titles, platforms, attributes }: {
  data: Catalog; current: string; onSelect: (id: string) => void; onGroup: (id: string) => void
  titles: Map<string, string>; platforms: Platform[]; attributes: Attribute[]
}) {
  const { t } = useStrings()
  const [query, setQuery] = useState("")
  const visible = data.contacts.filter((c) => matches([c.name, c.org, c.title, nameOf(data.roles, c.primary_role), ...c.tags, ...c.aliases, ...c.responsibilities].join(" "), query))
  const groups = new Map<string, Contact[]>()
  for (const contact of visible) {
    const key = contact.primary_role ?? ""
    const group = groups.get(key) ?? []
    group.push(contact)
    groups.set(key, group)
  }
  const ordered = [...groups.values()].flat()
  const active = visible.find((c) => c.id === current) ?? visible[0]
  return <div className="contacts-view">
    <div className="contact-list">
      <div className="list-header">
        <SearchField label={t("findContact")} value={query} onChange={setQuery} />
      </div>
      <div className="list-body">
      {groups.size === 0 && <p className="muted px-3 py-4">{t("noContacts")}</p>}
      {[...groups].map(([group, people]) => <section key={group}>
        <h2 className="nav-group">{nameOf(data.roles, group) || t("noRole")}</h2>
        {people.map((person) => <button type="button" id={`contact-${person.id}`} key={person.id} className="contact-row" aria-current={person.id === active?.id}
          onClick={() => onSelect(person.id)} onKeyDown={(event) => {
            const step = ["j", "ArrowDown"].includes(event.key) ? 1 : ["k", "ArrowUp"].includes(event.key) ? -1 : 0
            if (!step) return
            event.preventDefault()
            const next = ordered[ordered.indexOf(person) + step]
            if (next) {
              onSelect(next.id)
              document.getElementById(`contact-${next.id}`)?.focus()
            }
          }}>
          <Avatar name={person.name} src={avatarURL(person.id, person.has_avatar)} /><span><b>{person.name}</b>{(person.title || person.org) && <small>{[person.title, person.org].filter(Boolean).join(" · ")}</small>}</span>
          {!person.confirmed_by_user && <span className="guess-dot ml-auto" title={t("guessedValues")} />}
        </button>)}
      </section>)}
      </div>
    </div>
    {active ? <ContactDetails key={active.id} contact={active} data={data} titles={titles} platforms={platforms} attributes={attributes} onContact={(id) => {
      setQuery("")
      onSelect(id)
    }} onGroup={onGroup} /> : <Empty>{t("contactEmpty")}</Empty>}
  </div>
}

function ContactDetails({ contact, data, titles, platforms, attributes, onContact, onGroup }: {
  contact: Contact; data: Catalog; titles: Map<string, string>; platforms: Platform[]; attributes: Attribute[]
  onContact: (id: string) => void; onGroup: (id: string) => void
}) {
  const { phrasing, settingName, settingValue, t } = useStrings()
  const [revealed, setRevealed] = useState<Contact["identities"]>()
  const [error, setError] = useState<unknown>()
  const request = useRef<AbortController | null>(null)
  const [busy, setBusy] = useState(false)
  useEffect(() => () => request.current?.abort(), [])
  async function toggleIdentities() {
    if (revealed) { setRevealed(undefined); return }
    const controller = new AbortController()
    request.current = controller
    setError(undefined)
    setBusy(true)
    try {
      const value = await api<Contact>(`contacts/${encodeURIComponent(contact.id)}?reveal=true`, controller.signal)
      if (!controller.signal.aborted) setRevealed(value.identities)
    } catch (error) {
      if (!controller.signal.aborted) setError(error)
    } finally {
      if (!controller.signal.aborted) setBusy(false)
    }
  }
  const queryClient = useQueryClient()
  const [confirming, setConfirming] = useState(false)
  async function confirmGuesses() {
    setConfirming(true)
    setError(undefined)
    try {
      await api<Contact>(`contacts/${encodeURIComponent(contact.id)}/confirm`, undefined, undefined, "POST")
      await Promise.all([queryClient.invalidateQueries({ queryKey: ["contacts"] }), queryClient.invalidateQueries({ queryKey: ["setup"] })])
    } catch (error) {
      setError(error)
    } finally {
      setConfirming(false)
    }
  }
  const [editing, setEditing] = useState(false)
  const [saved, setSaved] = useState<SaveResult>()
  useEffect(() => {
    if (!saved) return
    const timer = setTimeout(() => setSaved(undefined), 4000)
    return () => clearTimeout(timer)
  }, [saved])
  const guessed = contact.guessed ?? {}
  const ghostwritten = (contact.knobs?.identity as { mode?: string } | undefined)?.mode === "as_user"
  const primary = data.roles.find((role) => role.id === contact.primary_role)
  const roleValues = new Map((primary?.chain ?? []).flatMap((id) => flatten(data.roles.find((role) => role.id === id)?.knobs)))
  return <article className="contact-detail">
    <header className="contact-header"><Avatar name={contact.name} large src={avatarURL(contact.id, contact.has_avatar)} /><div><h2>{contact.name}</h2>
      {(contact.title || contact.org) && <p>{[contact.title, contact.org].filter(Boolean).join(" · ")}</p>}
      <div className="contact-tags">{contact.roles.map(({ role }) => <span className="chip" key={role}>{nameOf(data.roles, role)}{guessed.role === role && <GuessMark evidence={contact.evidence} />}</span>)}
        {ghostwritten && <span className="chip ghost-chip" title={t("ghostwrittenNote")}>{t("ghostwrittenMode")}</span>}
        <span className="chip" title={t("locale")}>{contact.locale ?? phrasing("Default locale", "默认语言地区")}</span>
      </div>
    </div>
      {!editing && <Button className="contact-edit-button" onClick={() => { setSaved(undefined); setEditing(true) }}><Pencil size={14} />{phrasing("Edit", "编辑")}</Button>}
    </header>
    {saved && <p className="saved-note" role="status"><CircleCheck size={15} />{saved.changed
      ? phrasing(`Saved as ${saved.policy_version?.id ?? "a new policy version"}.`, `已保存，策略版本 ${saved.policy_version?.id ?? ""}。`)
      : phrasing("Nothing changed.", "没有改动。")}</p>}
    {editing ? <ContactEditor contact={contact} data={data} onDone={(result) => { setEditing(false); if (result) setSaved(result) }} /> : <>
    <div className="contact-panels">
      {Object.keys(guessed).length > 0 && <div className="guess-banner" role="region" aria-label={t("guessedValues")}>
        <div><b>{t("guessedValues")}</b>
          {contact.evidence?.length ? <ul>{contact.evidence.map((item) => <li key={item}>{item}</li>)}</ul> : null}
        </div>
        <Button onClick={() => void confirmGuesses()} disabled={confirming}><Check size={14} />{t("confirmGuesses")}</Button>
      </div>}
      {ghostwritten && contact.external && <p className="notice" role="note"><TriangleAlert size={15} />{t("ghostwriteExternal")}</p>}
      <div className="directory-facts">
        <ClearancePanel level={contact.clearance} from={contact.clearance_from} data={data} mark={guessed.clearance ? <GuessMark evidence={contact.evidence} /> : undefined} />
        {contact.aliases.length > 0 && <Panel title={t("aliases")}><p className="plain-row">{contact.aliases.join(phrasing(", ", "、"))}</p></Panel>}
        {contact.responsibilities.length > 0 && <Panel title={t("responsibilities")}>
          <ul className="plain-row directory-tags">{contact.responsibilities.map((item) => <li className="chip" key={item}>{item}</li>)}</ul>
        </Panel>}
        <Panel title={t("familiarity")}><p className="plain-row">
          {contact.familiarity ? <span className="chip">{t(familiarityName(contact.familiarity))}</span> : <span className="muted">{t("familiarityUnset")}</span>}
          {guessed.familiarity && <> <GuessMark evidence={contact.evidence} /></>}
        </p></Panel>
        {contact.reports_to && <Panel title={t("reportsTo")}><p className="plain-row">
          <DirectoryLink kind="contacts" id={contact.reports_to} onSelect={onContact}>{nameOf(data.contacts, contact.reports_to)}</DirectoryLink>
        </p></Panel>}
        {contact.direct_reports.length > 0 && <Panel title={t("directReports")}><ul>
          {contact.direct_reports.map((id) => <li className="plain-row" key={id}>
            <DirectoryLink kind="contacts" id={id} onSelect={onContact}>{nameOf(data.contacts, id)}</DirectoryLink>
          </li>)}
        </ul></Panel>}
        {contact.groups.length > 0 && <Panel title={t("memberships")}><ul>
          {contact.groups.map((group) => <li className="plain-row directory-row" key={group.group}>
            <DirectoryLink kind="groups" id={group.group} onSelect={onGroup}>{group.name}</DirectoryLink>
            <span className="muted">{group.role || t(group.kind)}</span>
            {group.key && <small className="chip">{t("keyMember")}</small>}
          </li>)}
        </ul></Panel>}
        {Object.keys(contact.attrs ?? {}).length > 0 && <Panel title={t("attributes")}><dl>
          {Object.entries(contact.attrs ?? {}).map(([name, value]) => <div className="kv" key={name}>
            <dt title={attributes.find((attribute) => attribute.name === name)?.description}>{name}</dt><dd>{value}</dd>
          </div>)}
        </dl></Panel>}
      </div>
      <AccountsPanel owner={contact} platforms={platforms} />
      <Panel title={<>{t("identities")}{contact.identities.length > 0 && <Button className="subtle ml-auto" onClick={toggleIdentities} disabled={busy} aria-pressed={!!revealed}>
        {revealed ? <EyeOff size={15} /> : <Eye size={15} />}{t(revealed ? "hide" : "reveal")}
      </Button>}</>}>
        {error != null && <ErrorNotice error={error} />}
        {(revealed ?? contact.identities).map((id, i) => <div key={i} className="kv"><span>{identityNames[id.kind] ? phrasing(...identityNames[id.kind]) : id.kind}</span><code>{id.value}</code></div>)}
        {!contact.identities.length && <p className="plain-row">{t("noData")}</p>}
      </Panel>
      <Panel title={t("preferences")}>
        {flatten(contact.knobs).map(([key, value]) => <div key={key} className="kv"><span>{settingName(key)}</span><div>{settingValue(value)}</div>
          {roleValues.has(key) && <small className="muted">{t("roleDefault")} · {settingValue(roleValues.get(key))}</small>}
        </div>)}
        {!flatten(contact.knobs).length && <p className="plain-row">{t("noData")}</p>}
      </Panel>
      {contact.rules.length > 0 && <Panel title={t("personalRules")}>{contact.rules.map((id) => <p key={id} className="plain-row" title={id}>{titles.get(id) ?? id}</p>)}</Panel>}
      {contact.notes && <Panel title={t("notes")}><p className="plain-row">{contact.notes}</p></Panel>}
    </div>
    </>}
  </article>
}
