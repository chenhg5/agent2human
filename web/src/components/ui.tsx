import { useState, type ComponentPropsWithRef, type ReactNode } from "react"
import * as Select from "@radix-ui/react-select"
import { Check, ChevronDown, ChevronRight, ChevronUp, Search, X } from "lucide-react"
import { useStrings } from "../strings"

// shadcn-style primitives keep the local tokens and Radix behavior together.
export function Button({ className = "", type = "button", ...props }: ComponentPropsWithRef<"button">) {
  return <button type={type} className={`btn ${className}`} {...props} />
}

export function SearchField({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) {
  return <label className="search-field">
    <Search size={15} aria-hidden="true" />
    <span className="sr-only">{label}</span>
    <input placeholder={label} value={value} onChange={(event) => onChange(event.target.value)} />
  </label>
}

export function Panel({ title, children, className = "" }: { title: ReactNode; children: ReactNode; className?: string }) {
  return <section className={`panel ${className}`}><h3>{title}</h3>{children}</section>
}


/** A person's picture when a2h has one (src), else their initial. */
export function Avatar({ name, large = false, src }: { name: string; large?: boolean; src?: string }) {
  const [failed, setFailed] = useState<string>()
  const image = src && failed !== src
  return <span aria-hidden="true" className={`${large ? "avatar big" : "avatar"}${image ? " has-image" : ""}`}>
    {image ? <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} /> : Array.from(name.trim())[0]?.toUpperCase()}
  </span>
}

// Bumped after an upload so the same address loads the new picture.
const avatarVersions = new Map<string, number>()
export const bumpAvatar = (id: string) => avatarVersions.set(id, (avatarVersions.get(id) ?? 0) + 1)
export const avatarURL = (id: string, has?: boolean) =>
  has ? `/api/contacts/${encodeURIComponent(id)}/avatar${avatarVersions.has(id) ? `?v=${avatarVersions.get(id)}` : ""}` : undefined

/** Marks a value setup guessed and the user has not confirmed; the evidence is in the tooltip. */
export function GuessMark({ evidence }: { evidence?: string[] }) {
  const { phrasing } = useStrings()
  const why = evidence?.length ? `${phrasing("Why: ", "依据：")}${evidence.join(phrasing("; ", "；"))}` : undefined
  return <span className="guess-mark" title={why} tabIndex={why ? 0 : undefined}
    aria-label={why ? `${phrasing("Guessed", "推测")}. ${why}` : undefined}>{phrasing("Guessed", "推测")}</span>
}

export function Fold({ title, children, className = "" }: { title: ReactNode; children: ReactNode; className?: string }) {
  return <details className={`fold ${className}`}><summary>{title}<ChevronRight className="fold-arrow" size={15} /></summary><div className="fold-body">{children}</div></details>
}





export function ContextSelect({ label, empty, value, choices, onChange, compact = false }: {
  label: string; empty: string; value: string; choices: { id: string; name: string }[]; onChange: (value: string) => void
  /** Show only the label while nothing is chosen, and only the choice once one is. */
  compact?: boolean
}) {
  const items = [{ id: "", name: empty }, ...choices]
  const selected = items.find((item) => item.id === value) ?? items[0]
  return <Select.Root value={`item:${selected.id}`} onValueChange={(next) => onChange(next.slice("item:".length))}>
    <Select.Trigger asChild>
      <Button className={compact ? "context-select compact" : "context-select"} data-empty={compact && !selected.id ? "" : undefined} aria-label={`${label} ${selected.name}`}>
        <span className="muted">{label}</span><Select.Value />
        <Select.Icon asChild><ChevronDown size={14} /></Select.Icon>
      </Button>
    </Select.Trigger>
    <Select.Portal>
      <Select.Content className="picker select-menu" position="popper" sideOffset={6} align="start" collisionPadding={8}>
        <Select.ScrollUpButton className="select-scroll"><ChevronUp size={14} /></Select.ScrollUpButton>
        <Select.Viewport className="select-options">
          {items.map((item) => <Select.Item key={item.id} className="select-option" value={`item:${item.id}`}>
            <Select.ItemText>{item.name}</Select.ItemText>
            <Select.ItemIndicator><Check size={14} /></Select.ItemIndicator>
          </Select.Item>)}
        </Select.Viewport>
        <Select.ScrollDownButton className="select-scroll"><ChevronDown size={14} /></Select.ScrollDownButton>
      </Select.Content>
    </Select.Portal>
  </Select.Root>
}

/** Choose a level on a scale: segments fill up to the choice, its name beside them.
 * Arrow keys move; an optional "unset" choice falls back to what applies anyway. */
export function LevelPicker({ label, levels, value, onChange, unset, implied }: {
  label: string; levels: { id: string; name: string }[]; value: string; onChange: (id: string) => void
  /** e.g. "From the role": shown first, chosen by the empty value */
  unset?: string
  /** the level that applies while unset, drawn faintly */
  implied?: string
}) {
  const [hover, setHover] = useState<number>()
  const at = levels.findIndex((l) => l.id === value)
  const shown = hover ?? at
  const faint = at < 0 && hover === undefined ? levels.findIndex((l) => l.id === implied) : -1
  const move = (delta: number) => {
    const next = Math.min(levels.length - 1, Math.max(unset ? -1 : 0, at + delta))
    onChange(next < 0 ? "" : levels[next].id)
  }
  return <div className="level-picker" role="radiogroup" aria-label={label}
    onKeyDown={(e) => { if (e.key === "ArrowRight" || e.key === "ArrowUp") { e.preventDefault(); move(1) } else if (e.key === "ArrowLeft" || e.key === "ArrowDown") { e.preventDefault(); move(-1) } }}>
    {unset && <button type="button" role="radio" aria-checked={at < 0} tabIndex={at < 0 ? 0 : -1} className="level-unset" onClick={() => onChange("")}>{unset}</button>}
    <span className="level-track" onMouseLeave={() => setHover(undefined)}>
      {levels.map((l, i) => <button type="button" role="radio" key={l.id} aria-checked={i === at} aria-label={l.name} title={l.name} tabIndex={i === at || (at < 0 && !unset && i === 0) ? 0 : -1}
        className={`level-step ${shown >= 0 && i <= shown ? "on" : i <= faint ? "implied" : ""}`} onMouseEnter={() => setHover(i)} onFocus={() => setHover(undefined)} onClick={() => onChange(l.id)} />)}
    </span>
    <span className="level-name" aria-hidden="true">{shown >= 0 ? levels[shown].name : faint >= 0 ? `${unset} · ${levels[faint].name}` : unset ?? ""}</span>
  </div>
}
