import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, CircleCheck, GitMerge, Plus, SkipForward, Star, X } from "lucide-react"
import { api, RequestError, type Clearance, type Familiarity, type Platform, type SetupCandidate, type SetupView, type StyleView } from "../api"
import { familiarityName, useStrings } from "../strings"
import { type Catalog, Empty, ErrorNotice, matches, nameOf } from "./common"
import { fieldLabel } from "./accounts"
import { StyleRows } from "./style"
import { Avatar, avatarURL, Button, ContextSelect, GuessMark, Panel, SearchField } from "./ui"

type Filter = "" | "guessed" | "confirmed" | "pending" | "skipped"
type Answer = Partial<{ role: string; familiarity: Familiarity; clearance: Clearance; group_kind: string; key_members: string[]; skip: boolean; merge_into: string; confirm: boolean }>

const familiarities: Familiarity[] = ["stranger", "acquaintance", "familiar", "close"]
const clearances: Clearance[] = ["public", "internal", "confidential", "restricted"]
const groupKinds = ["chat", "team", "project"] as const

function statusOf(candidate: SetupCandidate): Exclude<Filter, ""> | "merged" {
  return candidate.status
}

export function SetupReview({ data, platforms }: { data: Catalog; platforms: Platform[] }) {
  const { phrasing, t } = useStrings()
  const queryClient = useQueryClient()
  const [filter, setFilter] = useState<Filter>("")
  const [query, setQuery] = useState("")
  const [selected, setSelected] = useState("")
  const setup = useQuery({ queryKey: ["setup"], queryFn: ({ signal }) => api<SetupView>("setup", signal) })
  const refresh = (view: SetupView) => {
    queryClient.setQueryData(["setup"], view)
    void queryClient.invalidateQueries({ predicate: ({ queryKey }) => queryKey[0] !== "setup" })
  }
  const answer = useMutation({
    mutationFn: ({ id, change }: { id: string; change: Answer }) => api<SetupView>(`setup/candidates/${encodeURIComponent(id)}`, undefined, change, "PATCH"),
    onSuccess: refresh,
  })
  const confirmAll = useMutation({ mutationFn: () => api<SetupView>("setup/confirm", undefined, {}), onSuccess: refresh })

  if (setup.isPending) return <p className="content-state muted" role="status">{t("loading")}</p>
  if (setup.error instanceof RequestError && setup.error.code === "no_setup") return <Empty>
    <b>{phrasing("No setup to review yet", "还没有要确认的导入")}</b>
    <p>{phrasing("Ask your agent to set up a2h in the terminal (it follows the a2h-setup skill). The people it imports and guesses about show up here.",
      "在终端里让 agent 帮你设置 a2h（它会按 a2h-setup skill 来做）。它导入的人和推测的信息会出现在这里。")}</p>
  </Empty>
  if (setup.error) return <div className="content-state"><ErrorNotice error={setup.error} /></div>
  const view = setup.data
  const candidates = view.candidates.filter((c) => c.status !== "merged").sort((a, b) => b.score - a.score)
  const counts = { guessed: view.progress.guessed, confirmed: view.progress.confirmed, pending: view.progress.pending, skipped: view.progress.skipped }
  const visible = candidates.filter((c) => (!filter || statusOf(c) === filter) &&
    matches([c.name, c.title, c.department, c.tenant, ...(c.hints ?? [])].join(" "), query))
  const active = candidates.find((c) => c.id === selected) ?? visible[0]
  const total = Math.max(1, counts.guessed + counts.confirmed + counts.pending + counts.skipped)
  const labels: Record<Exclude<Filter, "">, string> = {
    guessed: phrasing("Guessed", "推测"), confirmed: phrasing("Confirmed", "已确认"), pending: phrasing("To ask", "待问"), skipped: phrasing("Skipped", "跳过"),
  }
  const busy = answer.isPending || confirmAll.isPending
  return <div className="setup-review">
    <div className="setup-bar">
      <div className="setup-progress">
        <div className="progress-track" role="img" aria-label={(Object.keys(counts) as (keyof typeof counts)[]).map((key) => `${labels[key]} ${counts[key]}`).join(", ")}>
          {(["confirmed", "guessed", "pending", "skipped"] as const).map((key) => counts[key] > 0 &&
            <i key={key} className={`progress-${key}`} style={{ width: `${(counts[key] / total) * 100}%` }} />)}
        </div>
        <div className="progress-legend">
          {(["confirmed", "guessed", "pending", "skipped"] as const).map((key) => <span key={key}><i className={`progress-${key}`} />{labels[key]} <b>{counts[key]}</b></span>)}
          <span className="muted">{phrasing("From", "来源")} {view.session.sources.map((source) => sourceName(platforms, source, phrasing)).join(phrasing(", ", "、"))}</span>
        </div>
      </div>
      {view.done
        ? <span className="setup-done" role="status"><CircleCheck size={16} />{phrasing("All confirmed", "已全部确认")}</span>
        : <Button className="primary" disabled={busy} onClick={() => confirmAll.mutate()}><Check size={14} />{phrasing("Confirm all", "全部确认")}</Button>}
    </div>
    {view.done && <p className="setup-done-note">{phrasing("Your agent can carry on now. You can still change anyone below; changes are saved right away.",
      "agent 可以继续了。下面的内容仍然可以改，改动会立即保存。")}</p>}
    {(answer.error || confirmAll.error) && <div className="content-state"><ErrorNotice error={answer.error ?? confirmAll.error} /></div>}
    <div className="contacts-view">
      <div className="contact-list">
        <div className="list-header">
          <SearchField label={phrasing("Search imported people", "搜索导入的人")} value={query} onChange={setQuery} />
          <div className="segments setup-filter" role="group" aria-label={phrasing("Show", "显示")}>
            <Button aria-pressed={filter === ""} onClick={() => setFilter("")}>{phrasing("All", "全部")}</Button>
            {(["guessed", "pending", "confirmed", "skipped"] as const).filter((key) => counts[key] > 0 || filter === key).map((key) =>
              <Button key={key} aria-pressed={filter === key} onClick={() => setFilter(key)}>{labels[key]} {counts[key]}</Button>)}
          </div>
        </div>
        <div className="list-body">
          {!visible.length && <p className="muted px-3 py-4">{phrasing("Nobody here.", "这里没有人。")}</p>}
          {visible.map((c) => <button type="button" key={c.id} id={`candidate-${c.id}`} className="contact-row" aria-current={c.id === active?.id} onClick={() => setSelected(c.id)}>
            <CandidateAvatar candidate={c} data={data} />
            <span className="min-w-0"><b>{c.name}</b><small>{subtitle(c, phrasing)}</small></span>
            <StatusMark candidate={c} labels={labels} />
          </button>)}
        </div>
      </div>
      {active ? <CandidateDetails key={active.id} candidate={active} view={view} data={data} platforms={platforms} busy={busy}
        onAnswer={(change) => answer.mutate({ id: active.id, change })} onSelect={(id) => { setFilter(""); setSelected(id) }} />
        : <Empty>{phrasing("Pick someone on the left.", "在左边选一个人。")}</Empty>}
    </div>
  </div>
}

