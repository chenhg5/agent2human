import type { Contact, Group, Named, Role, Selection, Familiarity } from "../api"
import { BriefcaseBusiness, ChevronDown } from "lucide-react"
import { familiarityName, useStrings, type Strings } from "../strings"
import { Avatar, ContextSelect, MultiplePicker } from "./ui"

export type Catalog = { contacts: Contact[]; groups: Group[]; roles: Role[]; scenarios: Named[]; channels: Named[] }
export const nameOf = (items: Named[], id?: string) => items.find((item) => item.id === id)?.name ?? id ?? ""

export function recipientName(data: Catalog, id: string) {
  return data.contacts.find((contact) => contact.id === id)?.name ?? nameOf(data.groups, id)
}

export function labelSource(source: string, data: Catalog, { t, phrasing }: Strings) {
  const colon = source.indexOf(":")
  const id = source.slice(colon + 1)
  switch (colon === -1 ? source : source.slice(0, colon)) {
    case "group": return phrasing(`Group · ${nameOf(data.groups, id)}`, `组 · ${nameOf(data.groups, id)}`)
    case "group_kind": return id === "chat" || id === "team" || id === "project" ? t(id) : source
    case "attr": return `${t("attributes")} · ${id}`
    case "familiarity": return `${t("familiarity")} · ${t(familiarityName(id as Familiarity)) ?? id}`
    case "clearance": return t("informationBoundary")
    case "global": return t("global")
    case "role": return phrasing(`${nameOf(data.roles, id)} role`, `${nameOf(data.roles, id)}角色`)
    case "contact": return phrasing(`${nameOf(data.contacts, id)}'s preferences`, `${nameOf(data.contacts, id)}个人`)
    case "scenario": return phrasing(`${nameOf(data.scenarios, id)} scenario`, `${nameOf(data.scenarios, id)}场景`)
    case "channel": return nameOf(data.channels, id)
    case "locale": return `${t("locale")} · ${id}`
    default: return source
  }
}

export function Source({ from, data }: { from: string; data: Catalog }) {
  const strings = useStrings()
  return <span className="source-parts">{from.split(" + ").map((part) =>
    <span className="source" key={part} title={part}>{labelSource(part, data, strings)}</span>
  )}</span>
}

export function ContextBar({ data, value, onChange, children }: {
  data: Catalog; value: Selection; onChange: (value: Selection) => void; children?: React.ReactNode
}) {
  const { t } = useStrings()
  const chats = data.groups.filter((group) => group.kind === "chat")
  const selected = value.to.flatMap((id) => {
    const contact = data.contacts.find((entry) => entry.id === id)
    const chat = chats.find((entry) => entry.id === id)
    return contact ? [{ id, name: contact.name, role: nameOf(data.roles, contact.primary_role) }]
      : chat ? [{ id, name: chat.name, role: t("chatLabel") }] : []
  })
  return <div className="context-bar">
    <MultiplePicker label={t("to")} trigger={<>
      <span className="muted">{t("to")}</span>
      {selected.length === 0 && <span>{t("choosePeople")}</span>}
      {selected.slice(0, 2).map((c) => <span className="recipient" key={c.id}><Avatar name={c.name} />{c.name}{selected.length === 1 && c.role && <span className="chip">{c.role}</span>}</span>)}
      {selected.length > 2 && <span className="chip">+{selected.length - 2}</span>}
      <ChevronDown size={14} />
    </>} groups={[
      { label: t("people"), choices: data.contacts.map((c) => ({ id: c.id, label: c.name, detail: nameOf(data.roles, c.primary_role), checked: value.to.includes(c.id) })) },
      { label: t("chats"), choices: chats.map((g) => ({ id: g.id, label: g.name, keywords: g.aliases, checked: value.to.includes(g.id) })) },
    ]}
      onToggle={(id) => onChange({ ...value, to: value.to.includes(id) ? value.to.filter((saved) => saved !== id) : [...value.to, id] })} />
    <ContextSelect label={t("scenario")} empty={t("chooseScenario")} value={value.scenario} choices={data.scenarios}
      onChange={(scenario) => onChange({ ...value, scenario })} />
    <ContextSelect label={t("channel")} empty={t("noChannel")} value={value.channel} choices={data.channels}
      onChange={(channel) => onChange({ ...value, channel })} />
    {children && <div className="context-actions">{children}</div>}
  </div>
}

export function DirectoryLink({ kind, id, onSelect, children }: {
  kind: "contacts" | "groups"; id: string; onSelect: (id: string) => void; children: React.ReactNode
}) {
  return <a href={`#${kind}`} className="directory-link" onClick={(event) => {
    event.preventDefault()
    onSelect(id)
  }}>{children}</a>
}

export function Empty({ children }: { children: React.ReactNode }) {
  return <div className="empty"><BriefcaseBusiness size={20} aria-hidden="true" /><div>{children}</div></div>
}

const errorCopy: Record<string, string> = {
  missing_selection: "请选择收件人和场景。",
  invalid_draft: "无法检查这份草稿。检查草稿字段后重试。",
  request_too_large: "草稿超过大小上限。请缩短后重试。",
  contact_not_found: "找不到此联系人。请刷新后重新选择。",
  scenario_not_found: "找不到此场景。请刷新后重新选择。",
  channel_not_found: "找不到此渠道。请刷新后重新选择。",
  session_required: "网页会话已结束。重新运行 a2h ui 打开新会话。",
  example_too_long: "例句最多 50 个字。请挑短一点的句子。",
  too_many_examples: "例句已经到上限了。先删掉一条再添加。",
  example_not_found: "这条例句已经不在了。请刷新页面。",
  candidate_not_found: "找不到这个人。请刷新页面。",
  invalid_avatar: "头像要是 PNG、JPEG 或 WebP 图片，不超过 256 KB。",
  missing_name: "名字不能为空。",
  invalid_familiarity: "熟悉程度的值不对。请从列表里选。",
  invalid_clearance: "知悉级别的值不对。请从列表里选。",
  role_not_found: "找不到这个角色。请刷新页面后重选。",
  invalid_answer: "这个值不能用。请换一个。",
}

export function ErrorNotice({ error }: { error: unknown }) {
  const { chinese, t, phrasing } = useStrings()
  const detail = error as { code?: string; message?: string; suggestion?: string }
  if (detail.code === "not_initialized") return <p className="error" role="alert">{t("init")}</p>
  const fallback = phrasing("The request failed. Check that a2h ui is running and reload this page.", "请求失败。请确认 a2h ui 仍在运行，再刷新页面。")
  return <div className="error" role="alert">
    <p>{chinese ? errorCopy[detail.code ?? ""] ?? fallback : detail.message ?? fallback}</p>
    {chinese
      ? detail.code && <details><summary>错误标识</summary><code>{detail.code}</code></details>
      : detail.suggestion && <details><summary>Details</summary><p>{detail.suggestion}</p></details>}
  </div>
}

export function matches(value: string, query: string) {
  return value.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())
}
