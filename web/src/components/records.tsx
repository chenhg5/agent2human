import { useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ChevronRight } from "lucide-react"
import { api, type MessageDetail, type MessageFlag, type MessageSummary, type Named, type Platform } from "../api"
import { useStrings, type Strings } from "../strings"
import { type Catalog, Empty, ErrorNotice, nameOf, recipientName } from "./common"
import { Button, ContextSelect, Panel } from "./ui"

const pageSize = 50

const flagLabels: Record<MessageFlag, [string, string]> = {
  text_changed_after_check: ["Edited after check", "检查后改动"],
  unchecked: ["Unchecked", "未经检查"],
  approval_missing: ["Missing approval", "缺少审批"],
}
const methods: Record<string, [string, string]> = {
  cli: ["Command line", "命令行"], api: ["API", "接口"], computer_use: ["App automation", "应用操作"],
  human: ["Human", "人工"], other: ["Other", "其他"],
}
const statuses: Record<string, [string, string]> = {
  sent: ["Sent", "已发送"], failed: ["Failed", "发送失败"], cancelled: ["Cancelled", "已取消"],
  scheduled: ["Scheduled", "已安排"],
}

const flagName = (flag: MessageFlag, phrasing: Strings["phrasing"]) => phrasing(...flagLabels[flag])
const label = (labels: Record<string, [string, string]>, key: string, phrasing: Strings["phrasing"]) => labels[key] ? phrasing(...labels[key]) : key
const recipients = (row: MessageSummary, data: Catalog, phrasing: Strings["phrasing"]) => row.to.map((id) => recipientName(data, id)).join(phrasing(", ", "、"))
const available = (items: Named[], ids: string[]) =>
  [...items, ...[...new Set(ids)].filter((id) => id && !items.some((item) => item.id === id)).map((id) => ({ id, name: id }))]

export function RecordsView({ data, platforms }: { data: Catalog; platforms: Platform[] }) {
  const { locale, phrasing, t } = useStrings()
  const [dateFormat, timeFormat] = useMemo(() => [
    new Intl.DateTimeFormat(locale, { dateStyle: "medium" }),
    new Intl.DateTimeFormat(locale, { timeStyle: "short" }),
  ], [locale])
  const [filters, setFilters] = useState({ to: "", platform: "", flag: "", identity: "" })
  const [limit, setLimit] = useState(pageSize)
  const [selected, setSelected] = useState("")
  const query = new URLSearchParams({ limit: String(limit) })
  for (const [key, value] of Object.entries(filters)) if (value) query.set(key, value)
  const filtered = !!(filters.to || filters.platform || filters.flag || filters.identity)
  const list = useQuery({
    queryKey: ["messages", query.toString()],
    queryFn: ({ signal }) => api<MessageSummary[]>(`messages?${query}`, signal),
  })
  const rows = list.data ?? []
  // Keep custom platform identifiers and deleted recipients searchable after filtering.
  const unfilteredQuery = new URLSearchParams({ limit: String(limit) }).toString()
  const unfiltered = useQuery({
    queryKey: ["messages", unfilteredQuery],
    queryFn: ({ signal }) => api<MessageSummary[]>(`messages?${unfilteredQuery}`, signal),
    enabled: filtered,
  })
  const records = [...(unfiltered.data ?? []), ...rows]
  const people = available([...data.contacts, ...data.groups.filter(({ kind }) => kind === "chat")], [filters.to, ...records.flatMap((row) => row.to)])
  const platformChoices = available(platforms, [filters.platform, ...records.map((row) => row.platform),
    ...data.contacts.flatMap((contact) => contact.accounts.map((account) => account.platform))])
  const active = rows.find((row) => row.id === selected) ?? rows[0]
  const change = (key: keyof typeof filters, value: string) => {
    setFilters((before) => ({ ...before, [key]: value }))
    setSelected("")
    setLimit(pageSize)
  }

  return <div className="records-view">
    <div className="record-filters" role="group" aria-label={phrasing("Filter records", "筛选记录")}>
      <ContextSelect label={phrasing("Recipient", "收件人")} empty={phrasing("All", "全部")} value={filters.to} choices={people}
        onChange={(value) => change("to", value)} />
      <ContextSelect label={phrasing("Platform", "平台")} empty={phrasing("All", "全部")} value={filters.platform} choices={platformChoices}
        onChange={(value) => change("platform", value)} />
      <ContextSelect label={phrasing("Flag", "标记")} empty={phrasing("All", "全部")} value={filters.flag}
        choices={(Object.keys(flagLabels) as MessageFlag[]).map((id) => ({ id, name: flagName(id, phrasing) }))}
        onChange={(value) => change("flag", value)} />
      <ContextSelect label={phrasing("Sent as", "身份")} empty={phrasing("All", "全部")} value={filters.identity}
        choices={[{ id: "agent", name: phrasing("Sent by an agent", "代理代发") }, { id: "as_user", name: phrasing("Ghostwritten", "代笔") }]}
        onChange={(value) => change("identity", value)} />
    </div>
    {list.isPending && <p className="content-state muted" role="status">{t("loading")}</p>}
    {list.error && <ErrorNotice error={list.error} />}
    {list.isSuccess && !active && <Empty>{filtered
      ? phrasing("No records match these filters.", "没有符合筛选条件的记录。")
      : <>{phrasing("Agents add message records with", "代理用")} <code>a2h message log add</code>{phrasing(".", " 写入消息记录。")}</>}
    </Empty>}
    {active && <div className="records-layout">
      <section className="timeline" aria-label={phrasing("Message timeline", "消息时间线")}>
        <ol>
          {rows.map((row, index) => {
            const date = dateFormat.format(new Date(row.created_at))
            const previousDate = index > 0 ? dateFormat.format(new Date(rows[index - 1].created_at)) : ""
            return <li key={row.id}>
              {previousDate !== date && <h2>{date}</h2>}
              <button type="button" className="record-row" aria-current={row.id === active.id ? "true" : undefined} onClick={() => setSelected(row.id)}>
                <time dateTime={row.created_at}>{timeFormat.format(new Date(row.created_at))}</time>
                <span className="record-summary">
                  <b>{recipients(row, data, phrasing)}</b>
                  <span className="record-meta">{[
                    nameOf(platforms, row.platform) || t("noChannel"),
                    nameOf(data.scenarios, row.scenario) || t("noChannel"),
                    label(methods, row.method, phrasing), label(statuses, row.status, phrasing),
                  ].join(" · ")}</span>
                  <RecordLabels flags={row.flags} identity={row.identity} />
                </span>
                <ChevronRight size={15} aria-hidden="true" />
              </button>
            </li>
          })}
        </ol>
        {rows.length === limit && <Button className="subtle" onClick={() => setLimit(limit + pageSize)}>{phrasing("Show more", "查看更多")}</Button>}
      </section>
      <RecordDetails key={active.id} id={active.id} data={data} platforms={platforms} />
    </div>}
  </div>
}

