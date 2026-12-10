import type { ButtonHTMLAttributes, ReactNode } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import * as Popover from "@radix-ui/react-popover"
import { Command } from "cmdk"
import { Check, ChevronRight, X } from "lucide-react"
import { t } from "../strings"
import type { Strength } from "../api"

// shadcn-style primitives keep the local tokens and Radix behavior together.
export function Button({ className = "", type = "button", ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return <button type={type} className={`btn ${className}`} {...props} />
}

export function Panel({ title, children, className = "" }: { title: ReactNode; children: ReactNode; className?: string }) {
  return <section className={`panel ${className}`}><h3>{title}</h3>{children}</section>
}

export function Badge({ strength }: { strength: Strength }) {
  return <span className={`badge ${strength}`}>{t(strength)}</span>
}

export function Avatar({ name, large = false }: { name: string; large?: boolean }) {
  return <span aria-hidden="true" className={large ? "avatar big" : "avatar"}>{Array.from(name.trim())[0]?.toUpperCase()}</span>
}

export function Fold({ title, children, className = "" }: { title: ReactNode; children: ReactNode; className?: string }) {
  return <details className={`fold ${className}`}><summary>{title}<ChevronRight className="fold-arrow" size={15} /></summary><div className="fold-body">{children}</div></details>
}

export function CommandDialog({ open, onOpenChange, children }: { open: boolean; onOpenChange: (open: boolean) => void; children: ReactNode }) {
  return <Dialog.Root open={open} onOpenChange={onOpenChange}>
    <Dialog.Portal>
      <Dialog.Overlay className="overlay" />
      <Dialog.Content className="command-dialog" onCloseAutoFocus={(event) => {
        // A keyboard shortcut can open this dialog without a Radix trigger.
        event.preventDefault()
        document.querySelector<HTMLButtonElement>("#command-trigger")?.focus()
      }}>
        <Dialog.Title className="sr-only">{t("search")}</Dialog.Title>
        <Dialog.Description className="sr-only">{t("actions")}</Dialog.Description>
        <Command loop>
          <div className="command-input-row">
            <Command.Input aria-label={t("search")} placeholder={t("search")} autoFocus />
            <Dialog.Close asChild><Button className="icon-button" aria-label={t("close")}><X size={16} /></Button></Dialog.Close>
          </div>
          <Command.List className="command-list"><Command.Empty>{t("noMatches")}</Command.Empty>{children}</Command.List>
        </Command>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}

export function MultiplePicker({ label, trigger, choices, onToggle }: {
  label: string; trigger: ReactNode; choices: { id: string; label: string; detail?: string; checked: boolean }[]; onToggle: (id: string) => void
}) {
  return <Popover.Root>
    <Popover.Trigger asChild><Button className="recipient-field">{trigger}</Button></Popover.Trigger>
    <Popover.Portal>
      <Popover.Content aria-label={label} className="picker" sideOffset={6} align="start">
        <Command loop label={label}>
          <Command.Input placeholder={t("findContact")} aria-label={t("findContact")} />
          <Command.List className="command-list">
            <Command.Empty>{t("noContacts")}</Command.Empty>
            {choices.map((choice) => <Command.Item key={choice.id} value={choice.id} keywords={[choice.label, choice.detail ?? ""]} onSelect={() => onToggle(choice.id)}>
              <span className="picker-indicator" aria-hidden="true">{choice.checked && <Check size={13} />}</span>
              <span>{choice.label}</span><span className="muted ml-auto">{choice.detail}{choice.checked && <span className="sr-only"> · {t("selected")}</span>}</span>
            </Command.Item>)}
          </Command.List>
        </Command>
      </Popover.Content>
    </Popover.Portal>
  </Popover.Root>
}
