import type { Contact, Named, Role, Selection } from "../api"
import { BriefcaseBusiness, ChevronDown } from "lucide-react"
import { useStrings, type Strings } from "../strings"
import { Avatar, ContextSelect, MultiplePicker } from "./ui"

export type Catalog = { contacts: Contact[]; roles: Role[]; scenarios: Named[]; channels: Named[] }
export const nameOf = (items: Named[], id?: string) => items.find((item) => item.id === id)?.name ?? id ?? ""

export function labelSource(source: string, data: Catalog, { t, phrasing }: Strings) {
  const colon = source.indexOf(":")
  const id = source.slice(colon + 1)
  switch (colon === -1 ? source : source.slice(0, colon)) {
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
  return <span className="source" title={from}>{labelSource(from, data, strings)}</span>
}

export function ContextBar({ data, value, onChange, children }: {
  data: Catalog; value: Selection; onChange: (value: Selection) => void; children?: React.ReactNode
}) {
  const { t } = useStrings()
  const selected = value.to.map((id) => data.contacts.find((contact) => contact.id === id)).filter((c): c is Contact => !!c)
  return <div className="context-bar">
    <MultiplePicker label={t("to")} trigger={<>
      <span className="muted">{t("to")}</span>
      {selected.length === 0 && <span>{t("choosePeople")}</span>}
      {selected.slice(0, 2).map((c) => <span className="recipient" key={c.id}><Avatar name={c.name} />{c.name}{selected.length === 1 && c.primary_role && <span className="chip">{nameOf(data.roles, c.primary_role)}</span>}</span>)}
      {selected.length > 2 && <span className="chip">+{selected.length - 2}</span>}
      <ChevronDown size={14} />
    </>} choices={data.contacts.map((c) => ({ id: c.id, label: c.name, detail: nameOf(data.roles, c.primary_role), checked: value.to.includes(c.id) }))}
      onToggle={(id) => onChange({ ...value, to: value.to.includes(id) ? value.to.filter((saved) => saved !== id) : [...value.to, id] })} />
    <ContextSelect label={t("scenario")} empty={t("chooseScenario")} value={value.scenario} choices={data.scenarios}
      onChange={(scenario) => onChange({ ...value, scenario })} />
    <ContextSelect label={t("channel")} empty={t("noChannel")} value={value.channel} choices={data.channels}
      onChange={(channel) => onChange({ ...value, channel })} />
    {children && <div className="context-actions">{children}</div>}
  </div>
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
