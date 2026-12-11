// Messages: what agents logged as sent, read as a log. Each row leads with
// what was said; search covers the text and the recipients; a row opens in
// place to explain its problems and how it went out (docs/ui.md).
import { useDeferredValue, useMemo, useState, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, CircleAlert, CircleCheck, CircleX, Eye, PenLine, ShieldAlert, X } from "lucide-react"
import { api, type MessageFlag, type Platform } from "../api"
import { useStrings } from "../strings"
import { ContextSelect, SearchField } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useContacts, useGroups } from "./live"
import { flagNames, JudgedBy, type MessageDetail, type MessageSummary } from "./check-live"
import { DecisionTrail } from "../components/trail"
import { OverrideNote } from "../components/override"
import { MessageVoice } from "../components/voice"

type Summary = MessageSummary & { preview?: string }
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

/** text with every case-insensitive occurrence of query marked */
function highlight(text: string, query: string): ReactNode {
  const q = query.trim().toLowerCase()
  if (!q) return text
  const out: ReactNode[] = []
  const lower = text.toLowerCase()
  let at = 0
  for (let i = lower.indexOf(q); i >= 0; i = lower.indexOf(q, at)) {
    out.push(text.slice(at, i), <mark key={i}>{text.slice(i, i + q.length)}</mark>)
    at = i + q.length
  }
  out.push(text.slice(at))
  return out
}

