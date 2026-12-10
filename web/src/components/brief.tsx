import { useState } from "react"
import { type Brief, type Rule, type RuleItem } from "../api"
import { checkName, enforcement, phrasing, settingName, settingValue, t } from "../strings"
import { type Catalog, Empty, nameOf, Source } from "./common"
import { Badge, Fold, Panel } from "./ui"

function Meter({ value }: { value: number }) {
  return <span className="meter" aria-hidden="true">{Array.from({ length: 5 }, (_, i) => <i key={i} className={i < value ? "filled" : ""} />)}</span>
}

function SelectedRule({ rule, data }: { rule: Rule; data: Catalog }) {
  return <Panel className="selected-rule" title={t("rules")}>
    <div className="brief-rule focused-rule" id={`rule-${rule.id}`}>
      <Badge strength={rule.strength} /><RuleLine rule={{ rule_id: rule.id, text: rule.statement, from: rule.scope, enforcement: rule.enforcement }} data={data} />
    </div>
  </Panel>
}

export function BriefView({ brief, data, focusRule }: { brief?: Brief; data: Catalog; focusRule?: Rule }) {
  const [filter, setFilter] = useState("")
  if (!brief) return focusRule ? <div className="brief-view"><SelectedRule rule={focusRule} data={data} /></div> : <Empty>{t("noSelection")}</Empty>
  const chains = new Set(brief.to.flatMap((recipient) =>
    recipient.roles.flatMap((role) => data.roles.find((r) => r.id === role)?.chain ?? [role])))
  const locales = new Set([brief.locale, ...brief.to.map((recipient) => recipient.locale)])
  const layers = [
    { source: "global", label: t("global"), value: phrasing("All recipients", "全部收件人") },
    ...[...locales].filter(Boolean).map((locale) => ({ source: `locale:${locale}`, label: t("locale"), value: locale })),
    ...[...chains].map((role) => ({ source: `role:${role}`, label: t("role"), value: nameOf(data.roles, role) })),
    { source: `scenario:${brief.scenario.id}`, label: t("scenario"), value: brief.scenario.name },
    { source: brief.channel ? `channel:${brief.channel.id}` : "", label: t("channel"), value: brief.channel?.name ?? t("noChannel") },
    ...brief.to.map((contact) => ({ source: `contact:${contact.id}`, label: t("person"), value: contact.name })),
  ]
  const currentFilter = layers.some((item) => item.source === filter) ? filter : ""
  const matches = (source: string) => !currentFilter || source === currentFilter
  const knobs = Object.entries(brief.knobs).filter(([, knob]) => matches(knob.from))
  const ruleGroups = (["must", "should", "avoid"] as const).map((strength) => ({
    strength, items: (brief[strength] ?? []).filter((rule) => matches(rule.from)),
  })).filter(({ items }) => items.length > 0)
  const checks = (brief.checks ?? []).filter((check) => matches(check.from))
  const disabled = (brief.disabled ?? []).filter((rule) => matches(rule.from))
  const visibleRule = ruleGroups.some(({ items }) => items.some((rule) => rule.rule_id === focusRule?.id))
  return <div className="brief-view">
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
        <Panel title={t("knobs")}>
          {knobs.map(([key, knob]) => <div className="kv" key={key}>
            <span>{settingName(key)}</span>
            <div>{typeof knob.value === "number" && ["warmth", "formality", "directness"].includes(key) && <Meter value={knob.value} />}{settingValue(knob.value)}
              {knob.recipient && <small className="muted block">{t("recipient")} · {nameOf(data.contacts, knob.recipient)}</small>}
            </div>
            <Source from={knob.from} data={data} />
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
        {brief.warnings?.map((warning) => <p key={warning} className="brief-warning">{warning}</p>)}
      </div>
    </div>
  </div>
}

function RuleLine({ rule, data }: { rule: RuleItem; data: Catalog }) {
  return <div title={rule.rule_id}>{rule.text}<div className="rule-source">
    <Source from={rule.from} data={data} />
    {rule.enforcement?.length ? ` · ${rule.enforcement.map(enforcement).join(" + ")}` : null}
  </div></div>
}
