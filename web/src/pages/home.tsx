// Home: the overview. How things stand (what needs you, how the agent has been
// writing lately), what you have set up, the latest messages, and what is left
// to set up. To do holds the work itself; Messages holds the log.
import { useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, BookText, Circle, CircleAlert, CircleCheck, Gauge, Inbox, Users } from "lucide-react"
import { api, type Platform } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { useAllRules, useContacts, useGroups, usePacks, useSetup } from "./live"
import { flagNames, JudgedBy, useJudge, useNames, type MessageSummary } from "./check-live"
import { usePendingApprovals } from "./approvals"

type Summary = MessageSummary & { preview?: string }
const DAY = 24 * 3600 * 1000
const startOfDay = (t: number) => { const d = new Date(t); d.setHours(0, 0, 0, 0); return d.getTime() }

export function HomeLive({ go, platforms, openSettings }: { go: (hash: string) => void; platforms: Platform[]; openSettings: () => void }) {
  const { phrasing } = useStrings()
  const name = useNames()
  const messages = useQuery({ queryKey: ["messages?limit=500"], queryFn: ({ signal }) => api<Summary[]>("messages?limit=500", signal) })
  const approvals = usePendingApprovals()
  const setup = useSetup()
  const contacts = useContacts(), groups = useGroups(), rules = useAllRules(), packs = usePacks(), judge = useJudge()
  const all = messages.data ?? []
  const today = startOfDay(Date.now())
  const week = all.filter((m) => new Date(m.created_at).getTime() >= today - 6 * DAY)
  const lastWeek = all.filter((m) => { const t = new Date(m.created_at).getTime(); return t >= today - 13 * DAY && t < today - 6 * DAY })
  const flagged = all.filter((m) => m.flags.length)
  const toConfirm = setup.data && !setup.data.done ? setup.data.progress.guessed + setup.data.progress.pending : 0
  const todo = (approvals.data?.length ?? 0) + flagged.length + (toConfirm ? 1 : 0)
  const hour = new Date().getHours()
  const greeting = hour < 5 ? phrasing("Working late", "夜深了") : hour < 12 ? phrasing("Good morning", "早上好") : hour < 18 ? phrasing("Good afternoon", "下午好") : phrasing("Good evening", "晚上好")
  const people = (contacts.data ?? []).length
  const chats = (groups.data ?? []).filter((g) => g.audience !== "public").length
  const publics = (groups.data ?? []).filter((g) => g.audience === "public").length
  const packsOn = (packs.data ?? []).filter((p) => !p.off && p.scopes.length).length
  const ready = messages.isSuccess && approvals.isSuccess

  const steps = [
    { done: !!setup.data?.done || toConfirm === 0, label: phrasing("Confirm the people setup imported", "确认导入的人"), go: () => go("people") },
    { done: !!judge.data?.configured, label: phrasing("Choose who checks tone and judgment", "选一个检查语气和分寸的模型"), go: openSettings },
    { done: publics > 0, label: phrasing("Add a place you post publicly", "加一个公开发布的地方"), go: () => go("people") },
    { done: all.length > 0, label: phrasing("Have an agent check and log its first message", "让 agent 检查并记下第一条消息"), go: () => go("messages") },
  ]
  const left = steps.filter((s) => !s.done).length

  return <div className="proto-page dash">
    <header className="dash-hero">
      <div>
        <p className="dash-greeting">{greeting}</p>
        <h2>{!ready ? " " : todo
          ? phrasing(todo === 1 ? "One thing needs you." : `${todo} things need you.`, `有 ${todo} 件事要你处理。`)
          : phrasing("All clear. The agent is writing by your rules.", "一切正常，agent 在按你的规矩说话。")}</h2>
        <p className="muted">{ready && (week.length
          ? phrasing(`${week.length} ${week.length === 1 ? "message" : "messages"} sent in the last 7 days${flagged.length ? `; ${flagged.length} need a look` : ", none with a problem"}.`,
            `最近 7 天发了 ${week.length} 条消息${flagged.length ? `，${flagged.length} 条要你看一下` : "，都没有问题"}。`)
          : phrasing("No messages in the last 7 days.", "最近 7 天没有发消息。"))}</p>
      </div>
      {ready && (todo
        ? <Button className="primary dash-cta" onClick={() => go("inbox")}><Inbox size={15} />{phrasing(`Open To do (${todo})`, `去处理（${todo}）`)}</Button>
        : <span className="dash-ok"><CircleCheck size={16} />{phrasing("Nothing to do", "没有待处理")}</span>)}
    </header>

    <div className="dash-grid">
      <section className="panel dash-activity" aria-labelledby="dash-activity">
        <div className="dash-panel-head">
          <h3 id="dash-activity">{phrasing("Messages sent", "发出的消息")}</h3>
          <button type="button" className="link-button" onClick={() => go("messages")}>{phrasing("All messages", "全部消息")}<ArrowRight size={12} /></button>
        </div>
        <div className="dash-figures">
          <div><b>{week.length}</b><span>{phrasing("last 7 days", "最近 7 天")}</span>
            {lastWeek.length > 0 || week.length > 0 ? <small>{week.length === lastWeek.length ? phrasing("same as the week before", "和前一周一样")
              : phrasing(`${week.length > lastWeek.length ? "+" : "−"}${Math.abs(week.length - lastWeek.length)} vs the week before`, `比前一周${week.length > lastWeek.length ? "多" : "少"} ${Math.abs(week.length - lastWeek.length)} 条`)}</small> : null}</div>
          <div><b>{all.length}</b><span>{phrasing("logged in all", "一共记下")}</span></div>
        </div>
        <DailyChart messages={all} today={today} />
      </section>

      <section className="panel dash-quality" aria-labelledby="dash-quality">
        <div className="dash-panel-head"><h3 id="dash-quality">{phrasing("How they went out", "发得怎么样")}</h3></div>
        <Quality messages={all} onOpen={() => go("inbox")} />
      </section>
    </div>

    <div className="dash-cards">
      <button type="button" className="dash-card" onClick={() => go("people")}>
        <span className="dash-card-head"><Users size={16} />{phrasing("People", "人")}<ArrowRight size={13} /></span>
        <b>{people}</b>
        <small>{phrasing(`${chats} group chats · ${publics} public places`, `${chats} 个群 · ${publics} 个公开发布的地方`)}</small>
      </button>
      <button type="button" className="dash-card" onClick={() => go("rules")}>
        <span className="dash-card-head"><BookText size={16} />{phrasing("Rules", "规矩")}<ArrowRight size={13} /></span>
        <b>{rules.data?.length ?? "—"}</b>
        <small>{phrasing(`${packsOn} rule packs in use`, `${packsOn} 个规矩包在用`)}</small>
      </button>
      <button type="button" className="dash-card" onClick={openSettings}>
        <span className="dash-card-head"><Gauge size={16} />{phrasing("Tone and judgment", "语气和分寸")}<ArrowRight size={13} /></span>
        <b className="dash-card-word">{judge.data?.configured ? phrasing("Checked", "会检查") : phrasing("Not checked", "不检查")}</b>
        <small>{judge.data?.configured ? <JudgedBy value={judge.data.judged_by} /> : phrasing("Only the hard rules are checked", "现在只检查硬规则")}</small>
      </button>
    </div>

    <div className={`dash-grid ${left ? "" : "one"}`}>
      <section className="panel dash-recent" aria-labelledby="dash-recent">
        <div className="dash-panel-head"><h3 id="dash-recent">{phrasing("Latest messages", "最近发出")}</h3></div>
        {!all.length && ready && <p className="muted dash-none">{phrasing("Nothing logged yet. Agents log what they send with a2h message log add.", "还没有记录。agent 发出消息后会用 a2h message log add 记下来。")}</p>}
        <ol>{all.slice(0, 5).map((m) => {
          const to = m.to.map(name).join(phrasing(", ", "、"))
          return <li key={m.id}><button type="button" className="dash-msg" onClick={() => go(`messages/${m.id}`)}>
            <span className={`log-mark ${m.flags.length ? "problem" : m.status === "failed" ? "failed" : "fine"}`} aria-hidden="true">
              {m.flags.length || m.status === "failed" ? <CircleAlert size={14} /> : <CircleCheck size={14} />}</span>
            <span className="min-w-0">
              <span className="dash-msg-text">{m.preview || phrasing("Text not kept", "没有保存原文")}</span>
              <small>{phrasing(`To ${to}`, `发给 ${to}`)}{m.platform ? ` · ${platforms.find((p) => p.id === m.platform)?.name ?? m.platform}` : ""}
                {m.flags.length > 0 && <span className="row-problem"> · {phrasing(...flagNames[m.flags[0]])}</span>}</small>
            </span>
            <RelativeTime iso={m.created_at} />
          </button></li>
        })}</ol>
      </section>
      {left > 0 && <section className="panel dash-steps" aria-labelledby="dash-steps">
        <div className="dash-panel-head"><h3 id="dash-steps">{phrasing("Getting set up", "还可以设置的")}</h3><span className="muted">{phrasing(`${steps.length - left} of ${steps.length}`, `${steps.length - left}/${steps.length}`)}</span></div>
        <div className="dash-progress" role="progressbar" aria-label={phrasing("Set up", "设置进度")} aria-valuemin={0} aria-valuemax={steps.length} aria-valuenow={steps.length - left}>
          <span style={{ width: `${(steps.length - left) / steps.length * 100}%` }} /></div>
        <ul>{steps.map((s) => <li key={s.label}>
          {s.done ? <span className="dash-step done"><CircleCheck size={15} /><span>{s.label}</span></span>
            : <button type="button" className="dash-step" onClick={s.go}><Circle size={15} /><span>{s.label}</span><ArrowRight size={13} /></button>}
        </li>)}</ul>
      </section>}
    </div>
  </div>
}

