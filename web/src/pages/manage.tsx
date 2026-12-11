// The dialog frame shared by the pages.
import type { ReactNode } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import { X } from "lucide-react"
import { useStrings } from "../strings"
import { Button } from "../components/ui"

export function Modal({ open, onOpenChange, title, children, footer, className = "" }: { open: boolean; onOpenChange: (o: boolean) => void; title: string; children: ReactNode; footer: ReactNode; className?: string }) {
  const { t } = useStrings()
  return <Dialog.Root open={open} onOpenChange={onOpenChange}>
    <Dialog.Portal>
      <Dialog.Overlay className="overlay" />
      <Dialog.Content className={`proto-dialog ${className}`} aria-describedby={undefined}>
        <header><Dialog.Title>{title}</Dialog.Title><Dialog.Close asChild><Button className="icon-button" aria-label={t("close")}><X size={16} /></Button></Dialog.Close></header>
        <div className="proto-dialog-body">{children}</div>
        <footer>{footer}</footer>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}
