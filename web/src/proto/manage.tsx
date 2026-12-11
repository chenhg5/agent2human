// Shared pieces of the v0.5 prototype: the dialog frame and rule kind names.
import type { ReactNode } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import { X } from "lucide-react"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import type * as mock from "./data"

export const kindNames: Record<mock.Kind, [string, string]> = {
  must: ["Must", "一定要"], better: ["Better to", "最好"], avoid: ["Try not to", "尽量别"], no_topic: ["Don't bring up", "不能谈"], approve: ["You check it first", "要你先过目"],
}
export function Modal({ open, onOpenChange, title, children, footer }: { open: boolean; onOpenChange: (o: boolean) => void; title: string; children: ReactNode; footer: ReactNode }) {
  const { t } = useStrings()
  return <Dialog.Root open={open} onOpenChange={onOpenChange}>
    <Dialog.Portal>
      <Dialog.Overlay className="overlay" />
      <Dialog.Content className="proto-dialog" aria-describedby={undefined}>
        <header><Dialog.Title>{title}</Dialog.Title><Dialog.Close asChild><Button className="icon-button" aria-label={t("close")}><X size={16} /></Button></Dialog.Close></header>
        <div className="proto-dialog-body">{children}</div>
        <footer>{footer}</footer>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}
