// ⌘K: find a person, a chat, a tag or a rule and jump to it.
import { useEffect, useMemo, useRef, useState } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import { BookText, Hash, Search, Tag as TagIcon, User } from "lucide-react"
import { useStrings } from "../strings"
import { useAllRules, useContacts, useGroups, useTags } from "./live"

type Hit = { id: string; kind: "person" | "chat" | "tag" | "rule"; label: string; detail?: string; hash: string }

export function SearchDialog({ open, onOpenChange, go }: { open: boolean; onOpenChange: (open: boolean) => void; go: (hash: string) => void }) {
  const { phrasing } = useStrings()
  const contacts = useContacts(), groups = useGroups(), tags = useTags(), rules = useAllRules()
  const [query, setQuery] = useState("")
  const [active, setActive] = useState(0)
  const list = useRef<HTMLUListElement>(null)
  const hits = useMemo<Hit[]>(() => {
    const q = query.trim().toLowerCase()
    const match = (...texts: (string | undefined)[]) => !q || texts.some((t) => t?.toLowerCase().includes(q))
    return [
      ...(contacts.data ?? []).filter((c) => match(c.name, c.title, c.org, ...c.aliases, ...c.tags, ...c.responsibilities))
        .map((c) => ({ id: `p:${c.id}`, kind: "person" as const, label: c.name, detail: [c.title, c.org].filter(Boolean).join(" · "), hash: `people/${c.id}` })),
      ...(groups.data ?? []).filter((g) => match(g.name, g.purpose, ...g.aliases))
        .map((g) => ({ id: `g:${g.id}`, kind: "chat" as const, label: g.name, detail: g.purpose, hash: `people/${g.id}` })),
      ...(tags.data ?? []).filter((t) => match(t.name)).map((t) => ({ id: `t:${t.name}`, kind: "tag" as const, label: t.name,
        detail: phrasing(`${t.members} people`, `${t.members} 人`), hash: `rules/tag:${t.name}` })),
      ...(q ? (rules.data ?? []).filter((r) => match(r.text, r.why)) : []).map((r) => ({ id: `r:${r.id}`, kind: "rule" as const, label: r.text,
        detail: r.source.name, hash: `rules/${r.builtin ? "global" : r.scope}` })),
    ].slice(0, 40)
  }, [query, contacts.data, groups.data, tags.data, rules.data, phrasing])
  useEffect(() => { setActive(0) }, [query])
  useEffect(() => { if (!open) setQuery("") }, [open])
  useEffect(() => { list.current?.querySelector(`[data-index="${active}"]`)?.scrollIntoView({ block: "nearest" }) }, [active])
  const choose = (hit?: Hit) => { if (!hit) return; onOpenChange(false); go(hit.hash) }
  const icons = { person: <User size={14} />, chat: <Hash size={14} />, tag: <TagIcon size={14} />, rule: <BookText size={14} /> }
  const kinds = { person: phrasing("Person", "人"), chat: phrasing("Chat", "群"), tag: phrasing("Tag", "标签"), rule: phrasing("Rule", "规矩") }
  return <Dialog.Root open={open} onOpenChange={onOpenChange}>
    <Dialog.Portal>
      <Dialog.Overlay className="overlay" />
      <Dialog.Content className="command-dialog" aria-describedby={undefined}>
        <Dialog.Title className="sr-only">{phrasing("Search", "搜索")}</Dialog.Title>
        <div className="command-input-row"><Search size={16} className="muted" />
          <input autoFocus role="combobox" aria-expanded="true" aria-controls="search-results" aria-activedescendant={hits[active] ? `hit-${active}` : undefined}
            aria-label={phrasing("Search people, chats, tags and rules", "搜索人、群、标签和规矩")} placeholder={phrasing("Search people, chats, tags and rules", "搜索人、群、标签和规矩")}
            value={query} onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown") { e.preventDefault(); setActive((i) => Math.min(i + 1, hits.length - 1)) }
              else if (e.key === "ArrowUp") { e.preventDefault(); setActive((i) => Math.max(i - 1, 0)) }
              else if (e.key === "Enter") { e.preventDefault(); choose(hits[active]) }
            }} /></div>
        <ul className="command-list" id="search-results" role="listbox" ref={list} aria-label={phrasing("Results", "结果")}>
          {hits.map((hit, i) => <li key={hit.id} id={`hit-${i}`} data-index={i} role="option" aria-selected={i === active} className="search-hit"
            onMouseMove={() => setActive(i)} onClick={() => choose(hit)}>
            {icons[hit.kind]}<span className="search-label">{hit.label}</span>{hit.detail && <small className="muted">{hit.detail}</small>}<small className="search-kind">{kinds[hit.kind]}</small>
          </li>)}
        </ul>
        {!hits.length && <p className="search-empty muted" role="status">{phrasing("Nothing found", "没有找到")}</p>}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}
