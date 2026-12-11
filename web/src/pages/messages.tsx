// Messages: what agents logged as sent. Search and filter on the left, one
// message on the right, problems spelled out in sentences (docs/ui.md).
import { useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { CircleAlert, CircleCheck, CircleX, Eye, PenLine, ShieldAlert, X } from "lucide-react"
import { api, type MessageFlag, type Platform } from "../api"
import { useStrings } from "../strings"
import { Avatar, avatarURL, Button, ContextSelect, SearchField } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { SplitView } from "../components/split"
import { useContacts, useGroups } from "./live"
import { flagNames, JudgedBy, type MessageDetail, type MessageSummary } from "./check-live"

const flagOrder: MessageFlag[] = ["approval_missing", "unchecked", "text_changed_after_check"]
const flagWhy: Record<MessageFlag, [string, string]> = {
  approval_missing: ["The rules say this one comes to you first, but nothing shows you approved it before it went out.", "按规矩这条要先给你看，但发出时没有你通过的记录。"],
  unchecked: ["The agent didn't check this message with a2h before sending it, so nobody knows whether it broke a rule.", "agent 发之前没有用 a2h 检查这条消息，所以不知道它有没有违反规矩。"],
  text_changed_after_check: ["What went out differs from the text that was checked; the changes were never checked.", "发出去的正文和检查过的那版不一样，改动的部分没有检查过。"],
}
const statuses: Record<string, [string, string]> = { sent: ["Sent", "已发"], failed: ["Failed", "没发出去"], cancelled: ["Cancelled", "取消了"], scheduled: ["Scheduled", "定时发"] }
const verdicts: Record<string, [string, string, string]> = {
  ok: ["Good to send", "能发", "sent"], revise: ["Revise first", "改一下再发", "waiting"], blocked: ["Don't send", "不能发", "blocked"],
  unjudged: ["Hard rules fine, tone not checked", "硬规则没问题，语气没检查", ""],
}
const methods: Record<string, [string, string]> = {
  cli: ["By the agent, from the command line", "agent 用命令行发的"], api: ["By the agent, through an API", "agent 通过接口发的"],
  computer_use: ["By the agent, using the computer", "agent 操作电脑发的"], human: ["By a person, by hand", "人手动发的"], other: ["Some other way", "其他方式"],
}
const asYou = (identity?: string) => identity === "as_user" || identity === "as_user_direct"

type Filter = { problem: string; signed: string; platform: string }
const noFilter: Filter = { problem: "", signed: "", platform: "" }

export function MessagesLive({ current, onSelect, platforms }: { current: string; onSelect: (id: string) => void; platforms: Platform[] }) {
  const { phrasing, locale } = useStrings()
  const contacts = useContacts(), groups = useGroups()
  const [query, setQuery] = useState("")
  const [filter, setFilter] = useState<Filter>(noFilter)
  const list = useQuery({ queryKey: ["messages?limit=500"], queryFn: ({ signal }) => api<MessageSummary[]>("messages?limit=500", signal) })
  const name = (id: string) => contacts.data?.find((c) => c.id === id)?.name ?? groups.data?.find((g) => g.id === id)?.name ?? id
  const platformName = (id: string) => platforms.find((p) => p.id === id)?.name ?? id
  const all = list.data ?? []
  const q = query.trim().toLowerCase()
  const shown = all.filter((m) =>
    (!filter.problem || (filter.problem === "any" ? m.flags.length > 0 : m.flags.includes(filter.problem as MessageFlag)))
    && (!filter.signed || (filter.signed === "as_user" ? asYou(m.identity) : !asYou(m.identity)))
    && (!filter.platform || m.platform === filter.platform)
    && (!q || [...m.to.map(name), ...m.to, m.platform && platformName(m.platform), m.scenario].join(" ").toLowerCase().includes(q)))
  const filtered = !!q || filter.problem !== "" || filter.signed !== "" || filter.platform !== ""
  const problems = all.filter((m) => m.flags.length).length
  const active = shown.find((m) => m.id === current) ?? all.find((m) => m.id === current) ?? shown[0]
  const day = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium" }), [locale])
  const time = useMemo(() => new Intl.DateTimeFormat(locale, { timeStyle: "short" }), [locale])
  const dayLabel = (iso: string) => {
    const date = new Date(iso), today = new Date()
    const yesterday = new Date(today); yesterday.setDate(today.getDate() - 1)
    if (date.toDateString() === today.toDateString()) return phrasing("Today", "今天")
    if (date.toDateString() === yesterday.toDateString()) return phrasing("Yesterday", "昨天")
    return day.format(date)
  }
  const days: { label: string; items: MessageSummary[] }[] = []
  for (const m of shown) {
    const label = dayLabel(m.created_at)
    if (days.at(-1)?.label === label) days.at(-1)!.items.push(m)
    else days.push({ label, items: [m] })
  }
  const usedPlatforms = [...new Set(all.map((m) => m.platform).filter(Boolean))]

  return <SplitView id="messages" className="messages-view" list={(fold) => <div className="contact-list">
    <div className="list-header">
      <div className="list-top">
        <SearchField label={phrasing("Search by recipient or platform", "按收件人或平台搜索")} value={query} onChange={setQuery} />
        {fold}
      </div>
      <div className="people-filters" role="group" aria-label={phrasing("Filter messages", "筛选消息")}>
        <ContextSelect compact label={phrasing("Problems", "问题")} empty={phrasing("Any", "全部")} value={filter.problem}
          choices={[{ id: "any", name: phrasing("Any problem", "有问题的") }, ...flagOrder.map((f) => ({ id: f, name: phrasing(...flagNames[f]) }))]}
          onChange={(problem) => setFilter({ ...filter, problem })} />
        <ContextSelect compact label={phrasing("Signed", "署名")} empty={phrasing("Anyone", "全部")} value={filter.signed}
          choices={[{ id: "agent", name: phrasing("As the agent", "agent 自己") }, { id: "as_user", name: phrasing("As you", "以你的名义") }]}
          onChange={(signed) => setFilter({ ...filter, signed })} />
        <ContextSelect compact label={phrasing("Platform", "平台")} empty={phrasing("Any", "全部")} value={filter.platform}
          choices={usedPlatforms.map((id) => ({ id, name: platformName(id) }))} onChange={(platform) => setFilter({ ...filter, platform })} />
      </div>
      <p className="list-summary" aria-live="polite">
        <span>{filtered ? phrasing(`${shown.length} of ${all.length}`, `${all.length} 条里的 ${shown.length} 条`)
          : phrasing(`${all.length} messages${problems ? ` · ${problems} with a problem` : ""}`, `共 ${all.length} 条${problems ? ` · ${problems} 条有问题` : ""}`)}</span>
        {filtered ? <button type="button" className="link-button" onClick={() => { setQuery(""); setFilter(noFilter) }}><X size={12} />{phrasing("Clear filters", "清除筛选")}</button>
          : problems > 0 && <button type="button" className="link-button" onClick={() => setFilter({ ...noFilter, problem: "any" })}>{phrasing("Show problems", "只看有问题的")}</button>}
      </p>
    </div>
    <div className="list-body">
      {list.error != null && <ErrorNotice error={list.error} />}
      {list.isSuccess && !shown.length && <p className="muted px-3 py-4">{all.length ? phrasing("No messages match.", "没有符合的消息。")
        : phrasing("Nothing logged yet. Agents log what they send with a2h message log add.", "还没有记录。agent 发出消息后会用 a2h message log add 记下来。")}</p>}
      {days.length > 0 && <section aria-label={phrasing("Messages", "消息列表")}>{days.map((d, i) => <div key={d.label}>
        <h3 className="day-head" id={`day-${i}`}>{d.label}</h3>
        <ol className="message-list" aria-labelledby={`day-${i}`}>{d.items.map((m) => {
          const contact = contacts.data?.find((c) => c.id === m.to[0])
          return <li key={m.id}><button type="button" className="message-row" aria-current={m.id === active?.id} onClick={() => onSelect(m.id)}>
            {contact ? <Avatar name={contact.name} src={avatarURL(contact.id, contact.has_avatar)} /> : <span className="avatar" aria-hidden="true">#</span>}
            <span className="min-w-0">
              <span className="message-row-top"><b>{m.to.map(name).join(phrasing(", ", "、"))}</b><time dateTime={m.created_at}>{time.format(new Date(m.created_at))}</time></span>
              <small>{m.platform ? platformName(m.platform) : phrasing("No platform", "没写平台")}
                {m.status !== "sent" && <span className={m.status === "failed" ? "row-failed" : ""}>{phrasing(...(statuses[m.status] ?? [m.status, m.status]))}</span>}{asYou(m.identity) && <span className="as-you"><PenLine size={11} />{phrasing("as you", "以你的名义")}</span>}</small>
              {m.flags.length > 0 && <span className="row-problems">{m.flags.map((f) => <span key={f}><CircleAlert size={12} />{phrasing(...flagNames[f])}</span>)}</span>}
            </span>
          </button></li>
        })}</ol>
      </div>)}</section>}
    </div>
  </div>}>
    {active ? <MessageView key={active.id} id={active.id} name={name} platformName={platformName} />
      : list.isSuccess && <p className="content-state muted">{phrasing("Pick a message to see it.", "选一条消息查看。")}</p>}
  </SplitView>
}

function MessageView({ id, name, platformName }: { id: string; name: (id: string) => string; platformName: (id: string) => string }) {
  const { phrasing, locale } = useStrings()
  const contacts = useContacts()
  const detail = useQuery({ queryKey: [`messages/${id}`], queryFn: ({ signal }) => api<MessageDetail>(`messages/${encodeURIComponent(id)}`, signal) })
  const when = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
  const d = detail.data
  if (detail.error != null) return <div className="contact-detail"><ErrorNotice error={detail.error} /></div>
  if (!d) return null
  const contact = contacts.data?.find((c) => c.id === d.to[0])
  const verdict = d.verdict && verdicts[d.verdict]
  const status = statuses[d.status] ?? [d.status, d.status]
  return <section className="contact-detail message-page" aria-label={phrasing("Message", "消息")}>
    <header className="contact-header">
      {contact ? <Avatar large name={contact.name} src={avatarURL(contact.id, contact.has_avatar)} /> : <span className="avatar big" aria-hidden="true">#</span>}
      <div className="min-w-0">
        <h2>{d.to.map((to, i) => <span key={to}>{i > 0 && phrasing(", ", "、")}<a href={`#people/${to}`}>{name(to)}</a></span>)}</h2>
        <p className="muted">{[when.format(new Date(d.created_at)), d.platform && platformName(d.platform), d.scenario].filter(Boolean).join(" · ")}</p>
      </div>
      <span className={`status-chip ${d.status === "sent" ? "sent" : d.status === "failed" ? "blocked" : ""} ml-auto`}>{phrasing(...status)}</span>
    </header>
    {d.flags.length > 0 ? <section className="message-problems" aria-label={phrasing("Problems", "问题")}>
      {d.flags.map((f) => <div key={f} className="message-problem">
        {f === "approval_missing" ? <Eye size={16} /> : f === "unchecked" ? <CircleAlert size={16} /> : <ShieldAlert size={16} />}
        <div><b>{phrasing(...flagNames[f])}</b><p>{phrasing(...flagWhy[f])}</p></div>
      </div>)}
    </section> : <p className="message-fine"><CircleCheck size={15} />{phrasing("Checked before it went out, and sent as checked.", "发之前检查过，发出去的就是检查过的那版。")}</p>}
    <section className="panel" aria-labelledby="message-text"><h3 id="message-text">{phrasing("What was sent", "发出去的内容")}</h3>
      <pre className="record-text">{d.text ?? phrasing("Only a fingerprint of the text was kept.", "只留了文本的指纹，没有保存原文。")}</pre>
    </section>
    <section className="panel" aria-labelledby="message-facts"><h3 id="message-facts">{phrasing("How it went out", "怎么发出去的")}</h3>
      <dl className="record-check">
        <div><dt>{phrasing("Checked", "检查结果")}</dt><dd>{verdict
          ? <span className={`status-chip ${verdict[2]}`}>{verdict[2] === "blocked" ? <CircleX size={12} /> : null}{phrasing(verdict[0], verdict[1])}</span>
          : phrasing("Not checked", "没检查")}</dd></div>
        {d.check_id && <div><dt>{phrasing("Tone checked by", "语气由谁检查")}</dt><dd><JudgedBy value={d.judged_by || "none"} /></dd></div>}
        <div><dt>{phrasing("Signed", "署名")}</dt><dd>{d.identity === "as_user" ? phrasing("As you; important ones came to you first", "代你发，重要的先给你看")
          : d.identity === "as_user_direct" ? phrasing("As you, without review", "代你发，不用审核") : phrasing("As the agent", "署名 agent")}</dd></div>
        {d.approved_by && <div><dt>{phrasing("Approved", "审批")}</dt><dd>{[d.approved_by === "user" ? phrasing("By you", "你通过的") : phrasing(`By ${d.approved_by}`, `${d.approved_by} 通过的`),
          d.approved_at && when.format(new Date(d.approved_at)), d.approval_edited ? phrasing("you edited the text", "你改过正文") : ""].filter(Boolean).join(" · ")}</dd></div>}
        <div><dt>{phrasing("Sent", "发送")}</dt><dd>{phrasing(...(methods[d.method] ?? [d.method, d.method]))}</dd></div>
        {d.policy_version && <div><dt>{phrasing("Rules version", "规矩版本")}</dt><dd><code>{d.policy_version}</code></dd></div>}
      </dl>
    </section>
  </section>
}
