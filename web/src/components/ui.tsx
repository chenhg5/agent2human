import { useState, type ComponentPropsWithRef, type ReactNode } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import * as Popover from "@radix-ui/react-popover"
import * as Select from "@radix-ui/react-select"
import { Command } from "cmdk"
import { Check, ChevronDown, ChevronRight, ChevronUp, Search, X } from "lucide-react"
import { useStrings } from "../strings"
import type { Strength } from "../api"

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

export function Badge({ strength }: { strength: Strength }) {
  const { t } = useStrings()
  return <span className={`badge ${strength}`}>{t(strength)}</span>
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

export function CommandDialog({ open, onOpenChange, onCloseAutoFocus, children, content }: {
  open: boolean; onOpenChange: (open: boolean) => void; onCloseAutoFocus: () => void; children: ReactNode; content?: ReactNode
}) {
  const { t } = useStrings()
  return <Dialog.Root open={open} onOpenChange={onOpenChange}>
    <Dialog.Portal>
      <Dialog.Overlay className="overlay" />
      <Dialog.Content className="command-dialog" onCloseAutoFocus={(event) => {
        // A keyboard shortcut can open this dialog without a Radix trigger.
        event.preventDefault()
        onCloseAutoFocus()
      }}>
        <Dialog.Title className="sr-only">{t(content ? "findAbout" : "search")}</Dialog.Title>
        <Dialog.Description className="sr-only">{t("actions")}</Dialog.Description>
        {content ?? <Command loop>
          <div className="command-input-row">
            <Command.Input aria-label={t("search")} placeholder={t("search")} autoFocus />
            <Dialog.Close asChild><Button className="icon-button" aria-label={t("close")}><X size={16} /></Button></Dialog.Close>
          </div>
          <Command.List className="command-list"><Command.Empty>{t("noMatches")}</Command.Empty>{children}</Command.List>
        </Command>}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}

type PickerChoice = { id: string; label: string; detail?: string; keywords?: string[]; checked: boolean }

export function MultiplePicker({ label, trigger, groups, onToggle }: {
  label: string; trigger: ReactNode; groups: { label: string; choices: PickerChoice[] }[]; onToggle: (id: string) => void
}) {
  const { t } = useStrings()
  return <Popover.Root>
    <Popover.Trigger asChild><Button className="recipient-field">{trigger}</Button></Popover.Trigger>
    <Popover.Portal>
      <Popover.Content aria-label={label} className="picker" sideOffset={6} align="start">
        <Command loop label={label}>
          <Command.Input placeholder={t("findContact")} aria-label={t("findContact")} />
          <Command.List className="command-list">
            <Command.Empty>{t("noContacts")}</Command.Empty>
            {groups.filter(({ choices }) => choices.length).map(({ label, choices }) => <Command.Group key={label} heading={label}>
              {choices.map((choice) => <Command.Item key={choice.id} value={choice.id}
                keywords={[choice.label, choice.detail ?? "", ...(choice.keywords ?? [])]} onSelect={() => onToggle(choice.id)}>
                <span className="picker-indicator" aria-hidden="true">{choice.checked && <Check size={13} />}</span>
                <span>{choice.label}</span>
                <span className="muted ml-auto">{choice.detail}{choice.checked && <span className="sr-only"> · {t("selected")}</span>}</span>
              </Command.Item>)}
            </Command.Group>)}
          </Command.List>
        </Command>
      </Popover.Content>
    </Popover.Portal>
  </Popover.Root>
}


export function ContextSelect({ label, empty, value, choices, onChange }: {
  label: string; empty: string; value: string; choices: { id: string; name: string }[]; onChange: (value: string) => void
}) {
  const items = [{ id: "", name: empty }, ...choices]
  const selected = items.find((item) => item.id === value) ?? items[0]
  return <Select.Root value={`item:${selected.id}`} onValueChange={(next) => onChange(next.slice("item:".length))}>
    <Select.Trigger asChild>
      <Button className="context-select" aria-label={`${label} ${selected.name}`}>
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
