import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ArrowLeft, ArrowRight } from "lucide-react"
import { api, type AboutResult } from "../api"
import { useStrings } from "../strings"
import { DirectoryLink, ErrorNotice } from "./common"
import { Button } from "./ui"

export function AboutSearch({ onBack, onContact, onGroup }: {
  onBack: () => void; onContact: (id: string) => void; onGroup: (id: string) => void
}) {
  const { t } = useStrings()
  const [input, setInput] = useState("")
  const [about, setAbout] = useState("")
  const result = useQuery({
    queryKey: ["find", about],
    queryFn: ({ signal }) => api<AboutResult>(`find?${new URLSearchParams({ about })}`, signal),
    enabled: !!about,
    gcTime: 0,
  })
  const data = result.data
  return <div className="about-search">
    <div className="about-header">
      <Button className="icon-button" onClick={onBack} aria-label={t("findBack")}><ArrowLeft size={16} /></Button>
      <h2>{t("findAbout")}</h2>
    </div>
    <form onSubmit={(event) => { event.preventDefault(); setAbout(input.trim()) }}>
      <input autoFocus aria-label={t("findPlaceholder")} placeholder={t("findPlaceholder")} value={input} onChange={(event) => setInput(event.target.value)} />
      <Button type="submit" className="primary" disabled={!input.trim()}>{t("findSubmit")}<ArrowRight size={14} /></Button>
    </form>
    <div className="about-results">
      {result.isFetching && <p className="muted" role="status">{t("loading")}</p>}
      {result.error && <ErrorNotice error={result.error} />}
      {data && <>
        {data.candidates.length > 0 && <section aria-label={t("findResults")}>
          <h3>{t("findResults")}</h3>
          <ol>{data.candidates.map((candidate) => <li className="about-result" key={candidate.id}>
            <header><DirectoryLink kind="contacts" id={candidate.id} onSelect={onContact}>{candidate.name}</DirectoryLink>
              <span className="chip">{t("score")} {candidate.score}</span>
            </header>
            <ul className="about-reasons">{candidate.reasons.map((reason, index) => <li key={index}>{reason}</li>)}</ul>
            {candidate.fallback?.map((fallback) => <p className="about-fallback" key={fallback.contact} title={fallback.why}>
              <span className="muted">{t("fallback")} · </span>
              <DirectoryLink kind="contacts" id={fallback.contact} onSelect={onContact}>{fallback.name}</DirectoryLink>
            </p>)}
          </li>)}</ol>
        </section>}
        {data.groups.length > 0 && <section aria-label={t("findGroups")}>
          <h3>{t("findGroups")}</h3>
          <ul>{data.groups.map((group) => <li className="about-result" key={group.id}>
            <header><DirectoryLink kind="groups" id={group.id} onSelect={onGroup}>{group.name}</DirectoryLink>
              <span className="muted">{t(group.kind)}</span>
            </header>
            <p className="about-fallback muted">{t("matched")} · {group.term}</p>
            <ul className="about-reasons">{group.chats.filter((chat) => chat.id !== group.id).map((chat) => <li key={chat.id}>
              <DirectoryLink kind="groups" id={chat.id} onSelect={onGroup}>{chat.name}</DirectoryLink>
            </li>)}</ul>
          </li>)}</ul>
        </section>}
        {!data.candidates.length && !data.groups.length && <p className="muted about-suggestion" role="status">{t("noFindResults")}</p>}
      </>}
    </div>
  </div>
}
