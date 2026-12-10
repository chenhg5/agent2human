import type { UserStyle, Voice } from "../api"
import { useStrings, type Strings } from "../strings"
import { type Catalog, nameOf } from "./common"

type Phrasing = Strings["phrasing"]
type StyleFields = Pick<UserStyle, "avg_chars" | "p90_chars" | "punctuation" | "emoji" | "emoji_common" | "openings" | "closings" | "phrases" | "address">

const punctuation: Record<string, [string, string]> = {
  none: ["hardly any punctuation", "几乎不用标点"], light: ["light punctuation", "标点用得少"], standard: ["full punctuation", "标点完整"],
}
const emoji: Record<string, [string, string]> = {
  never: ["almost never uses emoji", "几乎不用表情"], sometimes: ["sometimes uses emoji", "偶尔用表情"], often: ["often uses emoji", "常用表情"],
}

const list = (items: string[] | undefined, phrasing: Phrasing) => (items ?? []).map((item) => phrasing(`“${item}”`, `「${item}」`)).join(phrasing(", ", "、"))

/** Describes style statistics in plain words, e.g. "average 22 characters, almost never uses emoji". */
export function styleSummary(style: StyleFields, phrasing: Phrasing) {
  const parts = [
    style.avg_chars ? phrasing(`average ${style.avg_chars} characters`, `平均 ${style.avg_chars} 字`) : "",
    style.p90_chars ? phrasing(`rarely over ${style.p90_chars}`, `很少超过 ${style.p90_chars} 字`) : "",
    style.punctuation && punctuation[style.punctuation] ? phrasing(...punctuation[style.punctuation]) : "",
    style.emoji && emoji[style.emoji] ? phrasing(...emoji[style.emoji]) + (style.emoji !== "never" && style.emoji_common?.length ? ` ${style.emoji_common.join(" ")}` : "") : "",
  ].filter(Boolean)
  return parts.join(phrasing(", ", "，"))
}

/** The style rows a person reads: summary, address, openings, closings, phrases. */
export function StyleRows({ style, sources, data }: { style: StyleFields; sources?: Record<string, string>; data?: Catalog }) {
  const { phrasing } = useStrings()
  const source = (field: string) => {
    const from = sources?.[field]
    if (!from) return null
    const label = from === "overall" ? phrasing("overall", "整体") : from.startsWith("contact:")
      ? phrasing(`to ${data ? nameOf(data.contacts, from.slice(8)) : from.slice(8)}`, `对${data ? nameOf(data.contacts, from.slice(8)) : from.slice(8)}`) : from
    return <small className="source" title={from}>{label}</small>
  }
  const rows: [string, string, string][] = [
    ["length", phrasing("Habits", "习惯"), styleSummary(style, phrasing)],
    ["address", phrasing("Calls them", "称呼"), style.address ? phrasing(`“${style.address}”`, `「${style.address}」`) : ""],
    ["openings", phrasing("Opens with", "开头"), list(style.openings, phrasing)],
    ["closings", phrasing("Signs off with", "结尾"), list(style.closings, phrasing)],
    ["phrases", phrasing("Catchphrases", "口头禅"), list(style.phrases, phrasing)],
  ]
  return <>{rows.filter(([, , value]) => value).map(([field, label, value]) => <div className="kv" key={field}>
    <span>{label}</span><div>{value}</div>{source(field)}
  </div>)}</>
}

export function VoicePanel({ voice, data }: { voice: Voice; data: Catalog }) {
  const { phrasing } = useStrings()
  const exampleSource = (from: string) => from === "overall" ? phrasing("overall", "整体")
    : from.startsWith("contact:") ? phrasing(`to ${nameOf(data.contacts, from.slice(8))}`, `对${nameOf(data.contacts, from.slice(8))}`) : from
  return <section className="panel voice-panel" aria-labelledby="voice-heading">
    <h3 id="voice-heading">{phrasing("Your voice", "你的说话习惯")}<span className="chip ghost-chip ml-auto">{phrasing("Ghostwritten", "代笔")}</span></h3>
    <p className="plain-row voice-advice">{voice.advice}</p>
    <StyleRows style={voice} sources={voice.sources} data={data} />
    {voice.examples.length > 0 && <div className="plain-row">
      <div className="muted mb-1">{phrasing("Examples you picked", "你挑的例句")}</div>
      <div className="voice-examples">{voice.examples.map((example, index) => <blockquote key={index}>
        {example.text} <small className="source" title={example.source}>{exampleSource(example.source)}</small>
      </blockquote>)}</div>
    </div>}
  </section>
}
