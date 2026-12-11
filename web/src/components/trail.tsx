// The decision trail (docs/api.md): where the user decided (web, chat, command
// line) and, when it was in a conversation, their own words. A trail, not proof.
import { useState } from "react"
import { MessageCircle, Monitor, SquareTerminal } from "lucide-react"
import { useStrings } from "../strings"

const vias: Record<string, { icon: typeof Monitor; label: [string, string] }> = {
  web: { icon: Monitor, label: ["On the web", "在网页上"] },
  chat: { icon: MessageCircle, label: ["In a conversation", "在对话里"] },
  cli: { icon: SquareTerminal, label: ["From the command line", "用命令行"] },
}

/** Where a decision was made, as a small chip; nothing when unknown (older records). */
export function ViaChip({ via }: { via?: string }) {
  const { phrasing } = useStrings()
  const v = via ? vias[via] : undefined
  if (!v) return null
  const Icon = v.icon
  return <span className={`via-chip ${via}`}><Icon size={12} aria-hidden="true" />{phrasing(...v.label)}</span>
}

/** The user's own words, quoted; long ones fold to three lines. */
export function SaidQuote({ said }: { said?: string }) {
  const { phrasing } = useStrings()
  const [open, setOpen] = useState(false)
  if (!said) return null
  const long = Array.from(said).length > 120
  return <figure className={`said-quote ${long && !open ? "folded" : ""}`}>
    <blockquote>{said}</blockquote>
    <figcaption>{phrasing("In their own words", "原话")}{long && <> · <button type="button" className="link-button" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? phrasing("Show less", "收起") : phrasing("Show all", "展开全文")}</button></>}</figcaption>
  </figure>
}

/** Both together, for a decided item. */
export function DecisionTrail({ via, said }: { via?: string; said?: string }) {
  if (!via && !said) return null
  return <div className="decision-trail"><ViaChip via={via} /><SaidQuote said={said} /></div>
}