function subtitle(c: SetupCandidate, phrasing: ReturnType<typeof useStrings>["phrasing"]) {
  if (c.kind === "group") return phrasing(`${c.member_count ?? c.members?.length ?? 0} members · ${c.message_count ?? 0} messages`, `${c.member_count ?? c.members?.length ?? 0} 人 · ${c.message_count ?? 0} 条消息`)
  return [c.title, c.department ?? c.tenant].filter(Boolean).join(" · ") || phrasing(`${(c.dm_count_in ?? 0) + (c.dm_count_out ?? 0)} direct messages`, `${(c.dm_count_in ?? 0) + (c.dm_count_out ?? 0)} 条私聊`)
}

function CandidateAvatar({ candidate, data, large = false }: { candidate: SetupCandidate; data: Catalog; large?: boolean }) {
  if (candidate.kind === "group") return <span aria-hidden="true" className={large ? "avatar big" : "avatar"}>#</span>
  const id = candidate.contact_id
  const has = candidate.has_avatar || (!!id && !!data.contacts.find((contact) => contact.id === id)?.has_avatar)
  return <Avatar name={candidate.name} large={large} src={id ? avatarURL(id, has) : undefined} />
}

const sourceName = (platforms: Platform[], id: string, phrasing: ReturnType<typeof useStrings>["phrasing"]) =>
  id === "email" && !platforms.some((platform) => platform.id === id) ? phrasing("Email", "邮件") : nameOf(platforms, id)

