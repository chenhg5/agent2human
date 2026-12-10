import { useState } from "react"
import { type Brief, type MessageFormat, type Sensitivity, type Rule, type RuleItem } from "../api"
import { useStrings, type Strings } from "../strings"
import { type Catalog, Empty, labelSource, nameOf, recipientName, Source } from "./common"
import { ClearancePanel } from "./clearance"
import { Badge, Fold, Panel } from "./ui"
import { VoicePanel } from "./style"

function Meter({ value }: { value: number }) {
  return <span className="meter" aria-hidden="true">{Array.from({ length: 5 }, (_, i) => <i key={i} className={i < value ? "filled" : ""} />)}</span>
}

function SelectedRule({ rule, data }: { rule: Rule; data: Catalog }) {
  const { t } = useStrings()
  return <Panel className="selected-rule" title={t("rules")}>
    <div className="brief-rule focused-rule" id={`rule-${rule.id}`}>
      <Badge strength={rule.strength} /><RuleLine rule={{ rule_id: rule.id, text: rule.statement, from: rule.scope, enforcement: rule.enforcement }} data={data} />
    </div>
  </Panel>
}

export function BriefView({ brief, data, focusRule, categories }: { brief?: Brief; data: Catalog; focusRule?: Rule; categories: Sensitivity[] }) {
  const strings = useStrings()
  const { checkName, phrasing, settingName, settingValue, t } = strings
  const [filter, setFilter] = useState("")
  if (!brief) return focusRule ? <div className="brief-view"><SelectedRule rule={focusRule} data={data} /></div> : <Empty>{t("noSelection")}</Empty>
  const chains = new Set(brief.to.flatMap((recipient) =>
    recipient.roles.flatMap((role) => data.roles.find((r) => r.id === role)?.chain ?? [role])))
  const chats = brief.to.filter((recipient) => recipient.kind === "chat")
  const locales = new Set([brief.locale, ...brief.to.map((recipient) => recipient.locale)])
  const layers = [
    { source: "global", label: t("global"), value: phrasing("All recipients", "全部收件人") },
    ...[...locales].filter(Boolean).map((locale) => ({ source: `locale:${locale}`, label: t("locale"), value: locale })),
    ...[...chains].map((role) => ({ source: `role:${role}`, label: t("role"), value: nameOf(data.roles, role) })),
    { source: `scenario:${brief.scenario.id}`, label: t("scenario"), value: brief.scenario.name },
    { source: brief.channel ? `channel:${brief.channel.id}` : "", label: t("channel"), value: brief.channel?.name ?? t("noChannel") },
    ...(chats.length ? [{ source: "group_kind:chat", label: t("group"), value: t("chat") }] : []),
    ...chats.map((chat) => ({ source: `group:${chat.id}`, label: t("group"), value: chat.name })),
    ...brief.to.filter((item) => item.kind !== "chat").map((contact) => ({
      source: `contact:${contact.id}`, label: t("person"), value: contact.name,
    })),
  ]
  const currentFilter = layers.some((item) => item.source === filter) ? filter : ""
  const matches = (source: string) => !currentFilter || source.split(" + ").includes(currentFilter)
  const knobs = Object.entries(brief.knobs).filter(([key]) => key !== "clearance" && !key.startsWith("format.") && !key.startsWith("identity.")).filter(([, knob]) => matches(knob.from) || knob.sources?.some(({ from }) => matches(from)))
  const ruleGroups = (["must", "should", "avoid"] as const).map((strength) => ({
    strength, items: (brief[strength] ?? []).filter((rule) => matches(rule.from)),
  })).filter(({ items }) => items.length > 0)
  const checks = (brief.checks ?? []).filter((check) => matches(check.from))
  const disabled = (brief.disabled ?? []).filter((rule) => matches(rule.from))
  const visibleRule = ruleGroups.some(({ items }) => items.some((rule) => rule.rule_id === focusRule?.id))
  return <div className="brief-view">
    {chats.length > 0 && <div className="brief-recipients">
      <Panel title={t("chats")}><ul>{chats.map((chat) => <li className="plain-row" key={chat.id}>{chat.name} <span className="chip">{t(chat.clearance)}</span></li>)}</ul></Panel>
      <Panel title={t("keyMembers")}>{brief.to.some((person) => person.mention) ? <ul>
        {brief.to.filter((person) => person.mention).map((person) => <li className="plain-row directory-row" key={person.id}>
          <div><b>{person.name}</b> <span className="chip">{t(person.clearance)}</span>
            <div className="muted">{[nameOf(data.groups, person.via), person.group_role].filter(Boolean).join(" · ")}</div>
            {person.honorific && <div>{t("addressAs")} · {person.honorific}</div>}
          </div>
          <span className="chip">{t("mention")}</span>
        </li>)}
      </ul> : <p className="plain-row muted">{t("noData")}</p>}</Panel>
    </div>}
    {focusRule && !visibleRule && <SelectedRule rule={focusRule} data={data} />}
    <div className="section-heading mt-0">{t("layers")}<span>{t("layersSub")}</span></div>
    <div className="layers" role="group" aria-label={t("layers")}>
      {layers.map((layer, index) => <button type="button" key={layer.source || "no-channel"} disabled={!layer.source}
        className={`layer ${index === layers.length - 1 ? "specific" : ""}`} aria-pressed={!!layer.source && currentFilter === layer.source}
        title={layer.source || undefined} onClick={() => setFilter(currentFilter === layer.source ? "" : layer.source)}>
        <span>{layer.label}</span><b>{layer.value}</b>
      </button>)}
    </div>
    <div className="brief-grid">
      <div className="flex flex-col gap-5">
        <FormatPanel format={brief.format} />
        {brief.voice && <VoicePanel voice={brief.voice} data={data} />}
        <Panel title={t("knobs")}>
          {knobs.map(([key, knob]) => <div className="kv" key={key}>
            <span>{settingName(key)}</span>
            <div>{typeof knob.value === "number" && ["warmth", "formality", "directness"].includes(key) && <Meter value={knob.value} />}{settingValue(knob.value)}
              {knob.recipient && <small className="muted block">{t("recipient")} · {recipientName(data, knob.recipient)}</small>}
            </div>
            {knob.sources ? <div>{knob.sources.map(({ from, recipient }) => <div className="source" key={recipient}>
              {recipientName(data, recipient)} · <Source from={from} data={data} />
            </div>)}</div> : <Source from={knob.from} data={data} />}
          </div>)}
          {!knobs.length && <p className="plain-row">{t("noItems")}</p>}
        </Panel>
        <Panel title={t("trigger")}>
          {checks.map((check) => <div className="kv" key={check.rule_id}>
            <span title={check.rule_id}>{checkName(check.type)}</span><div>{check.params.value != null && settingValue(check.params.value)}</div>
            <Source from={check.from} data={data} />
          </div>)}
          {!checks.length && <p className="plain-row">{t("noItems")}</p>}
        </Panel>
      </div>
      <div>
        <ClearancePanel level={brief.disclosure.clearance} from={brief.disclosure.limited_by?.from}
          limitedBy={brief.disclosure.limited_by} withheld={brief.disclosure.withheld} categories={categories} data={data} />
        <Panel title={t("rules")}>
          {ruleGroups.map(({ strength, items }) => <div key={strength}>
            <h4 className="rule-group">{t(strength)} <span>{items.length}</span></h4>
            {items.map((rule) => <div key={rule.rule_id} className={`brief-rule ${rule.rule_id === focusRule?.id ? "focused-rule" : ""}`} id={`rule-${rule.rule_id}`}>
              <Badge strength={strength} /><RuleLine rule={rule} data={data} />
            </div>)}
          </div>)}
          {!ruleGroups.length && <p className="plain-row">{t("noItems")}</p>}
        </Panel>
        {disabled.length > 0 && <Fold title={`${t("disabled")} · ${disabled.length}`}>
          {disabled.map((rule) => <div className="plain-row" key={rule.rule_id}><RuleLine rule={rule} data={data} /></div>)}
        </Fold>}
        {brief.warnings?.map((warning) => <p key={warning} className="brief-warning">{briefWarning(warning, data, strings)}</p>)}
      </div>
    </div>
  </div>
}