function RecordLabels({ flags, identity }: { flags: MessageFlag[]; identity: MessageSummary["identity"] }) {
  const { phrasing } = useStrings()
  const mode = identity === "agent" ? phrasing("Sent by an agent", "代理代发") :
    identity === "as_user" ? phrasing("Ghostwritten", "代笔") : ""
  if (!mode && !flags.length) return null
  return <span className="record-flags">
    {mode && <span className="chip">{mode}</span>}
    {flags.map((flag) => <span key={flag} className="chip">{flagName(flag, phrasing)}</span>)}
  </span>
}

function RecordDetails({ id, data, platforms }: { id: string; data: Catalog; platforms: Platform[] }) {
  const { locale, phrasing, t } = useStrings()
  const fullDateFormat = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
  const detail = useQuery({
    queryKey: ["message", id],
    queryFn: ({ signal }) => api<MessageDetail>(`messages/${encodeURIComponent(id)}`, signal),
    gcTime: 0,
  })
  const row = detail.data
  return <aside className="record-details" aria-label={phrasing("Record details", "记录详情")}>
    {detail.isPending && <p className="muted" role="status">{t("loading")}</p>}
    {detail.error && <ErrorNotice error={detail.error} />}
    {row && <>
      <header className="record-detail-heading">
        <div><h2>{recipients(row, data, phrasing)}</h2>
          <p className="muted"><time dateTime={row.created_at}>{fullDateFormat.format(new Date(row.created_at))}</time>
            {" · "}{nameOf(platforms, row.platform) || t("noChannel")}</p></div>
        <code className="muted">{id}</code>
      </header>
      <Panel title={phrasing("Message text", "消息原文")}>
        {row.text === null
          ? <p className="plain-row muted">{phrasing("Only the hash was stored because this entry used", "这条记录使用了")} <code>--no-text</code>{phrasing(".", "，因此只保留文本哈希。")}</p>
          : <pre className="record-text">{row.text}</pre>}
      </Panel>
      <Panel title={phrasing("Draft check", "草稿检查")}>
        {row.check_id ? <dl className="record-check">
          <div><dt>{phrasing("Verdict", "检查结论")}</dt><dd>{row.verdict ? t(row.verdict) : "—"}</dd></div>
          <div><dt>{phrasing("Policy version", "策略版本")}</dt><dd><code>{row.policy_version || "—"}</code></dd></div>
          <div><dt>{phrasing("Check ID", "检查编号")}</dt><dd><code>{row.check_id}</code></dd></div>
          <div><dt>{phrasing("Text changed after check", "检查后改过文本")}</dt>
            <dd>{row.flags.includes("text_changed_after_check") ? phrasing("Yes", "是") : phrasing("No", "否")}</dd></div>
        </dl> : <p className="plain-row muted">{phrasing("No draft check was linked to this entry.", "这条记录没有关联到草稿检查。")}</p>}
      </Panel>
      <RecordLabels flags={row.flags} identity={row.identity} />
    </>}
  </aside>
}