function StatusMark({ candidate, labels }: { candidate: SetupCandidate; labels: Record<"guessed" | "confirmed" | "pending" | "skipped", string> }) {
  const status = statusOf(candidate)
  if (status === "guessed") return <span className="guess-mark ml-auto">{labels.guessed}</span>
  if (status === "pending") return <span className="status-mark pending ml-auto">{labels.pending}</span>
  if (status === "skipped") return <span className="status-mark ml-auto">{labels.skipped}</span>
  if (status === "confirmed") return <span className="status-mark confirmed ml-auto" title={labels.confirmed}><Check size={13} aria-hidden="true" /><span className="sr-only">{labels.confirmed}</span></span>
  return null
}

function CandidateDetails({ candidate: c, view, data, platforms, busy, onAnswer, onSelect }: {
  candidate: SetupCandidate; view: SetupView; data: Catalog; platforms: Platform[]; busy: boolean
  onAnswer: (change: Answer) => void; onSelect: (id: string) => void
}) {
  const { phrasing, t } = useStrings()
  const byID = new Map(view.candidates.map((item) => [item.id, item]))
  const guessed = new Set(c.guessed)
  const evidence = c.guess?.evidence ?? []
  const value = (field: string) => c.values[field] ?? ""
  const field = (name: "role" | "familiarity" | "clearance" | "group_kind", label: string, choices: { id: string; name: string }[]) =>
    <div className="kv setup-field">
      <span>{label}</span>
      <ContextSelect label={label} empty={name === "clearance" ? phrasing("From the role", "跟随角色") : phrasing("Not set", "未设置")} value={value(name)} choices={choices}
        onChange={(next) => next && onAnswer({ [name]: next })} />
      {guessed.has(name) ? <GuessMark evidence={evidence} /> : value(name) ? <span className="status-mark confirmed"><Check size={12} aria-hidden="true" />{phrasing("Yours", "你定的")}</span> : <span />}
    </div>
  const keyMembers = new Set(c.answer?.key_members ?? [])
  return <article className="contact-detail setup-detail">
    <header className="contact-header"><CandidateAvatar candidate={c} data={data} large /><div>
      <h2>{c.name}</h2>
      {(c.title || c.department || c.tenant) && <p>{[c.title, c.department, c.tenant].filter(Boolean).join(" · ")}</p>}
      <div className="contact-tags">
        {c.sources.map((source) => <span className="chip" key={source}>{sourceName(platforms, source, phrasing)}</span>)}
        {c.external && <span className="chip">{phrasing("External", "外部")}</span>}
      </div>
    </div></header>
    <div className="contact-panels">
      {c.status === "guessed" && <div className="guess-banner">
        <div><b>{phrasing("a2h guessed these values", "这些值是 a2h 推测的")}</b>
          <ul>{evidence.map((item) => <li key={item}>{item}</li>)}</ul>
        </div>
        <Button disabled={busy} onClick={() => onAnswer({ confirm: true })}><Check size={14} />{phrasing("Looks right", "没问题")}</Button>
      </div>}
      {c.status === "pending" && <p className="notice" role="note">{phrasing("a2h could not guess this person's role. Pick one, or skip them.", "a2h 猜不出这个人的角色。选一个，或者跳过。")}</p>}
      {c.status === "skipped" && <p className="notice muted-notice" role="note">{phrasing("Skipped: not written to your contacts.", "已跳过：不会写进通讯录。")}</p>}
      <Panel title={c.kind === "group" ? phrasing("Group", "群") : phrasing("Relationship", "关系")}>
        {c.kind === "group"
          ? field("group_kind", phrasing("Kind", "类型"), groupKinds.map((id) => ({ id, name: t(id) })))
          : <>
            {field("role", t("role"), data.roles.map(({ id, name }) => ({ id, name })))}
            {field("familiarity", t("familiarity"), familiarities.map((id) => ({ id, name: t(familiarityName(id)) })))}
            {field("clearance", t("clearance"), clearances.map((id) => ({ id, name: t(id) })))}
          </>}
        {c.status !== "guessed" && evidence.length > 0 && <div className="plain-row"><div className="muted">{phrasing("Evidence", "依据")}</div>
          <ul className="evidence-list">{evidence.map((item) => <li key={item}>{item}</li>)}</ul></div>}
        <div className="setup-actions plain-row">
          {c.status !== "skipped" && <Button className="subtle" disabled={busy} onClick={() => onAnswer({ skip: true })}><SkipForward size={14} />{phrasing("Skip", "跳过")}</Button>}
          {c.suggestions?.map((id) => byID.get(id) && <Button key={id} className="subtle" disabled={busy} onClick={() => onAnswer({ merge_into: id })}>
            <GitMerge size={14} />{phrasing(`Same person as ${byID.get(id)!.name} (${id})`, `和 ${byID.get(id)!.name}（${id}）是同一个人`)}
          </Button>)}
        </div>
      </Panel>
      {c.kind === "group" ? <Panel title={phrasing("Members", "成员")}>
        {(c.members ?? []).map((id) => <div className="kv" key={id}>
          <a href={`#setup`} className="directory-link" onClick={(event) => { event.preventDefault(); onSelect(id) }}>{byID.get(id)?.name ?? id}</a>
          <span className="muted">{byID.get(id)?.title ?? ""}</span>
          <Button className="subtle" aria-pressed={keyMembers.has(id)} disabled={busy}
            onClick={() => onAnswer({ key_members: keyMembers.has(id) ? [...keyMembers].filter((m) => m !== id) : [...keyMembers, id] })}>
            <Star size={13} fill={keyMembers.has(id) ? "currentColor" : "none"} />{t("keyMember")}
          </Button>
        </div>)}
        {(c.member_count ?? 0) > (c.members?.length ?? 0) && <p className="plain-row muted">{phrasing(`${c.member_count} members in all; people you never talk to are not imported.`, `共 ${c.member_count} 人；从没聊过的人不导入。`)}</p>}
      </Panel> : <Panel title={phrasing("How you talk", "往来")}>
        <div className="kv"><span>{phrasing("Direct messages", "私聊")}</span><div>{phrasing(`${c.dm_count_in ?? 0} received, ${c.dm_count_out ?? 0} sent`, `收 ${c.dm_count_in ?? 0} 条，发 ${c.dm_count_out ?? 0} 条`)}</div></div>
        {c.last_contact && <div className="kv"><span>{phrasing("Last contact", "最近联系")}</span><div>{c.last_contact}</div></div>}
        {!!c.shared_groups?.length && <div className="kv"><span>{phrasing("Shared groups", "共同的群")}</span><div className="directory-tags">
          {c.shared_groups.map((id) => <a key={id} href="#setup" className="directory-link" onClick={(event) => { event.preventDefault(); onSelect(id) }}>{byID.get(id)?.name ?? id}</a>)}
        </div></div>}
        {!!c.hints?.length && <div className="kv"><span>{phrasing("Agent's notes", "agent 的观察")}</span><ul>{c.hints.map((hint) => <li key={hint}>{hint}</li>)}</ul></div>}
      </Panel>}
      {c.accounts.length > 0 && <Panel title={t("identities")}>
        {c.accounts.map((account, index) => {
          const label = account.field ? fieldLabel(account.platform, account.field) : undefined
          return <div className="kv" key={index}><span>{nameOf(platforms, account.platform)}</span>
            <code>{account.value}</code><small className="muted" title={account.field}>{label ? phrasing(...label) : account.field ?? ""}</small></div>
        })}
      </Panel>}
      {c.kind === "person" && <StylePanel candidate={c} overall={view.session.user_style} />}
    </div>
  </article>
}