export function MessagesLive({ current, onSelect, platforms }: { current: string; onSelect: (id: string) => void; platforms: Platform[] }) {
  const { phrasing, locale } = useStrings()
  const contacts = useContacts(), groups = useGroups()
  const [query, setQuery] = useState("")
  const q = useDeferredValue(query.trim())
  const [filter, setFilter] = useState<Filter>(noFilter)
  const list = useQuery({ queryKey: ["messages?limit=500"], queryFn: ({ signal }) => api<Summary[]>("messages?limit=500", signal) })
  const textHits = useQuery({ queryKey: [`messages?limit=500&q=${q}`], enabled: q !== "",
    queryFn: ({ signal }) => api<Summary[]>(`messages?limit=500&q=${encodeURIComponent(q)}`, signal) })
  const name = (id: string) => contacts.data?.find((c) => c.id === id)?.name ?? groups.data?.find((g) => g.id === id)?.name ?? id
  const platformName = (id: string) => platforms.find((p) => p.id === id)?.name ?? id
  const all = list.data ?? []
  const hits = new Set((q ? textHits.data ?? [] : []).map((m) => m.id))
  const shown = all.filter((m) =>
    (!filter.problem || (filter.problem === "any" ? m.flags.length > 0 : m.flags.includes(filter.problem as MessageFlag)))
    && (!filter.signed || (filter.signed === "as_user" ? asYou(m.identity) : !asYou(m.identity)))
    && (!filter.platform || m.platform === filter.platform)
    && (!q || hits.has(m.id) || [...m.to.map(name), m.platform && platformName(m.platform)].join(" ").toLowerCase().includes(q.toLowerCase())))
  const filtered = q !== "" || filter.problem !== "" || filter.signed !== "" || filter.platform !== ""
  const problems = all.filter((m) => m.flags.length).length
  const day = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium" }), [locale])
  const time = useMemo(() => new Intl.DateTimeFormat(locale, { timeStyle: "short" }), [locale])
  const dayLabel = (iso: string) => {
    const date = new Date(iso), today = new Date()
    const yesterday = new Date(today); yesterday.setDate(today.getDate() - 1)
    if (date.toDateString() === today.toDateString()) return phrasing("Today", "今天")
    if (date.toDateString() === yesterday.toDateString()) return phrasing("Yesterday", "昨天")
    return day.format(date)
  }
  const days: { label: string; items: Summary[] }[] = []
  for (const m of shown) {
    const label = dayLabel(m.created_at)
    if (days.at(-1)?.label === label) days.at(-1)!.items.push(m)
    else days.push({ label, items: [m] })
  }
  const usedPlatforms = [...new Set(all.map((m) => m.platform).filter(Boolean))]

  return <div className="proto-page log-page">
    <div className="log-toolbar">
      <SearchField label={phrasing("Search what was said, or who it went to", "搜索消息内容或收件人")} value={query} onChange={setQuery} />
      <div className="log-filters" role="group" aria-label={phrasing("Filter messages", "筛选消息")}>
        <ContextSelect compact label={phrasing("Problems", "问题")} empty={phrasing("Any", "全部")} value={filter.problem}
          choices={[{ id: "any", name: phrasing("Any problem", "有问题的") }, ...flagOrder.map((f) => ({ id: f, name: phrasing(...flagNames[f]) }))]}
          onChange={(problem) => setFilter({ ...filter, problem })} />
        <ContextSelect compact label={phrasing("Signed", "署名")} empty={phrasing("Anyone", "全部")} value={filter.signed}
          choices={[{ id: "agent", name: phrasing("As the agent", "agent 自己") }, { id: "as_user", name: phrasing("As you", "以你的名义") }]}
          onChange={(signed) => setFilter({ ...filter, signed })} />
        <ContextSelect compact label={phrasing("Platform", "平台")} empty={phrasing("Any", "全部")} value={filter.platform}
          choices={usedPlatforms.map((id) => ({ id, name: platformName(id) }))} onChange={(platform) => setFilter({ ...filter, platform })} />
      </div>
    </div>
    <p className="list-summary log-summary" aria-live="polite">
      <span>{filtered ? phrasing(`${shown.length} of ${all.length} messages`, `${all.length} 条里有 ${shown.length} 条符合`)
        : phrasing(`${all.length} messages${problems ? ` · ${problems} with a problem` : ""}`, `共 ${all.length} 条${problems ? ` · ${problems} 条有问题` : ""}`)}</span>
      {filtered ? <button type="button" className="link-button" onClick={() => { setQuery(""); setFilter(noFilter) }}><X size={12} />{phrasing("Clear filters", "清除筛选")}</button>
        : problems > 0 && <button type="button" className="link-button" onClick={() => setFilter({ ...noFilter, problem: "any" })}>{phrasing("Show only problems", "只看有问题的")}</button>}
    </p>
    {list.error != null && <ErrorNotice error={list.error} />}
    {current && list.isSuccess && !all.some((m) => m.id === current) && <div className="notice deep-link-missing" role="status">
      <b>{phrasing(`There is no message ${current} in the log.`, `记录里没有 ${current} 这条消息。`)}</b>
      <span>{phrasing("The link may be from another a2h, or the log was cleared.", "这个链接可能来自另一份 a2h，或者记录已经清理过。")}</span></div>}
    {list.isSuccess && !shown.length && <p className="muted log-empty">{all.length ? phrasing("No messages match.", "没有符合的消息。")
      : phrasing("Nothing logged yet. Agents log what they send with a2h message log add.", "还没有记录。agent 发出消息后会用 a2h message log add 记下来。")}</p>}
    {days.length > 0 && <section className="log" aria-label={phrasing("Messages", "消息列表")}>{days.map((d, i) => <div key={d.label}>
      <h3 className="day-head" id={`day-${i}`}>{d.label}</h3>
      <ol className="log-list" aria-labelledby={`day-${i}`}>{d.items.map((m) => {
        const open = m.id === current
        const to = m.to.map(name).join(phrasing(", ", "、"))
        return <li key={m.id} className={open ? "open" : ""}>
          <button type="button" className="log-row" aria-expanded={open} onClick={() => onSelect(open ? "" : m.id)}>
            <span className={`log-mark ${m.flags.length ? "problem" : m.status === "failed" ? "failed" : "fine"}`} aria-hidden="true">
              {m.flags.length ? <CircleAlert size={15} /> : m.status === "failed" ? <CircleX size={15} /> : <CircleCheck size={15} />}</span>
            <span className="log-main">
              <span className="log-text">{m.preview ? highlight(m.preview, q) : <i className="muted">{phrasing("Text not kept", "没有保存原文")}</i>}</span>
              <span className="log-meta">
                <span>{phrasing("To ", "发给 ")}<b>{highlight(to, q)}</b></span>
                {m.platform && <span>{platformName(m.platform)}</span>}
                {asYou(m.identity) && <span className="as-you"><PenLine size={11} />{phrasing("as you", "以你的名义")}</span>}
                <OverrideNote override={m.identity_override} compact />
                {m.status !== "sent" && <span className={m.status === "failed" ? "row-failed" : ""}>{phrasing(...(statuses[m.status] ?? [m.status, m.status]))}</span>}
                {m.flags.map((f) => <span key={f} className="row-problem">{phrasing(...flagNames[f])}</span>)}
              </span>
            </span>
            <time dateTime={m.created_at}>{time.format(new Date(m.created_at))}</time>
          </button>
          {open && <MessageView id={m.id} name={name} preview={m.preview} />}
        </li>
      })}</ol>
    </div>)}</section>}
  </div>
}