function RelativeTime({ iso }: { iso: string }) {
  const { phrasing, locale } = useStrings()
  const t = new Date(iso).getTime(), minutes = Math.round((Date.now() - t) / 60000)
  const rel = new Intl.RelativeTimeFormat(locale, { numeric: "auto" })
  const text = minutes < 1 ? phrasing("just now", "刚刚") : minutes < 60 ? rel.format(-minutes, "minute") : minutes < 1440 ? rel.format(-Math.round(minutes / 60), "hour") : rel.format(-Math.round(minutes / 1440), "day")
  return <time dateTime={iso} title={new Date(iso).toLocaleString(locale)}>{text}</time>
}

/** Messages per day over the last 14 days: past days muted, today in the accent; each bar has its own tooltip. */
function DailyChart({ messages, today }: { messages: Summary[]; today: number }) {
  const { phrasing, locale } = useStrings()
  const [hover, setHover] = useState<number | null>(null)
  const fmt = useMemo(() => new Intl.DateTimeFormat(locale, { month: "short", day: "numeric" }), [locale])
  const weekday = useMemo(() => new Intl.DateTimeFormat(locale, { weekday: "short" }), [locale])
  const days = Array.from({ length: 14 }, (_, i) => {
    const start = today - (13 - i) * DAY
    const items = messages.filter((m) => { const t = new Date(m.created_at).getTime(); return t >= start && t < start + DAY })
    return { start, count: items.length, problems: items.filter((m) => m.flags.length).length }
  })
  const max = Math.max(1, ...days.map((d) => d.count))
  const top = max <= 4 ? max : Math.ceil(max / 5) * 5
  const label = (d: { start: number }) => d.start === today ? phrasing("Today", "今天") : fmt.format(d.start)
  return <figure className="daily-chart">
    <div className="daily-plot" role="group" aria-label={phrasing(`Messages per day over the last 14 days; most in one day: ${max}`, `最近 14 天每天发出的消息数，最多一天 ${max} 条`)}>
      <span className="daily-top" aria-hidden="true">{top}</span>
      {days.map((d, i) => <span key={d.start} className={`daily-col ${d.start === today ? "today" : ""} ${hover === i ? "on" : ""}`}
        tabIndex={0} role="img" aria-label={`${label(d)}: ${phrasing(`${d.count} ${d.count === 1 ? "message" : "messages"}`, `${d.count} 条`)}`}
        onPointerEnter={() => setHover(i)} onPointerLeave={() => setHover(null)} onFocus={() => setHover(i)} onBlur={() => setHover(null)}>
        <span className="daily-bar" style={{ height: d.count ? `max(4px, ${d.count / top * 100}%)` : 0 }} />
        {hover === i && <span className={`daily-tip ${i > 10 ? "left" : ""}`} role="tooltip">
          <b>{phrasing(`${d.count} ${d.count === 1 ? "message" : "messages"}`, `${d.count} 条`)}</b>
          {d.problems > 0 && <span className="row-problem">{phrasing(`${d.problems} with a problem`, `${d.problems} 条有问题`)}</span>}
          <span>{label(d)} · {weekday.format(d.start)}</span>
        </span>}
      </span>)}
    </div>
    <div className="daily-axis" aria-hidden="true"><span>{fmt.format(days[0].start)}</span><span>{fmt.format(days[7].start)}</span><span>{phrasing("Today", "今天")}</span></div>
    <table className="sr-only"><caption>{phrasing("Messages per day", "每天发出的消息")}</caption>
      <thead><tr><th>{phrasing("Day", "日期")}</th><th>{phrasing("Messages", "消息")}</th><th>{phrasing("With a problem", "有问题")}</th></tr></thead>
      <tbody>{days.map((d) => <tr key={d.start}><td>{label(d)}</td><td>{d.count}</td><td>{d.problems}</td></tr>)}</tbody></table>
  </figure>
}