function StylePanel({ candidate, overall }: { candidate: SetupCandidate; overall?: SetupView["session"]["user_style"] }) {
  const { phrasing } = useStrings()
  const queryClient = useQueryClient()
  const contact = candidate.contact_id ?? ""
  const [text, setText] = useState("")
  const style = useQuery({ queryKey: ["style", contact], queryFn: ({ signal }) => api<StyleView>(`style?${new URLSearchParams({ contact })}`, signal) })
  const add = useMutation({
    mutationFn: () => api("style/examples", undefined, { text: text.trim(), contact }),
    onSuccess: () => { setText(""); void queryClient.invalidateQueries({ queryKey: ["style"] }) },
  })
  const remove = useMutation({
    mutationFn: (id: string) => api(`style/examples/${encodeURIComponent(id)}`, undefined, undefined, "DELETE"),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["style"] }),
  })
  const examples = style.data?.examples ?? []
  return <Panel title={phrasing("How you write", "说话习惯")}>
    {candidate.user_style ? <>
      <div className="plain-row muted">{phrasing(`To ${candidate.name}`, `对${candidate.name}`)}</div>
      <StyleRows style={candidate.user_style} />
    </> : null}
    {overall && <>
      <div className="plain-row muted">{phrasing("Overall", "整体")}</div>
      <StyleRows style={overall} />
    </>}
    {!candidate.user_style && !overall && <p className="plain-row muted">{phrasing("The agent did not record how you write.", "agent 没有记录你的说话习惯。")}</p>}
    <div className="plain-row">
      <div className="muted mb-1">{phrasing("Examples that sound like you", "像你的例句")}</div>
      <ul className="voice-examples">{examples.map((example) => <li key={example.id} className="example-row">
        <blockquote>{example.text}</blockquote>
        <small className="muted">{example.contact ? phrasing(`to ${candidate.name}`, `对${candidate.name}`) : phrasing("overall", "整体")}</small>
        <Button className="icon-button" aria-label={phrasing(`Remove “${example.text}”`, `删除「${example.text}」`)} disabled={remove.isPending} onClick={() => remove.mutate(example.id)}><X size={14} /></Button>
      </li>)}</ul>
      {contact ? <form className="example-form" onSubmit={(event) => { event.preventDefault(); if (text.trim()) add.mutate() }}>
        <input aria-label={phrasing("Add an example", "添加例句")} placeholder={phrasing(`A sentence you'd write to ${candidate.name}`, `一句你会发给${candidate.name}的话`)}
          value={text} maxLength={50} onChange={(event) => setText(event.target.value)} />
        <Button type="submit" disabled={!text.trim() || add.isPending}><Plus size={14} />{phrasing("Add", "添加")}</Button>
      </form> : <p className="muted">{phrasing("Examples can be added once this person is in your contacts.", "这个人写进通讯录后才能添加例句。")}</p>}
      {(add.error || remove.error) && <ErrorNotice error={add.error ?? remove.error} />}
    </div>
  </Panel>
}