function MessageView({ id, name, preview }: { id: string; name: (id: string) => string; preview?: string }) {
  const { phrasing, locale } = useStrings()
  const detail = useQuery({ queryKey: [`messages/${id}`], queryFn: ({ signal }) => api<MessageDetail>(`messages/${encodeURIComponent(id)}`, signal) })
  const when = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
  const d = detail.data
  if (detail.error != null) return <div className="log-detail"><ErrorNotice error={detail.error} /></div>
  if (!d) return <div className="log-detail muted">{phrasing("Loading…", "正在加载…")}</div>
  const verdict = d.verdict && verdicts[d.verdict]
  return <section className="log-detail" aria-label={phrasing("Message", "消息")}>
    {d.flags.length > 0 ? <div className="message-problems">
      {d.flags.map((f) => <div key={f} className="message-problem">
        {f === "approval_missing" ? <Eye size={16} /> : f === "unchecked" ? <CircleAlert size={16} /> : <ShieldAlert size={16} />}
        <div><b>{phrasing(...flagNames[f])}</b><p>{phrasing(...flagWhy[f])}</p></div>
      </div>)}
    </div> : <p className="message-fine"><CircleCheck size={15} />{phrasing("Checked before it went out, and sent as checked.", "发之前检查过，发出去的就是检查过的那版。")}</p>}
    {(d.text == null || d.text.split(/\s+/).filter(Boolean).join(" ") !== preview) && <pre className="record-text">{d.text ?? phrasing("Only a fingerprint of the text was kept.", "只留了文本的指纹，没有保存原文。")}</pre>}
    <dl className="record-check">
      <div><dt>{phrasing("To", "发给")}</dt><dd>{d.to.map((to, i) => <span key={to}>{i > 0 && phrasing(", ", "、")}<a className="text-link" href={`#people/${to}`}>{name(to)}<ArrowRight size={12} /></a></span>)}</dd></div>
      <div><dt>{phrasing("When", "时间")}</dt><dd>{[when.format(new Date(d.created_at)), phrasing(...(statuses[d.status] ?? [d.status, d.status]))].join(" · ")}</dd></div>
      <div><dt>{phrasing("Checked", "检查结果")}</dt><dd>{verdict
        ? <span className={`status-chip ${verdict[2]}`}>{phrasing(verdict[0], verdict[1])}</span>
        : phrasing("Not checked", "没检查")}</dd></div>
      {d.check_id && <div><dt>{phrasing("Tone checked by", "语气由谁检查")}</dt><dd><JudgedBy value={d.judged_by || "none"} /></dd></div>}
      <div><dt>{phrasing("Signed", "署名")}</dt><dd>{d.identity === "as_user" ? phrasing("As you; important ones came to you first", "代你发，重要的先给你看")
        : d.identity === "as_user_direct" ? phrasing("As you, without review", "代你发，不用审核") : phrasing("As the agent", "署名 agent")}
        {d.identity_override && <div className="override-detail"><OverrideNote override={d.identity_override} /></div>}</dd></div>
      {d.approved_by && <div><dt>{phrasing("Approved", "审批")}</dt><dd>{[d.approved_by === "user" ? phrasing("By you", "你通过的") : phrasing(`By ${d.approved_by}`, `${d.approved_by} 通过的`),
        d.approved_at && when.format(new Date(d.approved_at)), d.approval_edited ? phrasing("you edited the text", "你改过正文") : ""].filter(Boolean).join(" · ")}
        <DecisionTrail via={d.approval_via} said={d.approval_said} /></dd></div>}
      <div><dt>{phrasing("Sent", "发送")}</dt><dd>{phrasing(...(methods[d.method] ?? [d.method, d.method]))}</dd></div>
      {d.policy_version && <div><dt>{phrasing("Rules version", "规矩版本")}</dt><dd><code>{d.policy_version}</code></dd></div>}
    </dl>
    {asYou(d.identity) && d.text != null && d.to.length === 1 && <MessageVoice key={d.id} messageId={d.id} original={d.text} to={d.to[0]} name={name(d.to[0])} />}
  </section>
}