/** Of everything logged: checked and sent as checked, then each kind of problem. Icon and words, never colour alone. */
function Quality({ messages, onOpen }: { messages: Summary[]; onOpen: () => void }) {
  const { phrasing } = useStrings()
  const clean = messages.filter((m) => !m.flags.length).length
  const rows = (["approval_missing", "unchecked", "text_changed_after_check"] as const).map((f) => ({ f, n: messages.filter((m) => m.flags.includes(f)).length }))
  const total = Math.max(1, messages.length)
  return <div className="quality">
    <div className="quality-head"><b>{messages.length ? `${Math.round(clean / total * 100)}%` : "—"}</b>
      <span>{phrasing("checked before sending and sent as checked", "发之前检查过，发出去的就是检查过的那版")}</span></div>
    <div className="quality-meter" aria-hidden="true"><span style={{ width: `${clean / total * 100}%` }} /></div>
    <ul>
      <li><CircleCheck size={14} className="ok" /><span>{phrasing("No problem", "没问题")}</span><b>{clean}</b></li>
      {rows.map(({ f, n }) => <li key={f} className={n ? "" : "zero"}><CircleAlert size={14} className={n ? "bad" : ""} /><span>{phrasing(...flagNames[f])}</span><b>{n}</b></li>)}
    </ul>
    {rows.some((r) => r.n) && <button type="button" className="link-button" onClick={onOpen}>{phrasing("See them in To do", "去待处理里看")}<ArrowRight size={12} /></button>}
  </div>
}
