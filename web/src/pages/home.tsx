// To do, the first page: what needs you now, at a glance, then each part.
// Drafts waiting for your approval come first (they block an agent), then
// sent messages with a problem, then people from setup to confirm.
import { useMemo, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, CircleAlert, CircleCheck, Eye, Users } from "lucide-react"
import { api, type Platform } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useSetup } from "./live"
import { flagNames, useNames, type MessageSummary } from "./check-live"
import { ApprovalsLive, usePendingApprovals } from "./approvals"

type Summary = MessageSummary & { preview?: string }

export function HomeLive({ go, platforms }: { go: (hash: string) => void; platforms: Platform[] }) {
  const { phrasing, locale } = useStrings()
  const name = useNames()
  const setup = useSetup()
  const messages = useQuery({ queryKey: ["messages?limit=500"], queryFn: ({ signal }) => api<Summary[]>("messages?limit=500", signal) })
  const approvals = usePendingApprovals()
  const when = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
  const platformName = (id: string) => platforms.find((p) => p.id === id)?.name ?? id
  const all = messages.data ?? []
  const flagged = all.filter((m) => m.flags.length)
  const people = setup.data && !setup.data.done ? setup.data.progress.guessed + setup.data.progress.pending : 0
  const waiting = approvals.data?.length ?? 0
  const total = waiting + flagged.length + (people ? 1 : 0)
  const weekAgo = Date.now() - 7 * 24 * 3600 * 1000
  const thisWeek = all.filter((m) => new Date(m.created_at).getTime() >= weekAgo)
  const jump = (id: string) => document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" })
  const loaded = messages.isSuccess && approvals.isSuccess
  const tiles: { key: string; count: number; label: [string, string]; hint: [string, string]; icon: ReactNode; target: string }[] = [
    { key: "approve", count: waiting, label: ["Waiting for your approval", "等你过目"], hint: ["An agent is waiting on these", "agent 正在等你决定"], icon: <Eye size={16} />, target: "inbox-approve" },
    { key: "problems", count: flagged.length, label: ["Sent with a problem", "发出去有问题"], hint: ["Already sent; see what to fix", "已经发出去了，看看要不要补救"], icon: <CircleAlert size={16} />, target: "home-problems" },
    { key: "setup", count: people, label: ["People to confirm", "待确认的人"], hint: ["Guessed during setup", "导入时推测的"], icon: <Users size={16} />, target: "home-setup" },
  ]

  return <div className="proto-page home-page">
    {loaded && <header className="home-head">
      {total ? <h2>{phrasing(total === 1 ? "One thing needs you" : `${total} things need you`, `有 ${total} 件事要你处理`)}</h2>
        : <h2 className="all-clear"><CircleCheck size={20} />{phrasing("Nothing needs you right now", "现在没有要你处理的事")}</h2>}
      <p className="muted">{thisWeek.length
        ? <>{phrasing(`Agents sent ${thisWeek.length} messages in the last 7 days`, `最近 7 天 agent 发了 ${thisWeek.length} 条消息`)}
          {" · "}<button type="button" className="link-button" onClick={() => go("messages")}>{phrasing("See all messages", "查看全部消息")}</button></>
        : phrasing("No messages sent in the last 7 days.", "最近 7 天没有发消息。")}</p>
    </header>}
    {loaded && total > 0 && <div className="home-tiles">{tiles.map((t) =>
      <button type="button" key={t.key} className={`home-tile ${t.key} ${t.count ? "" : "zero"}`} disabled={!t.count} onClick={() => jump(t.target)}>
        <span className="home-tile-top">{t.icon}<span>{phrasing(...t.label)}</span></span>
        <b>{t.count}</b>
        <small>{t.count ? phrasing(...t.hint) : phrasing("None", "没有")}</small>
      </button>)}</div>}

    <ApprovalsLive />

    {messages.error != null && <ErrorNotice error={messages.error} />}
    {flagged.length > 0 && <section className="home-section" aria-labelledby="home-problems">
      <div className="home-section-head">
        <h2 id="home-problems" className="section-title"><CircleAlert size={16} />{phrasing("Sent with a problem", "发出去有问题的")}<span className="nav-count">{flagged.length}</span></h2>
        <button type="button" className="link-button" onClick={() => go("messages")}>{phrasing("All messages", "全部消息")}<ArrowRight size={12} /></button>
      </div>
      <p className="muted home-section-hint">{phrasing("These already went out. Open one to see what went wrong; if the rules were the problem, change them so it doesn't happen again.",
        "这些已经发出去了。点开看是哪里出了问题；如果是规矩没写好，改一下，下次就不会再这样。")}</p>
      <ol className="log-list">{flagged.slice(0, 8).map((m) => {
        const to = m.to.map(name).join(phrasing(", ", "、"))
        return <li key={m.id}><button type="button" className="log-row" aria-label={`${phrasing(`To ${to}`, `给${to}`)} · ${m.flags.map((f) => phrasing(...flagNames[f])).join(" · ")}`} onClick={() => go(`messages/${m.id}`)}>
          <span className="log-mark problem" aria-hidden="true"><CircleAlert size={15} /></span>
          <span className="log-main">
            <span className="log-text">{m.preview || <i className="muted">{phrasing("Text not kept", "没有保存原文")}</i>}</span>
            <span className="log-meta">
              <span>{phrasing("To ", "发给 ")}<b>{to}</b></span>
              {m.platform && <span>{platformName(m.platform)}</span>}
              {m.flags.map((f) => <span key={f} className="row-problem">{phrasing(...flagNames[f])}</span>)}
            </span>
          </span>
          <time dateTime={m.created_at}>{when.format(new Date(m.created_at))}</time>
        </button></li>
      })}</ol>
      {flagged.length > 8 && <button type="button" className="link-button home-more" onClick={() => go("messages")}>{phrasing(`${flagged.length - 8} more in Messages`, `还有 ${flagged.length - 8} 条，去消息页看`)}<ArrowRight size={12} /></button>}
    </section>}

    {people > 0 && <section className="home-section" aria-labelledby="home-setup">
      <h2 id="home-setup" className="section-title"><Users size={16} />{phrasing("People to confirm", "待确认的人")}<span className="nav-count">{people}</span></h2>
      <div className="panel home-setup">
        <div><b>{phrasing(`Setup imported people and guessed ${people} of them`, `导入时有 ${people} 个人是推测的`)}</b>
          <small>{phrasing("Their relationship and how well you know them were guessed. Confirm or correct them so the rules fit.", "关系和熟悉程度是推测的。确认或改一下，规矩才对得上。")}</small></div>
        <Button className="primary" onClick={() => go("people")}>{phrasing("Review people", "去确认")}<ArrowRight size={13} /></Button>
      </div>
    </section>}
  </div>
}
