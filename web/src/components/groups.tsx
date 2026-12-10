import { useState } from "react"
import { ArrowRight, Search, Users } from "lucide-react"
import type { Group, Platform } from "../api"
import { useStrings } from "../strings"
import { AccountsPanel } from "./accounts"
import { ClearancePanel } from "./clearance"
import { type Catalog, DirectoryLink, Empty, matches } from "./common"
import { Button, Panel } from "./ui"

export function GroupsView({ data, current, onSelect, onContact, onBrief, platforms }: {
  data: Catalog; current: string; platforms: Platform[]
  onSelect: (id: string) => void; onContact: (id: string) => void; onBrief: (id: string) => void
}) {
  const { t } = useStrings()
  const [query, setQuery] = useState("")
  const visible = data.groups.filter((group) => matches([group.name, group.purpose, ...group.aliases].join(" "), query))
  const active = visible.find((group) => group.id === current) ?? visible[0]
  return <div className="contacts-view">
    <div className="contact-list">
      <label className="contact-search">
        <Search size={15} /><span className="sr-only">{t("findGroup")}</span>
        <input placeholder={t("findGroup")} value={query} onChange={(event) => setQuery(event.target.value)} />
      </label>
      {!visible.length && <p className="muted px-3 py-4">{t("noGroups")}</p>}
      {(["chat", "team", "project"] as const).map((kind) => {
        const entries = visible.filter((group) => group.kind === kind)
        if (!entries.length) return null
        return <section key={kind}>
          <h2 className="nav-group">{t(kind)}</h2>
          {entries.map((group) => <button type="button" className="contact-row" key={group.id} aria-current={group.id === active?.id}
            onClick={() => onSelect(group.id)}>
            <span className="avatar"><Users size={15} aria-hidden="true" /></span>
            <span><b>{group.name}</b>{group.purpose && <small>{group.purpose}</small>}</span>
          </button>)}
        </section>
      })}
    </div>
    {active ? <GroupDetails key={active.id} group={active} data={data} platforms={platforms} onContact={onContact} onGroup={(id) => {
      setQuery("")
      onSelect(id)
    }} onBrief={onBrief} /> : <Empty>{t("groupEmpty")}</Empty>}
  </div>
}

function GroupDetails({ group, data, platforms, onContact, onGroup, onBrief }: {
  group: Group; data: Catalog; platforms: Platform[]
  onContact: (id: string) => void; onGroup: (id: string) => void; onBrief: (id: string) => void
}) {
  const { t, phrasing } = useStrings()
  const related = new Map([...group.links, ...group.linked_from].map((link) => [link.id, link]))
  const keyMembers = group.members.filter((member) => member.key)
  return <article className="contact-detail">
    <header className="contact-header">
      <span className="avatar big"><Users size={24} aria-hidden="true" /></span>
      <div><h2>{group.name}</h2><span className="chip">{t(group.kind)}</span></div>
    </header>
    <div className="contact-panels">
      <div className="directory-facts">
        <ClearancePanel level={group.clearance} from={group.limited_by?.from} limitedBy={group.limited_by} data={data} />
        {group.purpose && <Panel title={t("purpose")}><p className="plain-row">{group.purpose}</p></Panel>}
        {group.aliases.length > 0 && <Panel title={t("aliases")}><p className="plain-row">{group.aliases.join(phrasing(", ", "、"))}</p></Panel>}
        {group.kind === "chat" && <Panel title={t("chatBrief")}>
          <div className="plain-row">
            <p className="muted">{t(keyMembers.length ? "chatBriefNote" : "noKeyMembers")}</p>
            {keyMembers.length > 0 && <ul className="directory-tags mt-2">
              {keyMembers.map((member) => <li className="chip" key={member.contact}>
                <DirectoryLink kind="contacts" id={member.contact} onSelect={onContact}>{member.name}</DirectoryLink>
              </li>)}
            </ul>}
            <Button className="subtle mt-2" onClick={() => onBrief(group.id)}>{t("viewBrief")}<ArrowRight size={14} /></Button>
          </div>
        </Panel>}
        <Panel title={t("members")}>
          {group.members.length ? <ul>{group.members.map((member) => <li key={member.contact} className="plain-row directory-row">
            <DirectoryLink kind="contacts" id={member.contact} onSelect={onContact}>{member.name}</DirectoryLink>
            {member.role && <span className="muted">{member.role}</span>}
            {member.key && <small className="chip">{t("keyMember")}</small>}
          </li>)}</ul> : <p className="plain-row muted">{t("noData")}</p>}
        </Panel>
        {related.size > 0 && <Panel title={t("relatedGroups")}><ul>
          {[...related.values()].map((link) => <li className="plain-row directory-row" key={link.id}>
            <DirectoryLink kind="groups" id={link.id} onSelect={onGroup}>{link.name}</DirectoryLink><span className="muted">{t(link.kind)}</span>
          </li>)}
        </ul></Panel>}
      </div>
      {group.kind === "chat" && <AccountsPanel owner={group} platforms={platforms} collection="groups" />}
    </div>
  </article>
}
