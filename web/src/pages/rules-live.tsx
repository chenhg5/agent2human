// "Rules" on the real API (docs/api.md): a person's rules by source, rules by layer,
// the rule form with its impact preview, and tags.
import { useEffect, useRef, useState, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { api } from "../api"
import { ArrowUpRight, BadgeCheck, ChevronRight, Globe, Hash, HeartHandshake, Info, Languages, History, LayoutTemplate, Megaphone, MessageCircle, Package, Pencil, Plus, RotateCcw, SlidersHorizontal, Tag as TagIcon, Trash2, Users } from "lucide-react"
import { familiarityName, useStrings } from "../strings"
import { SplitView } from "../components/split"
import { onPlatform, PlatformInput, platformProblem, usedPlatforms, usePlatformLabel } from "./platforms"
import { NewPackDialog, PackDetail, useAudienceCount } from "./packs"
import { ChangeLog } from "./changes"
import { IconStar } from "../components/icons"
import { FormatDetail, isBuiltin, NewFormatDialog, useFormats, useScopeName } from "./formats"
import { Button, ContextSelect, Fold, LevelPicker, Panel, SearchField } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { Modal } from "./manage"
import { scopeRank, useAllRules, usePacks, type Pack, useContacts, useGroups, useMembers, usePersonRules, useRefresh, useRoles, useTags, write, type Kind, type RuleView, type Source } from "./live"

export const kindNames: Record<Kind, [string, string]> = {
  must: ["Must", "一定要"], should: ["Better to", "最好"], avoid: ["Try not to", "尽量别"], no_topic: ["Don't bring up", "不能谈"], approve: ["You check it first", "要你先过目"],
}
const kindClass: Record<Kind, string> = { must: "must", should: "better", avoid: "avoid", no_topic: "no_topic", approve: "approve" }
const layerNames: Record<string, [string, string]> = {
  global: ["Anywhere", "任何场合"], audience: ["Who it's for", "对象"], pack: ["Rule packs", "规矩包"], format: ["Message formats", "消息格式"], role: ["Role", "角色"], tag: ["Tag", "标签"], group: ["Chat", "群"], contact: ["Only for them", "只对 TA"],
  locale: ["Language", "语言"], familiarity: ["Familiarity", "熟悉程度"], attr: ["Attribute", "属性"],
  scenario: ["Removed scenario", "已去掉的场景"], channel: ["Platform", "平台"], platform: ["Platform", "平台"], public_place: ["Public places", "公开发布的地方"],
}
const audienceNames: Record<string, [string, string]> = { dm: ["Direct messages", "私聊"], group: ["Group chats", "群"], public: ["Public posts", "公开发布"] }
const mainLayers = ["global", "role", "tag", "group", "contact"]

/** Why an inherited rule is off for them: the exception that replaced it, or the layer that turned it off. */
function ExceptedBy({ rule, by }: { rule: RuleView; by?: Source }) {
  const { phrasing } = useStrings()
  const all = useAllRules()
  if (!by) return <small>{phrasing("Overridden", "被覆盖")}</small>
  const ex = rule.excepted_by?.find((e) => e.scope === by.scope)
  const exRule = ex && (all.data ?? []).find((r) => r.id === ex.rule_id)
  return exRule
    ? <a className="excepted-by" href={`#rules/${encodeURIComponent(by.scope)}/${encodeURIComponent(exRule.id)}`}>{phrasing(`Excepted by “${exRule.text}”`, `被『${exRule.text}』例外了`)}</a>
    : <a className="excepted-by" href={`#rules/${encodeURIComponent(by.scope)}`}>{phrasing(`Turned off by ${by.name}`, `被「${by.name}」关掉了`)}</a>
}

/** A rule that stands in for a wider one in its layer. */
function ExceptionTag({ of }: { of: string }) {
  const { phrasing } = useStrings()
  const all = useAllRules()
  const r = (all.data ?? []).find((x) => x.id === of)
  return <a className="chip when-tag exception-tag" href={r ? `#rules/${encodeURIComponent(r.scope)}/${encodeURIComponent(r.id)}` : undefined}>{phrasing("exception to: ", "例外：")}{r?.text ?? of}</a>
}

/** A rule that applies only when messages are sent as the user. */
function WhenTag({ when }: { when?: string }) {
  const { phrasing } = useStrings()
  return when === "as_user" ? <span className="chip when-tag">{phrasing("only when sending as you", "只在代你发时")}</span> : null
}

export function KindTag({ kind }: { kind: Kind }) {
  const { phrasing } = useStrings()
  return <span className={`rule-tag ${kindClass[kind]}`}>{phrasing(...kindNames[kind])}</span>
}

function SourceLabel({ source }: { source: Source }) {
  const { phrasing } = useStrings()
  const [en, zh] = layerNames[source.layer] ?? [source.layer, source.layer]
  const named = source.layer !== "global" && source.layer !== "contact"
  return <><span className={`source-kind ${source.layer === "contact" ? "person" : source.layer}`}>{phrasing(en, zh)}</span>{named && <b>{source.name}</b>}</>
}

// Shown elsewhere on the page (facts at the top) or only meaningful to the agent.
// shown elsewhere on the person page (facts: clearance, signing, format) or not a writing setting
const hiddenSettings = ["clearance", "language", "timing.timezone", "honorific", "format.template", "identity.mode"]

/** A person's whole rule set, grouped by where each rule comes from. */
export function AllRulesLive({ id, name }: { id: string; name: string }) {
  const { phrasing } = useStrings()
  const data = usePersonRules(id)
  const refresh = useRefresh()
  const [adding, setAdding] = useState<string>()
  const [editing, setEditing] = useState<RuleView>()
  const [confirming, setConfirming] = useState<{ rule: RuleView; warning: string }>()
  const [error, setError] = useState<unknown>()
  // The whole block folds; the choice is remembered on this browser for every person.
  const [open, setOpenState] = useState(() => { try { return localStorage.getItem("a2h-person-rules") !== "closed" } catch { return true } })
  const setOpen = (o: boolean) => { setOpenState(o); try { localStorage.setItem("a2h-person-rules", o ? "open" : "closed") } catch { /* private mode */ } }
  if (data.error) return <ErrorNotice error={data.error} />
  if (!data.data) return null
  const { rules, sources } = data.data
  const groupOf = (r: (typeof rules)[number]) => (r.only_in ?? r.rule.source).scope
  const scopes = [...sources.map((s) => s.source), ...rules.map((r) => r.only_in ?? r.rule.source)]
    .filter((s, i, all) => all.findIndex((x) => x.scope === s.scope) === i)
    .filter((s) => mainLayers.includes(s.layer) || rules.some((r) => groupOf(r) === s.scope))
    .sort((a, b) => layerOrder.indexOf(a.layer) - layerOrder.indexOf(b.layer))
  if (!scopes.some((s) => s.layer === "contact")) scopes.push({ layer: "contact", id, scope: `contact:${id}`, name })
  const offPath = (rule: RuleView) => `people/${encodeURIComponent(id)}/rules/${encodeURIComponent(rule.id)}/off`
  const toggle = async (rule: RuleView, on: boolean) => {
    setError(undefined)
    try {
      if (!on && strict.includes(rule.kind)) {
        // A must, no_topic or approve rule: say what turning it off means, and only then do it.
        const preview = await write<{ warning?: string }>(offPath(rule), "POST", undefined, true)
        setConfirming({ rule, warning: preview.warning ?? "" })
        return
      }
      await write(offPath(rule), on ? "DELETE" : "POST")
      await refresh()
    } catch (e) { setError(e) }
  }
  const turnOffConfirmed = async () => {
    if (!confirming) return
    try { await write(`${offPath(confirming.rule)}?confirm=1`, "POST"); await refresh(); setConfirming(undefined) } catch (e) { setError(e); setConfirming(undefined) }
  }
  const block = (source: Source) => {
    const list = rules.filter((r) => groupOf(r) === source.scope)
    const own = source.layer === "contact"
    return <div className="rule-source-group" key={source.scope}>
      <div className="rule-source-head">
        {own ? <span className="source-link static"><SourceLabel source={source} /></span>
          : <a className="source-link" href={`#rules/${encodeURIComponent(source.scope)}`} title={phrasing("Open where these rules are kept", "去这一层看和改")}><SourceLabel source={source} /><ArrowUpRight size={12} /></a>}
        {list[0]?.only_in && <small className="muted">{phrasing("only when writing in this chat", "只在这个群里说话时适用")}</small>}
        {list[0]?.via && <small className="muted">{phrasing(`switched on for ${list[0].via.name}`, `挂在「${list[0].via.name}」上`)}</small>}
        {derived.includes(source.layer) && <small className="muted">{phrasing("follows from their facts; change those with Edit", "跟着 TA 的资料带出来；改资料点「编辑」")}</small>}
        <Button className="subtle ml-auto" onClick={() => setAdding(source.scope)}><Plus size={13} />{phrasing("Add", "加一条")}</Button></div>
      {list.map(({ rule, status, by }) => {
        const text = <><KindTag kind={rule.kind} /><span className="rule-text">{rule.text}{rule.why && <small className="rule-why">{rule.why}</small>}<WhenTag when={rule.when} /></span></>
        return <div className={`rule-row ${status}`} key={rule.id}>
          {own ? <button type="button" className="rule-open" onClick={() => setEditing(rule)} aria-label={phrasing(`Edit: ${rule.text}`, `改：${rule.text}`)}>{text}<Pencil size={12} className="rule-open-icon" /></button>
            : <a className="rule-open" href={`#rules/${encodeURIComponent(source.scope)}/${encodeURIComponent(rule.id)}`} title={phrasing("Open where this rule is kept", "去改这条规矩")}>{text}<ArrowUpRight size={12} className="rule-open-icon" /></a>}
          {status === "overridden" && <ExceptedBy rule={rule} by={by} />}
          {status === "off" && <><small className="off-mark">{phrasing("Turned off for them", "对 TA 关掉了")}</small>
            <Button className="subtle" onClick={() => void toggle(rule, true)}><RotateCcw size={12} />{phrasing("Turn back on", "恢复")}</Button></>}
          {status === "active" && rule.can_turn_off && !own && <Button className="subtle rule-off" onClick={() => void toggle(rule, false)}>{phrasing("Turn off for them", "对 TA 关掉")}</Button>}
        </div>
      })}
      {!list.length && <p className="rule-row muted">{phrasing("Nothing here yet.", "还没有。")}</p>}
    </div>
  }
  return <>
    <section className={`panel all-rules ${open ? "" : "folded"}`} aria-labelledby="all-rules">
      <h3><button type="button" id="all-rules" className="fold-toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
        <ChevronRight size={14} className="fold-chevron" aria-hidden="true" />{phrasing(`Rules for ${name}`, `${name}的规矩`)}</button>
        <span className="muted">{open ? phrasing("by where they come from; click one to change it", "按来源；点一条去改")
          : phrasing(`${rules.filter((r) => r.status === "active").length} in effect, from ${scopes.length} places${rules.some((r) => r.status === "off") ? ` · ${rules.filter((r) => r.status === "off").length} turned off for them` : ""}`,
            `生效 ${rules.filter((r) => r.status === "active").length} 条，来自 ${scopes.length} 处${rules.some((r) => r.status === "off") ? ` · 对 TA 关掉 ${rules.filter((r) => r.status === "off").length} 条` : ""}`)}</span></h3>
      {open && scopes.map(block)}
      {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    </section>
    <HowToWrite id={id} name={name} knobs={data.data.knobs} />
    {adding && <RuleDialog scope={adding} onClose={() => setAdding(undefined)} />}
    {editing && <RuleDialog scope={editing.scope} rule={editing} onClose={() => setEditing(undefined)} />}
    {confirming && <Modal open onOpenChange={(o) => !o && setConfirming(undefined)} title={phrasing(`Turn this off for ${name}?`, `对${name}关掉这条？`)} footer={<>
      <Button onClick={() => setConfirming(undefined)}>{phrasing("Keep it on", "不关了")}</Button>
      <Button className="danger" onClick={() => void turnOffConfirmed()}>{phrasing("Turn off", "关掉")}</Button></>}>
      <p><KindTag kind={confirming.rule.kind} /> {confirming.rule.text}</p>
      <p className="notice warning-note" role="note">{confirming.warning || strictWarning(phrasing, confirming.rule.kind, false)}</p>
    </Modal>}
  </>
}

// Kinds that must hold: turning one off or deleting it is confirmed first.
const strict: Kind[] = ["must", "no_topic", "approve"]
function strictWarning(phrasing: (en: string, zh: string) => string, kind: Kind, removing: boolean, affects = 0) {
  const what = kind === "approve" ? phrasing("they no longer come to you first", "不会再先给你过目")
    : phrasing("they are no longer checked for this", "不会再检查这一点")
  const kindName = kind === "must" ? phrasing("one to always follow", "一定要遵守的") : kind === "no_topic" ? phrasing("a topic never to bring up", "一定不能谈的") : phrasing("one you check first", "要你先过目的")
  return removing
    ? phrasing(`This rule is ${kindName}. Once it is deleted, the messages the agent writes to ${affects} ${affects === 1 ? "person" : "people"}: ${what}.`, `这条是${kindName}，删掉后，agent 给这 ${affects} 个人写的消息${what}。`)
    : phrasing(`This rule is ${kindName}. Once it is off, the messages the agent writes to them: ${what}.`, `这条是${kindName}，关掉后，agent 给 TA 写的消息${what}。`)
}
// Rules that come with a person's facts (language, familiarity, attributes) rather than a layer you pick.
const derived = ["locale", "familiarity", "attr"]
const layerOrder = ["global", "audience", "pack", "locale", "familiarity", "attr", "role", "tag", "group", "contact"]

/** How to write to them: each setting in effect, where it comes from, and a way to change it. */
function HowToWrite({ id, name, knobs }: { id: string; name: string; knobs: PersonRulesKnob[] }) {
  const { phrasing } = useStrings()
  const [editing, setEditing] = useState<PersonRulesKnob>()
  const shown = knobs.filter((k) => !hiddenSettings.includes(k.path))
  if (!shown.length) return null
  return <section className="panel how-to-write" aria-labelledby="how-to-write">
    <h3 id="how-to-write">{phrasing("How to write to them", "说话方式")}<span className="muted">{phrasing("click one to change it", "点一项改")}</span></h3>
    {shown.map((k) => <SettingRow key={k.path} setting={k} onEdit={() => setEditing(k)} />)}
    {editing && <SettingDialog contact={id} name={name} setting={editing} onClose={() => setEditing(undefined)} />}
  </section>
}

function useSourceName() {
  const { phrasing } = useStrings()
  return (source: Source) => source.layer === "contact" ? phrasing("Only for them", "只对 TA")
    : source.layer === "global" ? source.name || phrasing("Anywhere", "任何场合") : `${phrasing(...(layerNames[source.layer] ?? [source.layer, source.layer]))} · ${source.name}`
}

function useSettingValue(path: string) {
  const { settingValue } = useStrings()
  return (v: unknown) => v === undefined || v === null ? "—" : typeof v === "number" && scaled.includes(path) ? `${v} / 5` : settingValue(v as never)
}

/** A 1–5 setting as stars, with the number for screen readers. */
function Stars({ value }: { value: number }) {
  const { phrasing } = useStrings()
  return <span className="stars" role="img" aria-label={phrasing(`${value} out of 5`, `${value} / 5`)}>
    {[1, 2, 3, 4, 5].map((n) => <IconStar key={n} size={13} filled className={n <= value ? "on" : "off"} />)}</span>
}
function SettingShown({ path, value }: { path: string; value: unknown }) {
  const text = useSettingValue(path)
  return typeof value === "number" && scaled.includes(path) ? <Stars value={value} /> : <>{text(value)}</>
}

/** One setting: the value in effect and where it comes from; the wider layers it overrides fold away. */
function SettingRow({ setting, onEdit }: { setting: PersonRulesKnob; onEdit: () => void }) {
  const { phrasing, settingName } = useStrings()
  const sourceName = useSourceName()
  const value = useSettingValue(setting.path)
  const [open, setOpen] = useState(false)
  const overridden = [...(setting.overridden ?? [])].reverse() // narrowest first, as they were overridden
  return <div className="setting-row">
    <div className="kv">
      <button type="button" className="setting-open" onClick={onEdit} aria-label={phrasing(`Change ${settingName(setting.path)}`, `改「${settingName(setting.path)}」`)}>
        <span title={setting.path}>{settingName(setting.path)}</span><b><SettingShown path={setting.path} value={setting.value} /></b><Pencil size={12} className="rule-open-icon" /></button>
      <span className="setting-source"><small className="muted">{sourceName(setting.source)}</small>
        {overridden.length > 0 && <button type="button" className="link-button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {phrasing(`overrides ${overridden.length} ${overridden.length === 1 ? "layer" : "layers"}`, `覆盖了 ${overridden.length} 层`)}</button>}</span></div>
    {open && <ul className="overridden-list">{overridden.map((o) => <li key={o.source.scope}><span className="muted">{sourceName(o.source)}</span><s><SettingShown path={setting.path} value={o.value} /></s></li>)}</ul>}
  </div>
}
const scaled = ["formality", "directness", "warmth"]
type PersonRulesKnob = { path: string; value: unknown; source: Source; overridden?: { value: unknown; source: Source }[] }

// The choices of each setting (docs/policy.md, knobs); anything else is typed in.
const settingChoices: Record<string, string[]> = {
  formality: ["1", "2", "3", "4", "5"], directness: ["1", "2", "3", "4", "5"], warmth: ["1", "2", "3", "4", "5"],
  "length.level": ["very_short", "short", "medium", "long"], structure: ["conclusion_first", "context_first", "bullets"],
  emoji: ["none", "few", "free"], ask_style: ["options", "open"], language: ["zh", "en", "mixed"],
}
const numeric = ["formality", "directness", "warmth", "length.max_chars", "length.max_lines", "timing.cooldown_minutes"]

/** Change one setting, for this person alone or on the layer it comes from. */
function SettingDialog({ contact, name, setting, onClose }: { contact: string; name: string; setting: PersonRulesKnob; onClose: () => void }) {
  const { phrasing, settingName, settingValue } = useStrings()
  const sourceName = useSourceName()
  const show = useSettingValue(setting.path)
  const refresh = useRefresh()
  const own = `contact:${contact}`
  const layers = [setting.source, ...(setting.overridden ?? []).map((o) => o.source)]
    .filter((s, i, all) => all.findIndex((x) => x.scope === s.scope) === i && !["familiarity", "attr"].includes(s.layer))
  const targets = [{ scope: own, label: phrasing(`Only for ${name}`, `只对${name}`) },
    ...layers.filter((s) => s.scope !== own).map((s) => ({ scope: s.scope, label: sourceName(s) }))]
  const [scope, setScope] = useState(own)
  const [value, setValue] = useState(String(setting.value ?? ""))
  const [error, setError] = useState<unknown>()
  const members = useMembers(scope === own ? "" : scope)
  const patch = (v: unknown) => setting.path.split(".").reduceRight<unknown>((inner, key) => ({ [key]: inner }), v)
  const save = async (v: unknown, target = scope) => {
    setError(undefined)
    try { await write(`layers/${encodeURIComponent(target)}/knobs`, "PATCH", patch(v)); await refresh(); onClose() } catch (e) { setError(e) }
  }
  const parsed = numeric.includes(setting.path) ? Number(value) : value
  const choices = settingChoices[setting.path]
  const ownValue = setting.source.scope === own
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`Change ${settingName(setting.path)}`, `改「${settingName(setting.path)}」`)} footer={<>
    {ownValue && <Button className="subtle mr-auto" onClick={() => void save(null, own)}>{phrasing("Stop overriding for them", "不再单独给 TA 设")}</Button>}
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={value.trim() === "" || (numeric.includes(setting.path) && Number.isNaN(parsed))} onClick={() => void save(parsed)}>{phrasing("Save", "保存")}</Button></>}>
    <p className="muted">{phrasing(`Now ${show(setting.value)}, from ${sourceName(setting.source)}.`, `现在是「${show(setting.value)}」，来自「${sourceName(setting.source)}」。`)}</p>
    <div className="edit-field"><span>{phrasing("Change it for", "改在哪")}</span>
      <div className="segments" role="group" aria-label={phrasing("Change it for", "改在哪")}>
        {targets.map((t) => <Button key={t.scope} aria-pressed={scope === t.scope} onClick={() => setScope(t.scope)}>{t.label}</Button>)}</div></div>
    <div className="edit-field"><span>{phrasing("New value", "改成")}</span>
      {scaled.includes(setting.path) ? <LevelPicker label={phrasing("New value", "改成")} value={value} onChange={setValue}
        levels={["1", "2", "3", "4", "5"].map((n) => ({ id: n, name: `${n} / 5` }))} />
        : choices ? <select value={value} onChange={(e) => setValue(e.target.value)} className="setting-select" aria-label={phrasing("New value", "改成")}>
        {!choices.includes(value) && <option value={value}>{value || "—"}</option>}
        {choices.map((c) => <option key={c} value={c}>{scaled.includes(setting.path) ? `${c} / 5` : settingValue(c as never)}</option>)}</select>
        : <input value={value} inputMode={numeric.includes(setting.path) ? "numeric" : undefined} onChange={(e) => setValue(e.target.value)} aria-label={phrasing("New value", "改成")} />}</div>
    {scope !== own && members.data && <div className="notice impact" role="note"><div>
      <b>{phrasing(`Affects ${members.data.count} ${members.data.count === 1 ? "person" : "people"}`, `会影响 ${members.data.count} 个人`)}</b>
      <div>{members.data.members.map((m) => m.name).join(phrasing(", ", "、"))}</div></div></div>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** Add or edit a rule: one sentence, a kind, where it applies, an optional why. */
type CheckTemplate = "max_chars" | "title_max_chars" | "forbid_terms"
/** Plain-language templates for a rule's automatic check (POST /api/rules check). */
const checkTemplates: Record<CheckTemplate, { label: [string, string]; input: [string, string]; placeholder: [string, string]; hint: [string, string]; sentence: (v: string) => [string, string] }> = {
  max_chars: { label: ["Body at most N characters", "正文不超过 N 字"], input: ["Most characters", "最多多少字"], placeholder: ["e.g. 500", "比如 500"],
    hint: ["Counted on the text that would be sent.", "按要发出去的正文数字数。"], sentence: (v) => [`At most ${v} characters`, `正文不超过 ${v} 字`] },
  title_max_chars: { label: ["Title at most N characters", "标题不超过 N 字"], input: ["Most characters in the title", "标题最多多少字"], placeholder: ["e.g. 20", "比如 20"],
    hint: ["For posts that have a title.", "用于带标题的帖子。"], sentence: (v) => [`Title at most ${v} characters`, `标题不超过 ${v} 字`] },
  forbid_terms: { label: ["None of these words", "不能出现这些词"], input: ["Words, separated by commas", "这些词，用逗号隔开"], placeholder: ["e.g. guarantee, free", "比如：保证，免费"],
    hint: ["Separate words with commas; any of them blocks the message.", "多个词用逗号隔开；出现任何一个都会拦下。"], sentence: (v) => [`Never use: ${v}`, `不能出现：${v}`] },
}
const checkOf = (c: { type: "" | CheckTemplate; value: string }) => {
  if (!c.type) return undefined
  if (c.type === "forbid_terms") { const terms = c.value.split(/[,，、]/).map((t) => t.trim()).filter(Boolean); return terms.length ? { type: c.type, terms } : undefined }
  const n = Number(c.value)
  return Number.isInteger(n) && n > 0 ? { type: c.type, value: n } : undefined
}

export function RuleDialog({ scope, rule, onClose }: { scope: string; rule?: RuleView; onClose: () => void }) {
  const { phrasing } = useStrings()
  const refresh = useRefresh()
  const roles = useRoles(), tags = useTags(), groups = useGroups(), contacts = useContacts(), all = useAllRules(), packsForForm = usePacks()
  // a rule left on a removed scenario has to be moved somewhere that applies
  const [form, setForm] = useState({ text: rule?.text ?? "", kind: rule?.kind ?? "must" as Kind, scope: (rule?.scope ?? scope).startsWith("scenario:") ? "" : rule?.scope ?? scope, why: rule?.why ?? "", exception_of: rule?.exception_of ?? "" })
  // An automatic check from a template (new rules only): body or title length, or words that must not appear.
  const [check, setCheck] = useState<{ type: "" | CheckTemplate; value: string }>({ type: "", value: "" })
  const [autoText, setAutoText] = useState("")
  const platformLabel = usePlatformLabel()
  // After the dry run: a possible conflict to decide on, or a must-hold rule about to be turned off.
  const [step, setStep] = useState<{ conflicts?: { rule_id: string; text: string }[]; warning?: string }>()
  const [error, setError] = useState<unknown>()
  const members = useMembers(form.scope)
  const scopes = [{ id: "global", name: phrasing("Anywhere", "任何场合") },
    ...(roles.data ?? []).map((r) => ({ id: `role:${r.id}`, name: `${phrasing("Role", "角色")} · ${r.name}` })),
    ...(tags.data ?? []).map((t) => ({ id: `tag:${t.name}`, name: `${phrasing("Tag", "标签")} · ${t.name}` })),
    ...(groups.data ?? []).map((g) => ({ id: `group:${g.id}`, name: `${phrasing("Chat", "群")} · ${g.name}` })),
    ...(contacts.data ?? []).map((c) => ({ id: `contact:${c.id}`, name: `${phrasing("Only for", "只对")} ${c.name}` })),
    ...["dm", "group", "public"].map((a) => ({ id: `audience:${a}`, name: `${phrasing("Who it's for", "对象")} · ${phrasing(...audienceNames[a])}` })),
    ...(packsForForm.data ?? []).map((p) => ({ id: `pack:${p.id}`, name: `${phrasing("Rule pack", "规矩包")} · ${p.name}` })),
    ...[...new Set([...usedPlatforms([...(contacts.data ?? []), ...(groups.data ?? [])], all.data ?? []), ...(form.scope.startsWith("platform:") ? [form.scope.slice(9)] : [])])]
      .map((n) => ({ id: `platform:${n}`, name: `${phrasing("Platform", "平台")} · ${platformLabel(n)}` }))]
  const scopeName = (id: string) => id === "global" ? phrasing("Anywhere", "任何场合") : (scopes.find((x) => x.id === id)?.name ?? id)
  // Wider rules still on in this layer: what this one can be an exception to.
  const off = new Set((members.data?.turned_off ?? []).map((r) => r.id))
  const wider = (all.data ?? []).filter((r) => scopeRank(r.scope) < scopeRank(form.scope) && r.id !== rule?.id && (!off.has(r.id) || r.id === form.exception_of))
  const ruleName = (id: string) => { const r = (all.data ?? []).find((x) => x.id === id); return r ? `${scopeName(r.scope)} · ${r.text}` : id }
  const checkBody = checkOf(check)
  const body = (exceptionOf = form.exception_of) => ({ text: form.text.trim(), kind: form.kind, scope: form.scope, ...(form.why.trim() ? { why: form.why.trim() } : {}),
    ...(exceptionOf ? { exception_of: exceptionOf } : {}), ...(!rule && checkBody ? { check: checkBody } : {}) })
  // Picking a template writes the sentence too, until the user writes their own.
  const pickCheck = (next: { type: "" | CheckTemplate; value: string }) => {
    setCheck(next)
    const sentence = next.type ? phrasing(...checkTemplates[next.type].sentence(next.value || "…")) : ""
    if (!form.text.trim() || form.text === autoText) { setForm({ ...form, text: sentence, kind: next.type ? "must" : form.kind }); setAutoText(sentence) }
  }
  const send = (b: object, flags = "") => rule ? write(`rules/${encodeURIComponent(rule.id)}${flags}`, "PATCH", b) : write(`rules${flags}`, "POST", b)
  // A dry run answers with what would change; warning and maybe_conflicts may sit under details.
  const preview = async (b: object) => {
    const a = await (rule ? write<RuleAnswer & { details?: RuleAnswer }>(`rules/${encodeURIComponent(rule.id)}`, "PATCH", b, true) : write<RuleAnswer & { details?: RuleAnswer }>("rules", "POST", b, true))
    return { warning: a.warning ?? a.details?.warning, maybe_conflicts: a.maybe_conflicts?.length ? a.maybe_conflicts : a.details?.maybe_conflicts }
  }
  const finish = async (b: object, confirm = false) => { await send(b, confirm ? "?confirm=1" : ""); await refresh(); onClose() }
  const save = async (exceptionOf = form.exception_of, keepBoth = false) => {
    setError(undefined)
    try {
      const b = body(exceptionOf)
      const dry = await preview(b)
      if (!exceptionOf && !keepBoth && dry.maybe_conflicts?.length) { setStep({ conflicts: dry.maybe_conflicts }); return }
      if (exceptionOf && dry.warning) { setForm({ ...form, exception_of: exceptionOf }); setStep({ warning: dry.warning }); return }
      await finish(b)
    } catch (e) { setError(e) }
  }
  const count = members.data?.count ?? 0
  const title = rule ? phrasing("Edit the rule", "改这条规矩") : phrasing("Add a rule", "加一条规矩")
  if (step?.conflicts) return <Modal open onOpenChange={(o) => !o && onClose()} title={title} footer={<>
    <Button onClick={() => void save("", true)}>{phrasing("Keep both", "两条都留着")}</Button>
    <Button className="primary" onClick={() => void save(step.conflicts![0].rule_id)}>{phrasing("Turn it off (exception)", "关掉它（例外）")}</Button></>}>
    {step.conflicts.map((c) => <p className="notice warning-note" role="note" key={c.rule_id}>{phrasing(
      `This may conflict with “${ruleName(c.rule_id)}”. As it stands both apply, and checks still block. Turn that one off in this layer?`,
      `这条可能和『${ruleName(c.rule_id)}』冲突。现在两条都会生效，检查时还是会拦。要不要把它在这一层关掉？`)}</p>)}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
  if (step?.warning) return <Modal open onOpenChange={(o) => !o && onClose()} title={title} footer={<>
    <Button onClick={() => setStep(undefined)}>{phrasing("Back", "返回")}</Button>
    <Button className="danger" onClick={() => void finish(body(), true).catch(setError)}>{phrasing("Save as an exception", "确定，作为例外保存")}</Button></>}>
    <p>{phrasing(`In “${scopeName(form.scope)}”, this turns off “${ruleName(form.exception_of)}”.`, `在「${scopeName(form.scope)}」这一层，会关掉『${ruleName(form.exception_of)}』。`)}</p>
    <p className="notice warning-note" role="note">{step.warning}</p>
    {members.data && <p className="muted">{phrasing(`Affects ${count}: `, `影响 ${count} 人：`)}{members.data.members.map((m) => m.name).join(phrasing(", ", "、"))}</p>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
  return <Modal open onOpenChange={(o) => !o && onClose()} title={title} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!form.text.trim() || !form.scope || (!!check.type && !checkBody)} onClick={() => void save()}>{rule ? phrasing("Save", "保存") : phrasing("Add", "加上")}</Button></>}>
    <label className="edit-field"><span>{phrasing("In one sentence", "一句话")}</span><input autoFocus value={form.text} onChange={(e) => setForm({ ...form, text: e.target.value })} /></label>
    <div className="edit-field"><span>{phrasing("Kind", "类型")}</span>
      <div className="segments kind-choice" role="group" aria-label={phrasing("Kind", "类型")}>
        {(Object.keys(kindNames) as Kind[]).map((k) => <Button key={k} aria-pressed={form.kind === k} onClick={() => setForm({ ...form, kind: k })}>{phrasing(...kindNames[k])}</Button>)}
      </div></div>
    <div className="edit-field"><span>{phrasing("Applies to", "挂在哪")}</span><ContextSelect label={phrasing("Applies to", "挂在哪")} empty="—" value={form.scope} choices={scopes} onChange={(s) => s && setForm({ ...form, scope: s, exception_of: "" })} /></div>
    {form.scope !== "global" && <div className="edit-field"><span>{phrasing("Exception to (optional)", "是哪条规矩的例外（可选）")}</span>
      <ContextSelect label={phrasing("Exception to", "是哪条规矩的例外")} empty={phrasing("None", "不是例外")} value={form.exception_of}
        choices={wider.map((r) => ({ id: r.id, name: `${scopeName(r.scope)} · ${r.text}` }))} onChange={(id) => setForm({ ...form, exception_of: id })} /></div>}
    {form.exception_of && <p className="field-hint muted">{phrasing("Saving turns that rule off for everyone this one applies to; this rule takes its place.", "保存后，那条规矩对这一层的人关掉，由这条代替。")}</p>}
    <label className="edit-field"><span>{phrasing("Why (optional)", "为什么（可选）")}</span><input value={form.why} placeholder={phrasing("Helps you remember later", "以后回头看时有用")} onChange={(e) => setForm({ ...form, why: e.target.value })} /></label>
    {form.scope.startsWith("platform:") ? <div className="notice impact" role="note"><div>
      <b>{phrasing(`Applies to everything sent or posted on ${platformLabel(form.scope.slice(9))}`, `对在 ${platformLabel(form.scope.slice(9))} 上发的所有消息和帖子生效`)}</b></div></div>
    : !form.scope.startsWith("contact:") && members.data && <div className="notice impact" role="note"><div>
      <b>{phrasing(`Affects ${count} ${count === 1 ? "person" : "people"}`, `会影响 ${count} 个人`)}</b>
      <div>{members.data.members.map((m) => m.name).join(phrasing(", ", "、"))}</div></div></div>}
    {!rule ? <div className="edit-field"><span>{phrasing("Check automatically", "自动检查")}</span><span className="field-stack">
      <ContextSelect label={phrasing("Check automatically", "自动检查")} empty={phrasing("Let a2h decide", "让 a2h 自己判断")} value={check.type}
        choices={(Object.keys(checkTemplates) as CheckTemplate[]).map((id) => ({ id, name: phrasing(...checkTemplates[id].label) }))}
        onChange={(type) => pickCheck({ type: type as "" | CheckTemplate, value: type && type === check.type ? check.value : "" })} />
      {check.type && <input aria-label={phrasing(...checkTemplates[check.type].input)} inputMode={check.type === "forbid_terms" ? "text" : "numeric"} value={check.value}
        placeholder={phrasing(...checkTemplates[check.type].placeholder)} onChange={(e) => pickCheck({ ...check, value: e.target.value })} />}
      <small className="muted">{check.type ? phrasing(...checkTemplates[check.type].hint) : phrasing("Otherwise a2h works out by itself whether a rule can be checked automatically.", "不选的话，能不能自动检查由 a2h 自己判断。")}</small>
    </span></div>
      : <p className="field-hint muted">{phrasing("a2h works out by itself whether a rule can be checked automatically.", "能不能自动检查由 a2h 自己判断，不用你选。")}</p>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}
type RuleAnswer = { warning?: string; maybe_conflicts?: { rule_id: string; text: string; reason: string }[] }

/** One scope's rules with add, edit and delete. */
export function ScopeRules({ scope, title, action, focus }: { scope: string; title: ReactNode; action?: ReactNode; focus?: string }) {
  const { phrasing } = useStrings()
  const rules = useAllRules()
  const refresh = useRefresh()
  const [editing, setEditing] = useState<RuleView | "new">()
  const [removing, setRemoving] = useState<RuleView>()
  const list = (rules.data ?? []).filter((r) => r.scope === scope)
  const focused = useRef<HTMLDivElement>(null)
  useEffect(() => { focused.current?.scrollIntoView({ block: "center" }) }, [focus, list.length])
  return <section className="panel scope-rules">
    <h3>{title}{action}<span className="ml-auto flex items-center gap-1">{scope === "global" && <RestoreDefaults />}<Button className="subtle" onClick={() => setEditing("new")}><Plus size={13} />{phrasing("Add a rule", "加一条")}</Button></span></h3>
    {list.map((r) => <div className={`rule-row ${r.id === focus ? "focused" : ""}`} key={r.id} ref={r.id === focus ? focused : undefined} aria-current={r.id === focus ? "true" : undefined}><KindTag kind={r.kind} /><span>{r.text}{r.why && <small className="rule-why">{r.why}</small>}<WhenTag when={r.when} />{r.exception_of && <ExceptionTag of={r.exception_of} />}</span>
      {<span className="flex gap-1 row-actions">
        <Button className="icon-button" aria-label={phrasing(`Edit: ${r.text}`, `改：${r.text}`)} onClick={() => setEditing(r)}><Pencil size={13} /></Button>
        <Button className="icon-button" aria-label={phrasing(`Delete: ${r.text}`, `删除：${r.text}`)} onClick={() => setRemoving(r)}><Trash2 size={13} /></Button></span>}
    </div>)}
    {!list.length && <p className="rule-row muted">{rules.isPending ? phrasing("Loading…", "正在加载…") : phrasing("No rules here yet.", "这里还没有规矩。")}</p>}
    {editing && <RuleDialog scope={scope} rule={editing === "new" ? undefined : editing} onClose={() => setEditing(undefined)} />}
    {removing && <RemoveRule rule={removing} onClose={() => setRemoving(undefined)} onDone={refresh} />}
  </section>
}

/** Default rules that were deleted, to put back one by one exactly as the default pack has them. */
function RestoreDefaults() {
  const { phrasing } = useStrings()
  const missing = useQuery({ queryKey: ["rules/defaults?missing=1"], queryFn: ({ signal }) => api<RuleView[]>("rules/defaults?missing=1", signal) })
  const refresh = useRefresh()
  const [open, setOpen] = useState(false)
  const [error, setError] = useState<unknown>()
  const list = missing.data ?? []
  if (!list.length && !open) return null
  const restore = async (id: string) => {
    setError(undefined)
    try { await write("rules/restore", "POST", { id }); await refresh() } catch (e) { setError(e) }
  }
  return <>
    <Button className="subtle" onClick={() => setOpen(true)}><RotateCcw size={13} />{phrasing(`Restore default rules (${list.length})`, `恢复默认规则（${list.length}）`)}</Button>
    {open && <Modal open onOpenChange={(o) => !o && setOpen(false)} title={phrasing("Restore default rules", "恢复默认规则")} footer={<Button className="primary" onClick={() => setOpen(false)}>{phrasing("Done", "完成")}</Button>}>
      <p className="muted">{phrasing("These came with a2h and were deleted. Restoring one puts it back exactly as it came, automatic checks included.", "这些是 a2h 默认带的、后来被删掉的规矩。恢复后和原来完全一样，包括自动检查。")}</p>
      {list.map((r) => <div className="rule-row" key={r.id}><KindTag kind={r.kind} /><span>{r.text}</span>
        <Button className="subtle" onClick={() => void restore(r.id)}><RotateCcw size={12} />{phrasing("Restore", "恢复")}</Button></div>)}
      {!list.length && <p className="muted">{phrasing("All default rules are back.", "默认规则都恢复了。")}</p>}
      {error != null && <ErrorNotice error={error} />}
    </Modal>}
  </>
}

function RemoveRule({ rule, onClose, onDone }: { rule: RuleView; onClose: () => void; onDone: () => Promise<unknown> }) {
  const { phrasing } = useStrings()
  const path = `rules/${encodeURIComponent(rule.id)}`
  const [preview, setPreview] = useState<{ turned_off_for: string[]; hint?: string; details?: { hint?: string } }>()
  const [reopen, setReopen] = useState(true)
  const [error, setError] = useState<unknown>()
  useEffect(() => { write<{ turned_off_for: string[] }>(path, "DELETE", undefined, true).then(setPreview, setError) }, [path])
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("Delete this rule?", "删除这条规矩？")} footer={<>
    <Button onClick={onClose}>{phrasing("Keep", "不删了")}</Button>
    <Button className="danger" disabled={!preview} onClick={() => void write(rule.exception_of && reopen ? `${path}?reopen=1` : path, "DELETE").then(async () => { await onDone(); onClose() }, setError)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></>}>
    <p><KindTag kind={rule.kind} /> {rule.text}</p>
    {strict.includes(rule.kind) && <p className="notice warning-note" role="note">{strictWarning(phrasing, rule.kind, true, rule.affects)}</p>}
    {rule.exception_of && <label className="check-row"><input type="checkbox" checked={reopen} onChange={(e) => setReopen(e.target.checked)} />
      <span>{phrasing("Turn the rule it stood in for back on in this layer", "同时在这一层重新打开它代替的那条规矩")}</span></label>}
    <p className="muted">{phrasing(`It applies to ${rule.affects} ${rule.affects === 1 ? "person" : "people"}.`, `它现在对 ${rule.affects} 个人生效。`)}
      {!!preview?.turned_off_for.length && phrasing(` It is also cleared from ${preview.turned_off_for.length} people's “turned off” list.`, `也会从 ${preview.turned_off_for.length} 个人的「关掉」列表里去掉。`)}</p>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** A small glyph per kind of layer, so the list reads at a glance. */
function layerIcon(type: string, scope: string, name: string): ReactNode {
  const size = 14
  if (type === "global") return <Globe size={size} />
  if (type === "audience") return scope.endsWith(":dm") ? <MessageCircle size={size} /> : scope.endsWith(":group") ? <Users size={size} /> : <Megaphone size={size} />
  if (type === "pack") return <Package size={size} />
  if (type === "format") return <LayoutTemplate size={size} />
  if (type === "role") return <BadgeCheck size={size} />
  if (type === "tag") return <TagIcon size={size} />
  if (type === "group") return <Hash size={size} />
  if (type === "familiarity") return <HeartHandshake size={size} />
  if (type === "locale") return <Languages size={size} />
  return <span className="layer-initial">{Array.from(name || "#")[0].toUpperCase()}</span>
}

/** The rules page: where rules hang, widest first, each with who it covers. */
export function RulesLive({ extra, initial = "global" }: { extra: ReactNode; initial?: string }) {
  const { phrasing, t } = useStrings()
  const roles = useRoles(), tags = useTags(), groups = useGroups(), contacts = useContacts(), rules = useAllRules(), packs = usePacks(), platformLabel = usePlatformLabel()
  // #rules/<scope> or #rules/<scope>/<rule id>: the layer to open and the rule to point at.
  const cut = initial.lastIndexOf("/")
  const [current, setCurrent] = useState(cut > 0 ? initial.slice(0, cut) : initial)
  const focus = cut > 0 && current === initial.slice(0, cut) ? initial.slice(cut + 1) : ""
  const [managing, setManaging] = useState(false)
  const count = (scope: string) => scope.startsWith("pack:") ? (packs.data ?? []).find((p) => `pack:${p.id}` === scope)?.rules.length ?? 0
    : (rules.data ?? []).filter((r) => scope.startsWith("platform:") ? onPlatform(r, scope.slice(9)) : r.scope === scope).length
  // Platforms in use, plus one just opened by name that has no rule yet.
  const platformNames = [...new Set([...usedPlatforms([...(contacts.data ?? []), ...(groups.data ?? [])], rules.data ?? []),
    ...(current.startsWith("platform:") ? [current.slice(9)] : [])])]
  const placesOn = (name: string) => (groups.data ?? []).filter((g) => g.audience === "public" && g.platform === name).length
  const [newPlatform, setNewPlatform] = useState(false)
  const rolePeople = (id: string) => (contacts.data ?? []).filter((c) => c.roles.some((r) => (roles.data ?? []).find((x) => x.id === r.role)?.chain.includes(id))).length
  const used = (prefix: string) => [...new Set((rules.data ?? []).map((r) => r.scope).filter((s) => s.startsWith(prefix)))]
  const levels = ["stranger", "acquaintance", "familiar", "close"] as const
  const packsOn = (scope: string) => (packs.data ?? []).filter((p) => !p.off && p.scopes.some((x) => x.scope === scope)).map((p) => p.name)
  const audienceSub = (scope: string) => packsOn(scope).map((n) => phrasing(`+ pack ${n}`, `+ 规矩包 ${n}`)).join(" · ")
  const where = (p: Pack) => p.scopes.map((x) => x.layer === "audience" ? audienceName(x.id) : x.name).join(phrasing(", ", "、"))
  const audienceName = (id: string) => phrasing(...(audienceNames[id] ?? [id, id]))
  const allGroups = groups.data ?? []
  const formats = useFormats(), scopeName = useScopeName()
  const [newFormat, setNewFormat] = useState(false)
  const layers: { type: string; items: { scope: string; name: string; people?: number; sub?: string; uses?: number }[] }[] = [
    { type: "global", items: [{ scope: "global", name: phrasing("Anywhere", "任何场合"), sub: phrasing("every audience", "所有对象") }] },
    { type: "audience", items: ["dm", "group", "public"].map((id) => ({ scope: `audience:${id}`, name: audienceName(id), sub: audienceSub(`audience:${id}`) })) },
    { type: "platform", items: platformNames.map((n) => ({ scope: `platform:${n}`, name: platformLabel(n),
      sub: placesOn(n) ? phrasing(`${placesOn(n)} public places`, `${placesOn(n)} 个公开场合`) : "" })) },
    { type: "pack", items: (packs.data ?? []).map((p) => ({ scope: `pack:${p.id}`, name: p.name, sub: p.off ? phrasing("off", "已停用") : phrasing(`on ${where(p) || "nothing yet"}`, `挂在 ${where(p) || "（还没挂）"}`) })) },
    { type: "format", items: (formats.data ?? []).map((f) => ({ scope: `format:${f.id}`, name: f.name, uses: f.used_by.length,
      sub: [isBuiltin(f.id) ? phrasing("built in", "内置") : "", f.used_by.length ? phrasing(`used on ${f.used_by.map(scopeName).join(", ")}`, `用在 ${f.used_by.map(scopeName).join("、")}`) : phrasing("not used yet", "还没用")].filter(Boolean).join(" · ") })) },
    { type: "role", items: (roles.data ?? []).map((r) => ({ scope: `role:${r.id}`, name: r.name, people: rolePeople(r.id) })) },
    { type: "tag", items: (tags.data ?? []).map((t) => ({ scope: `tag:${t.name}`, name: t.name, people: t.members })) },
    { type: "group", items: allGroups.filter((g) => g.audience !== "public").map((g) => ({ scope: `group:${g.id}`, name: g.name, people: g.members.length })) },
    { type: "public_place", items: allGroups.filter((g) => g.audience === "public").map((g) => ({ scope: `group:${g.id}`, name: g.name, sub: g.audience_note || undefined })) },
    { type: "familiarity", items: levels.map((l) => ({ scope: `familiarity:${l}`, name: t(familiarityName(l)), people: (contacts.data ?? []).filter((c) => c.familiarity === l).length }))
      .filter((i) => count(i.scope) > 0 || i.scope === current) },
    { type: "locale", items: used("locale:").map((scope) => ({ scope, name: scope.slice("locale:".length) })) },
  ].filter((l) => l.items.length || ["role", "tag", "group", "pack", "platform", "format"].includes(l.type))
  const [newPack, setNewPack] = useState(false)
  const [query, setQuery] = useState("")
  const q = query.trim().toLowerCase()
  const shownLayers = q ? layers.map((l) => ({ ...l, items: l.items.filter((i) => `${i.name} ${i.sub ?? ""}`.toLowerCase().includes(q)) })).filter((l) => l.items.length) : layers
  const active = layers.flatMap((l) => l.items).find((i) => i.scope === current)
  return <SplitView id="rules" list={<div className="contact-list">
    <div className="list-header"><SearchField label={phrasing("Find where rules apply", "搜索规矩挂在哪")} value={query} onChange={setQuery} /></div>
    <div className="list-body layer-list">
      {shownLayers.map((layer) => <section key={layer.type} className={`layer-group ${layer.type}`}>
        {layer.type !== "global" && <h2 className="nav-group">{phrasing(...layerNames[layer.type])}<span className="group-count">{layer.items.length || ""}</span>{layer.type === "tag" && <button type="button" className="link-button" onClick={() => setManaging(true)}>{phrasing("Manage tags", "管理标签")}</button>}
          {layer.type === "pack" && <button type="button" className="link-button" onClick={() => setNewPack(true)}>{phrasing("New pack", "新建规矩包")}</button>}
          {layer.type === "format" && <button type="button" className="link-button" onClick={() => setNewFormat(true)}>{phrasing("New format", "新建格式")}</button>}
          {layer.type === "platform" && <button type="button" className="link-button" onClick={() => setNewPlatform(true)}>{phrasing("Rules for a platform…", "给某个平台定规矩…")}</button>}</h2>}
        {layer.items.map((i) => <button type="button" key={i.scope} className="contact-row layer-row" aria-current={i.scope === current} onClick={() => setCurrent(i.scope)}>
          <span className={`layer-icon ${layer.type}`} aria-hidden="true">{layerIcon(layer.type, i.scope, i.name)}</span>
          <span className="min-w-0"><b>{i.name}</b>{(i.sub ?? (i.people === undefined ? "" : phrasing(`affects ${i.people}`, `影响 ${i.people} 人`))) && <small>{i.sub ?? phrasing(`affects ${i.people}`, `影响 ${i.people} 人`)}</small>}</span>
          {i.uses !== undefined ? <span className={`rule-count ${i.uses ? "" : "zero"}`} aria-label={phrasing(`used on ${i.uses}`, `用在 ${i.uses} 处`)}>{i.uses}</span>
            : <span className={`rule-count ${count(i.scope) ? "" : "zero"}`} aria-label={phrasing(`${count(i.scope)} ${count(i.scope) === 1 ? "rule" : "rules"}`, `${count(i.scope)} 条规矩`)}>{count(i.scope)}</span>}</button>)}
        {!layer.items.length && !query && <p className="muted layer-none">{phrasing("None yet", "还没有")}</p>}
      </section>)}
      {!query && <section className="layer-group more"><h2 className="nav-group">{phrasing("More", "更多")}</h2>
        <button type="button" className="contact-row layer-row" aria-current={current === "more"} onClick={() => setCurrent("more")}><span className="layer-icon more" aria-hidden="true"><SlidersHorizontal size={14} /></span><span className="min-w-0"><b>{phrasing("Topics, signing, format", "不能说的事、署名、格式")}</b></span></button>
        <button type="button" className="contact-row layer-row" aria-current={current === "changes"} onClick={() => setCurrent("changes")}><span className="layer-icon more" aria-hidden="true"><History size={14} /></span><span className="min-w-0"><b>{phrasing("Change log", "改动记录")}</b><small>{phrasing("what changed, where you agreed", "改了什么、在哪儿同意的")}</small></span></button></section>}
      {query && !shownLayers.length && <p className="muted layer-none">{phrasing("Nothing matches.", "没有符合的。")}</p>}
    </div></div>}>
    <div className="contact-detail rules-detail"><ScenarioLeftovers />{current === "changes" ? <ChangeLog />
      : !active ? extra
      : active.scope.startsWith("format:") ? <FormatDetail key={active.scope} id={active.scope.slice(7)} onOpen={(id) => setCurrent(`format:${id}`)} onGone={() => setCurrent("global")} />
      : active.scope.startsWith("pack:") ? <PackDetail key={active.scope} id={active.scope.slice(5)} focus={focus} onGone={() => setCurrent("global")} />
      : <LayerDetail scope={active.scope} name={active.name} focus={focus} />}</div>
    {managing && <TagsDialog onClose={() => setManaging(false)} />}
    {newFormat && <NewFormatDialog onClose={(id) => { setNewFormat(false); if (id) setCurrent(`format:${id}`) }} />}
    {newPack && <NewPackDialog onClose={(id) => { setNewPack(false); if (id) setCurrent(`pack:${id}`) }} />}
    {newPlatform && <NewPlatformDialog onClose={(name) => { setNewPlatform(false); if (name) setCurrent(`platform:${name}`) }} />}
  </SplitView>
}

/** Rules and settings still on a scenario: scenarios were removed (v0.11), so they no longer apply.
 * Rules come from the rule list; settings only from the brief's warning (scenario_leftovers). */
function ScenarioLeftovers() {
  const { phrasing } = useStrings()
  const rules = useAllRules(), contacts = useContacts()
  const first = contacts.data?.[0]?.id
  const brief = useQuery({ queryKey: [`brief?to=${first}&leftovers`], enabled: !!first, staleTime: 60_000,
    queryFn: ({ signal }) => api<{ warnings?: string[] }>(`brief?to=${encodeURIComponent(first!)}`, signal) })
  const [moving, setMoving] = useState<RuleView>()
  const left = (rules.data ?? []).filter((r) => r.scope.startsWith("scenario:"))
  const warning = brief.data?.warnings?.find((w) => w.startsWith("scenario_leftovers:")) ?? ""
  // "... and the settings on scenario:a, scenario:b no longer apply; ..."
  const settingsPart = warning.match(/settings on (.*?) no longer apply/)?.[1] ?? ""
  const settings = [...settingsPart.matchAll(/scenario:([a-z0-9_]+)/g)].map((m) => m[1])
  if (!left.length && !settings.length) return null
  return <div className="notice leftovers-note" role="note"><Info size={15} aria-hidden="true" /><div>
    <b>{phrasing("Some rules and settings were on a scenario and no longer apply.", "这些挂在场景上的规矩和设置已经不生效了。")}</b>
    <span className="muted">{phrasing(" Scenarios were removed; move them to a person, chat, tag or message format.", "场景已经去掉了，可以挪到人、群、标签或消息格式上。")}</span>
    <ul>{left.map((r) => <li key={r.id}><button type="button" className="link-button" onClick={() => setMoving(r)}>{r.text}</button>
      <small className="muted"> · {r.scope.slice(9)}</small></li>)}
      {settings.map((id) => <li key={id}>{phrasing(`Settings on ${id}`, `${id} 上的设置`)}<small className="muted">{phrasing(" · tell your agent where they should go", " · 在对话里告诉 agent 挪到哪")}</small></li>)}</ul>
  </div>
    {moving && <RuleDialog scope={moving.scope} rule={moving} onClose={() => setMoving(undefined)} />}
  </div>
}

function LayerDetail({ scope, name, focus }: { scope: string; name: string; focus?: string }) {
  const { phrasing } = useStrings()
  const members = useMembers(scope)
  const type = scope.split(":")[0]
  const audienceCount = useAudienceCount(scope.slice("audience:".length))
  const all = useAllRules(), packs = usePacks()
  const ruleCount = (all.data ?? []).filter((r) => type === "platform" ? onPlatform(r, scope.slice(9)) : r.scope === scope).length
  const packCount = (packs.data ?? []).filter((p) => !p.off && p.scopes.some((x) => x.scope === scope)).length
  const covers = type === "audience" ? audienceCount
    : type === "global" ? phrasing("Every audience: direct messages, group chats and public posts", "所有对象：私聊、群和公开发布")
    : type === "platform" ? phrasing(`Everything sent or posted on ${name}. a2h presets nothing for a platform; what it allows is up to you.`, `在 ${name} 上发的消息和帖子。a2h 不替平台预设任何规矩，它允许什么由你来定。`)
    : members.data ? phrasing(`Affects ${members.data.count}: `, `影响 ${members.data.count} 人：`) + members.data.members.map((m) => m.name).join(phrasing(", ", "、")) : ""
  return <>
    <header className="layer-head"><span className={`layer-icon big ${type}`} aria-hidden="true">{layerIcon(type, scope, name)}</span><div className="min-w-0">
      {type !== "global" && <span className={`source-kind ${type}`}>{phrasing(...(layerNames[type] ?? [type, type]))}</span>}<h2>{name}</h2>
      <p className="layer-stats"><span><b>{ruleCount}</b>{phrasing(ruleCount === 1 ? " rule" : " rules", " 条规矩")}</span>
        {type === "audience" && <span><b>{packCount}</b>{phrasing(packCount === 1 ? " rule pack" : " rule packs", " 个规矩包")}</span>}
        {covers && <span className="muted">{covers}</span>}</p></div></header>
    <ScopeRules scope={scope} title={phrasing("Rules", "规矩")} focus={focus} />
    {type === "audience" && <AttachedPacks scope={scope} />}
    {["audience", "role", "tag", "group"].includes(type) && <LayerExceptions scope={scope} name={name} />}
  </>
}

/** Open a platform's layer by name: any name, the layer exists once it has a rule. */
function NewPlatformDialog({ onClose }: { onClose: (name?: string) => void }) {
  const { phrasing } = useStrings()
  const [name, setName] = useState("")
  const ok = !!name && !platformProblem(name)
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("Rules for a platform", "给某个平台定规矩")} footer={<>
    <Button onClick={() => onClose()}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={!ok} onClick={() => onClose(name)}>{phrasing("Open its rules", "打开这一层")}</Button></>}>
    <PlatformInput value={name} onChange={setName} autoFocus />
    <p className="field-hint muted">{phrasing("Then add what it allows, such as “at most 500 characters”, checked automatically.", "然后加上它允许什么，比如「正文不超过 500 字」，可以自动检查。")}</p>
  </Modal>
}

/** The packs switched on for an audience, each linking to its page. */
function AttachedPacks({ scope }: { scope: string }) {
  const { phrasing } = useStrings()
  const packs = usePacks()
  const list = (packs.data ?? []).filter((p) => p.scopes.some((s) => s.scope === scope))
  return <section className="panel attached-packs" aria-labelledby="attached-packs"><h3 id="attached-packs">{phrasing("Rule packs on here", "挂在这里的规矩包")}</h3>
    {list.map((p) => <a className="plain-row pack-row" key={p.id} href={`#rules/pack:${p.id}`}><b>{p.name}</b><span className="muted">{p.off ? phrasing("off", "已停用") : phrasing(`${p.rules.length} rules`, `${p.rules.length} 条`)}</span></a>)}
    {packs.isSuccess && !list.length && <p className="plain-row muted">{phrasing("None. Open a pack to switch it on here.", "还没有。打开一个规矩包就能挂到这里。")}</p>}
  </section>
}

/** The wider rules a layer turns off, to turn back on; and turning one more off. */
function LayerExceptions({ scope, name }: { scope: string; name: string }) {
  const { phrasing } = useStrings()
  const members = useMembers(scope)
  const all = useAllRules()
  const refresh = useRefresh()
  const [adding, setAdding] = useState(false)
  const [error, setError] = useState<unknown>()
  const off = members.data?.turned_off ?? []
  const exceptionRule = (id: string) => (all.data ?? []).find((r) => r.scope === scope && r.exception_of === id)
  const reopen = (id: string) => { setError(undefined); write(`layers/${encodeURIComponent(scope)}/rules/${encodeURIComponent(id)}/off`, "DELETE").then(refresh, setError) }
  return <section className="panel layer-exceptions" aria-labelledby="layer-exceptions">
    <h3 id="layer-exceptions">{phrasing("Exceptions in this layer", "这一层的例外")}<span className="muted">{phrasing("wider rules turned off here", "在这一层关掉的宽规矩")}</span>
      <Button className="subtle ml-auto" onClick={() => setAdding(true)}><Plus size={13} />{phrasing("Make an exception…", "在这一层例外…")}</Button></h3>
    {off.map((r) => { const by = exceptionRule(r.id)
      return <div className="rule-row turned-off" key={r.id}><KindTag kind={r.kind} /><span className="rule-text"><s>{r.text}</s>
        {by && <small className="rule-why">{phrasing("replaced here by: ", "这一层改为：")}<a className="directory-link" href={`#rules/${encodeURIComponent(scope)}/${encodeURIComponent(by.id)}`}>{by.text}</a></small>}</span>
        <Button className="subtle" onClick={() => reopen(r.id)}><RotateCcw size={12} />{phrasing("Turn back on", "重新打开")}</Button></div> })}
    {members.isSuccess && !off.length && <p className="rule-row muted">{phrasing("Every wider rule applies here.", "更宽的规矩在这一层都生效。")}</p>}
    {error != null && <div className="plain-row"><ErrorNotice error={error} /></div>}
    {adding && <ExceptionDialog scope={scope} name={name} onClose={() => setAdding(false)} />}
  </section>
}

/** Turn a wider rule off for a whole layer; rules that must hold are confirmed with who it affects. */
function ExceptionDialog({ scope, name, onClose }: { scope: string; name: string; onClose: () => void }) {
  const { phrasing } = useStrings()
  const all = useAllRules(), members = useMembers(scope), packsHere = usePacks()
  const refresh = useRefresh()
  const [rule, setRule] = useState("")
  const [preview, setPreview] = useState<{ warning?: string; people: { name: string }[]; affects: number }>()
  const [error, setError] = useState<unknown>()
  const off = new Set((members.data?.turned_off ?? []).map((r) => r.id))
  const attachedHere = new Set((packsHere.data ?? []).filter((p) => p.scopes.some((x) => x.scope === scope)).map((p) => `pack:${p.id}`))
  const wider = (all.data ?? []).filter((r) => (r.scope.startsWith("pack:") ? attachedHere.has(r.scope) : scopeRank(r.scope) < scopeRank(scope)) && !off.has(r.id))
  const path = (id: string) => `layers/${encodeURIComponent(scope)}/rules/${encodeURIComponent(id)}/off`
  useEffect(() => {
    setPreview(undefined); setError(undefined)
    if (!rule) return
    write<Record<string, unknown>>(path(rule), "POST", undefined, true).then((a) => {
      const d = { ...a, ...(a.details as object ?? {}) } as { warning?: string; people?: { name: string }[]; affects?: number }
      setPreview({ warning: d.warning, people: d.people ?? [], affects: d.affects ?? 0 })
    }, setError)
  }, [rule]) // eslint-disable-line react-hooks/exhaustive-deps
  const chosen = wider.find((r) => r.id === rule)
  const apply = async () => {
    try { await write(`${path(rule)}?confirm=1`, "POST"); await refresh(); onClose() } catch (e) { setError(e) }
  }
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing(`An exception for ${name}`, `在「${name}」这一层例外`)} footer={<>
    <Button onClick={onClose}>{phrasing("Cancel", "取消")}</Button>
    <Button className={chosen && strict.includes(chosen.kind) ? "danger" : "primary"} disabled={!preview} onClick={() => void apply()}>{phrasing("Turn it off here", "在这一层关掉")}</Button></>}>
    <div className="edit-field"><span>{phrasing("Rule", "规矩")}</span>
      <ContextSelect label={phrasing("Rule to turn off", "要关掉的规矩")} empty={phrasing("Choose a rule", "选一条规矩")} value={rule}
        choices={wider.map((r) => ({ id: r.id, name: `${r.scope === "global" ? phrasing("Anywhere", "任何场合") : r.source.name} · ${r.text}` }))} onChange={setRule} /></div>
    {chosen && <p><KindTag kind={chosen.kind} /> {chosen.text}</p>}
    {preview?.warning && <p className="notice warning-note" role="note">{preview.warning}</p>}
    {preview && <p className="muted">{phrasing(`Turned off for ${preview.affects}: `, `会对 ${preview.affects} 人关掉：`)}{preview.people.map((p) => p.name).join(phrasing(", ", "、"))}</p>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

function TagsDialog({ onClose }: { onClose: () => void }) {
  const { phrasing } = useStrings()
  const tags = useTags()
  const refresh = useRefresh()
  const [name, setName] = useState("")
  const [renaming, setRenaming] = useState<{ from: string; to: string }>()
  const [removing, setRemoving] = useState<{ name: string; untagged: { name: string }[]; rules_removed: string[] }>()
  const [error, setError] = useState<unknown>()
  const run = async (fn: () => Promise<unknown>) => { setError(undefined); try { await fn(); await refresh() } catch (e) { setError(e) } }
  const path = (tag: string) => `tags/${encodeURIComponent(tag)}`
  return <Modal open onOpenChange={(o) => !o && onClose()} title={phrasing("Tags", "标签")} footer={<Button className="primary" onClick={onClose}>{phrasing("Done", "完成")}</Button>}>
    <div className="tag-manage">{(tags.data ?? []).map((t) => <div className="kv" key={t.name}>
      {renaming?.from === t.name
        ? <form className="example-form" onSubmit={(e) => { e.preventDefault(); void run(async () => { await write(path(t.name), "PATCH", { name: renaming.to.trim() }); setRenaming(undefined) }) }}>
          <input autoFocus aria-label={phrasing("New name", "新名字")} value={renaming.to} onChange={(e) => setRenaming({ ...renaming, to: e.target.value })} /><Button type="submit">{phrasing("Rename", "改名")}</Button></form>
        : <span className="chip"><TagIcon size={11} />{t.name}</span>}
      <small className="muted">{phrasing(`${t.members} people · ${t.rules} rules`, `${t.members} 人 · ${t.rules} 条规矩`)}</small>
      <span className="flex gap-1"><Button className="subtle" onClick={() => setRenaming({ from: t.name, to: t.name })}>{phrasing("Rename", "改名")}</Button>
        <Button className="subtle" aria-label={phrasing(`Delete ${t.name}`, `删除${t.name}`)} onClick={() => void run(async () => setRemoving({ name: t.name, ...await write<{ untagged: { name: string }[]; rules_removed: string[] }>(path(t.name), "DELETE", undefined, true) }))}><Trash2 size={13} /></Button></span>
    </div>)}</div>
    {removing && <div className="notice impact" role="alert"><Trash2 size={15} /><div>
      <b>{phrasing(`Delete “${removing.name}”?`, `删除「${removing.name}」？`)}</b>
      <div>{phrasing(`${removing.untagged.length} people lose the tag${removing.untagged.length ? ` (${removing.untagged.map((p) => p.name).join(", ")})` : ""}; ${removing.rules_removed.length} rules go with it.`,
        `${removing.untagged.length} 个人会失去这个标签${removing.untagged.length ? `（${removing.untagged.map((p) => p.name).join("、")}）` : ""}，${removing.rules_removed.length} 条规矩一起删除。`)}</div>
      <div className="flex gap-2 mt-2"><Button className="danger" onClick={() => void run(async () => { await write(path(removing.name), "DELETE"); setRemoving(undefined) })}>{phrasing("Delete", "删除")}</Button>
        <Button onClick={() => setRemoving(undefined)}>{phrasing("Keep", "不删了")}</Button></div></div></div>}
    <form className="example-form" onSubmit={(e) => { e.preventDefault(); if (name.trim()) void run(async () => { await write("tags", "POST", { name: name.trim() }); setName("") }) }}>
      <input aria-label={phrasing("New tag", "新标签")} placeholder={phrasing("New tag", "新标签")} value={name} onChange={(e) => setName(e.target.value)} /><Button type="submit" disabled={!name.trim()}><Plus size={14} />{phrasing("Add", "新建")}</Button></form>
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

export { Panel }
