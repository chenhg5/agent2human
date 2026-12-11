// Platforms are open (docs/api.md): any name works, nothing is preset or configured.
// A platform's rules are ordinary rules on platform:<name>. Here: how a name reads,
// a few common names to fill in, and the free-text field that takes any name.
import { useId } from "react"
import { useQuery } from "@tanstack/react-query"
import { api, type Platform } from "../api"
import { useStrings } from "../strings"
import type { RuleView } from "./live"

/** Common names offered as hints; clicking one only fills the field. */
export const SUGGESTED: { id: string; name: [string, string] }[] = [
  { id: "twitter", name: ["Twitter/X", "推特"] }, { id: "wechat_moments", name: ["WeChat Moments", "朋友圈"] },
  { id: "xiaohongshu", name: ["Xiaohongshu", "小红书"] }, { id: "wechat_official", name: ["WeChat official account", "公众号"] },
  { id: "wechat", name: ["WeChat", "微信"] }, { id: "lark", name: ["Lark", "飞书"] }, { id: "slack", name: ["Slack", "Slack"] },
]

/** Any name without spaces, colons or commas, at most 40 characters (the backend says the same with invalid_platform). */
export const platformProblem = (name: string): [string, string] | undefined => {
  const n = name.trim()
  if (!n) return undefined
  if (/[\s:,，：]/.test(n)) return ["No spaces, colons or commas in a platform name.", "平台名里不能有空格、冒号或逗号。"]
  if (Array.from(n).length > 40) return ["At most 40 characters.", "最长 40 个字。"]
  return undefined
}

/** A platform's display name: the known IMs and the common names in the interface language, anything else as written. */
export function usePlatformLabel() {
  const { phrasing, chinese } = useStrings()
  const lang = chinese ? "zh" : "en"
  const known = useQuery({ queryKey: [`platforms?lang=${lang}`], queryFn: ({ signal }) => api<Platform[]>(`platforms?lang=${lang}`, signal) })
  return (id?: string) => {
    if (!id) return ""
    const k = known.data?.find((p) => p.id === id)
    if (k) return k.name
    const s = SUGGESTED.find((p) => p.id === id)
    return s ? phrasing(...s.name) : id
  }
}

export const platformInitial = (label: string) => Array.from(label || "#")[0].toUpperCase()

/** The platforms in use: on public places, accounts, and rules hung on a platform. */
export function usedPlatforms(sources: { platform?: string; accounts?: { platform: string }[] }[], rules: RuleView[]) {
  const names = new Set<string>()
  for (const s of sources) {
    if (s.platform) names.add(s.platform)
    for (const a of s.accounts ?? []) if (a.platform) names.add(a.platform)
  }
  for (const r of rules) { const m = /^(?:platform|channel):(.+)$/.exec(r.scope); if (m) names.add(m[1]) }
  return [...names].sort()
}

/** A rule on this platform's layer (channel:<id> is read as the same scope). */
export const onPlatform = (r: { scope: string }, name: string) => r.scope === `platform:${name}` || r.scope === `channel:${name}`

/** Free text, with common names as hints that fill the field. */
export function PlatformInput({ value, onChange, label, autoFocus = false }: { value: string; onChange: (v: string) => void; label?: string; autoFocus?: boolean }) {
  const { phrasing } = useStrings()
  const problem = platformProblem(value)
  return <div className="edit-field"><span>{label ?? phrasing("Platform", "平台")}</span><span className="field-stack platform-field">
    <input className="mono-ish" aria-label={label ?? phrasing("Platform", "平台")} autoFocus={autoFocus} value={value} aria-invalid={!!problem}
      placeholder={phrasing("Any name, e.g. mastodon", "任意名字，比如 mastodon")} onChange={(e) => onChange(e.target.value.trim())} />
    <span className="platform-hints" role="group" aria-label={phrasing("Common names", "常见名字")}>
      {SUGGESTED.map((s) => <button type="button" key={s.id} className="chip" aria-pressed={value === s.id} onClick={() => onChange(s.id)}>{phrasing(...s.name)}</button>)}</span>
    {problem ? <small className="field-error" role="alert">{phrasing(...problem)}</small>
      : <small className="muted">{phrasing("Write any platform; the names above only fill it in.", "写什么平台都行；上面的名字点了只是帮你填上。")}</small>}
  </span></div>
}

/** A compact free-text platform field for account rows: any name, with known and common names offered. */
export function PlatformCombo({ value, onChange, label, known = [] }: { value: string; onChange: (v: string) => void; label: string; known?: { id: string; name: string }[] }) {
  const { phrasing } = useStrings()
  const list = useId()
  const options = [...known, ...SUGGESTED.filter((s) => !known.some((k) => k.id === s.id)).map((s) => ({ id: s.id, name: phrasing(...s.name) }))]
  const problem = platformProblem(value)
  return <span className="platform-combo">
    <input type="text" aria-label={label} list={list} value={value} placeholder={phrasing("Platform", "平台")} aria-invalid={!!problem}
      title={problem ? phrasing(...problem) : undefined} onChange={(e) => onChange(e.target.value.trim())} />
    <datalist id={list}>{options.map((o) => <option key={o.id} value={o.id} label={o.name} />)}</datalist>
  </span>
}
