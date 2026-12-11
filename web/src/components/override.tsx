// A signature the user asked for one message only (docs/api.md, identity_override):
// which way it went, how it is normally signed, and where the user asked for it.
import { PenLine } from "lucide-react"
import { useStrings } from "../strings"
import type { IdentityOverride } from "../api"

const modeWords: Record<string, [string, string]> = {
  agent: ["signed by the agent", "由 agent 署名"], as_user: ["in your voice", "用你的口吻"], as_user_direct: ["in your voice, without review", "用你的口吻、不用审核"],
}
export const modeWord = (phrasing: (en: string, zh: string) => string, mode: string) => phrasing(...(modeWords[mode] ?? [mode, mode]))

/** "This one was switched to your voice (normally signed by the agent)", then the words or "you picked it on the web". */
export function OverrideNote({ override, compact = false }: { override?: IdentityOverride; compact?: boolean }) {
  const { phrasing } = useStrings()
  if (!override) return null
  const line = phrasing(`This one was switched to ${modeWord(phrasing, override.mode)} (normally ${modeWord(phrasing, override.configured)})`,
    `这条临时改成${modeWord(phrasing, override.mode)}（原本${modeWord(phrasing, override.configured)}）`)
  if (compact) return <span className="override-chip" title={line}><PenLine size={11} aria-hidden="true" />{phrasing("signature changed for this one", "这条临时改了署名")}</span>
  return <span className="override-note"><PenLine size={13} aria-hidden="true" /><span>{line}
    <small>{override.via === "web" ? phrasing(" · you picked it on the web", " · 你在网页上选的")
      : override.said ? phrasing(` · you said: “${override.said}”`, ` · 你说：『${override.said}』`)
      : override.via === "chat" ? phrasing(" · asked in a conversation", " · 在对话里要求的") : phrasing(" · asked from the command line", " · 用命令行要求的")}</small></span></span>
}