function RuleLine({ rule, data }: { rule: RuleItem; data: Catalog }) {
  const { enforcement } = useStrings()
  return <div title={rule.rule_id}>{rule.text}<div className="rule-source">
    <Source from={rule.from} data={data} />
    {rule.enforcement?.length ? ` · ${rule.enforcement.map(enforcement).join(" + ")}` : null}
  </div></div>
}


function briefWarning(warning: string, data: Catalog, strings: Strings) {
  const { chinese, settingName, t } = strings
  if (!chinese) return warning
  const contact = (id: string) => nameOf(data.contacts, id)
  const source = (id: string) => labelSource(id, data, strings)
  const messages: [RegExp, (...values: string[]) => string][] = [
    [/^(\S+) has no role:/, (id) => `${contact(id)}没有角色。简报仅使用通用原则、场景、渠道和个人偏好。`],
    [/^(\S+) has several roles and none is primary: the last listed role \(([^)]+)\)/,
      (id, role) => `${contact(id)}有多个角色，但没有主角色。按列表最后一个角色（${nameOf(data.roles, role)}）处理。`],
    [/^(\S+) has no familiarity:/, (id) => `${contact(id)}的熟悉程度尚未记录，有需要时可向本人确认。`],
    [/^writing to the chat (\S+):/, (id) => `「${nameOf(data.groups, id)}」的简报已合并群策略和关键成员的要求。`],
    [/^recipients use different locales \(([^)]+)\)/, (locales) => `收件人的语言地区不同（${locales}）。建议按语言地区分别起草。`],
    [/^several recipients \([^)]+\):/, () => "各收件人的策略分别计算。风格限制取最严格、最正式的值，规则和审批要求合并。"],
    [/^(\S+) cannot disable (\S+): (must|should|avoid) rules are not overridable$/,
      (scope, rule, strength) => `${source(scope)}无法关闭 ${rule}。强度为「${t(strength as "must" | "should" | "avoid")}」的这条规则不可覆盖。`],
    [/^(\S+) cannot disable (\S+): it is set by the more specific layer (\S+)$/,
      (scope, rule, moreSpecific) => `${source(scope)}无法关闭 ${rule}，该规则由更具体的${source(moreSpecific)}设置。`],
    [/^quiet hours merged across recipients as a union of clock times: (.+)$/,
      (windows) => `已合并各收件人的免打扰时段（${windows}）。`],
    [/^knob (\S+) differs between recipients; using (\S+)'s value \(most formal\)$/,
      (key, id) => `收件人的「${settingName(key)}」设置不同，采用最正式的收件人（${contact(id)}）的设置。`],
  ]
  for (const [pattern, format] of messages) {
    const match = pattern.exec(warning)
    if (match) return format(...match.slice(1))
  }
  return "简报生成时有一条提示。可用 a2h brief get 查看原始提示。"
}

