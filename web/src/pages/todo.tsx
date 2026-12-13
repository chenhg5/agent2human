// To do: the work waiting for you. Drafts waiting for your approval come
// first (they block an agent), then sent messages with a problem, then
// people from setup to confirm. The overview lives on Home.
import { lazy, Suspense, useMemo, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowRight, CircleAlert, CircleCheck, Eye, Users } from "lucide-react"
import { api, type Platform } from "../api"
import { useStrings } from "../strings"
import { Logo } from "../brand/logo"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useSetup } from "./live"
import { flagNames, useNames, type MessageSummary } from "./check-live"
import { ApprovalsLive, usePendingApprovals } from "./approvals"
import { WeekDigest, type Digest } from "./week"
import type { ReviewProposal } from "./review-live"

const ReviewTodo = lazy(() => import("./review-live").then((m) => ({ default: m.ReviewTodo })))

type Summary = MessageSummary & { preview?: string }

export function TodoLive({ go, platforms, focus = "" }: { go: (hash: string) => void; platforms: Platform[]; focus?: string }) {
  const { phrasing, locale } = useStrings()
  const name = useNames()
  const setup = useSetup()
  const messages = useQuery({ queryKey: ["messages?limit=500"], queryFn: ({ signal }) => api<Summary[]>("messages?limit=500", signal) })
  const approvals = usePendingApprovals()
  const digest = useQuery({ queryKey: ["digest?since=7d"], queryFn: ({ signal }) => api<Digest>("digest?since=7d", signal) })
  const proposals = useQuery({ queryKey: ["review/proposals"], queryFn: ({ signal }) => api<ReviewProposal[]>("review/proposals", signal) })
  const when = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }), [locale])
  const platformName = (id: string) => platforms.find((p) => p.id === id)?.name ?? id
  const all = messages.data ?? []
  const flagged = all.filter((m) => m.flags.length)
  const people = setup.data && !setup.data.done ? setup.data.progress.guessed + setup.data.progress.pending : 0
  const waiting = approvals.data?.length ?? 0
  const review = digest.data?.review
  const reviewWaiting = (!!review && !!(review.suggestions.length || review.tightened.length || review.after_send.length)) || !!proposals.data?.some((p) => p.status === "proposed")
  const empty = messages.isSuccess && approvals.isSuccess && !waiting && !flagged.length && !people && !focus && !reviewWaiting
  return <div className="proto-page home-page todo-page">
    <WeekDigest go={go} />
    {empty && <TodoEmpty go={go} week={all.filter((m) => Date.now() - new Date(m.created_at).getTime() < 7 * 24 * 3600 * 1000).length} />}
    <ApprovalsLive focus={focus} />
    <Suspense fallback={null}><ReviewTodo review={review} /></Suspense>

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

/** Nothing to do: say so calmly, show what is being watched (all at zero), and where to go next. */
function TodoEmpty({ go, week }: { go: (hash: string) => void; week: number }) {
  const { phrasing } = useStrings()
  const watched: [ReactNode, [string, string], [string, string]][] = [
    [<Eye size={15} />, ["Waiting for your approval", "等你过目"], ["Drafts an agent asked you to look at before sending", "agent 发之前请你看的草稿"]],
    [<CircleAlert size={15} />, ["Sent with a problem", "发出去有问题"], ["Sent without a check, without your check, or changed after it", "没检查、没经你过目、检查后又改过"]],
    [<Users size={15} />, ["People to confirm", "待确认的人"], ["Relationships guessed during setup", "导入时推测的关系"]],
  ]
  return <section className="todo-empty" aria-labelledby="todo-empty-title">
    <div className="todo-empty-mark" aria-hidden="true"><Logo className="todo-watermark" /><span className="todo-empty-tile"><CircleCheck size={26} /></span></div>
    <h2 id="todo-empty-title">{phrasing("All caught up", "都处理完了")}</h2>
    <p className="muted">{phrasing("No agent is waiting on you, and nothing sent has a problem. New items show up here as soon as they happen.",
      "没有 agent 在等你决定，发出去的消息也没发现问题。有新情况会第一时间出现在这里。")}</p>
    <ul className="todo-watched" aria-label={phrasing("What To do watches", "待处理在留意的事")}>
      {watched.map(([icon, label, hint]) => <li key={label[0]}>{icon}<span><b>{phrasing(...label)}</b><small>{phrasing(...hint)}</small></span><span className="todo-zero">0</span></li>)}
    </ul>
    <div className="todo-next">
      <Button onClick={() => go("messages")}>{week ? phrasing(`See the ${week} sent this week`, `看看这周发的 ${week} 条`) : phrasing("See messages", "看看消息")}<ArrowRight size={13} /></Button>
      <Button onClick={() => go("home")}>{phrasing("Back to Home", "回首页")}<ArrowRight size={13} /></Button>
    </div>
  </section>
}