function FormatPanel({ format }: { format: MessageFormat }) {
  const { t } = useStrings()
  return <Panel title={t("messageFormat")}>
    <div className="plain-row muted">{format.advice}</div>
    <div className="kv"><span>{t("layout")}</span><span>{t(format.layout === "layered" ? "layered" : "plainLayout")}</span></div>
    {format.max_lines != null && <div className="kv"><span>{t(format.layout === "layered" ? "conclusionLines" : "visibleLines")}</span><span>{format.max_lines}</span></div>}
    {format.max_chars != null && <div className="kv"><span>{t(format.layout === "layered" ? "conclusionChars" : "visibleChars")}</span><span>{format.max_chars}</span></div>}
    {format.details_max_lines != null && <div className="kv"><span>{t("detailLineLimit")}</span><span>{format.details_max_lines}</span></div>}
    <div className="kv"><span>{t("identityMode")}</span><span>{t(format.identity === "as_user" ? "ghostwrittenMode" : "agentMode")}</span></div>
    <div className="kv"><span>{t("footer")}</span><span>{format.footer || t("noFooter")}</span></div>
    <div className="kv"><span>{t("capabilities")}</span><span className="directory-tags">
      {(["card", "collapsible", "footer", "markdown"] as const).filter((key) => format.capabilities[key]).map((key) =>
        <span className="chip" key={key}>{t(key)}</span>)}
      {!Object.values(format.capabilities).some(Boolean) && t("plainLayout")}
    </span></div>
  </Panel>
}
