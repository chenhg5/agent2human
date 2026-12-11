// The change log (GET /api/policy/versions): every change to the rules and
// people, when, what in words, where the user agreed (web, chat, command line),
// what warning they agreed to, and their own words. A trail, not proof.
import { useMemo } from "react"
import { useQuery } from "@tanstack/react-query"
import { ShieldCheck } from "lucide-react"
import { api } from "../api"
import { useStrings } from "../strings"
import { ErrorNotice } from "../components/common"
import { SaidQuote, ViaChip } from "../components/trail"
import { useContacts, useGroups, useRoles } from "./live"
import { usePlatformLabel } from "./platforms"

export type PolicyVersion = {
  id: string; created_at: string; source: string; via?: string; said?: string; consent?: string
  /** structured, when recorded: what was done, to which rule, where */
  action?: string; rule_id?: string; rule_text?: string; scope?: string; pack?: string
  /** in words, when the server says it: "turned off “…” (for all group chats)", and who/which layer */
  summary?: string; scope_name?: string
}

type P = (en: string, zh: string) => string

/** Commands as words, for versions recorded before the structured fields. */
const commands: Record<string, [string, string]> = {
  "rule add": ["Added a rule", "加了一条规矩"], "rule update": ["Changed a rule", "改了一条规矩"], "rule remove": ["Deleted a rule", "删了一条规矩"],
  "rule off": ["Turned a rule off", "关掉了一条规矩"], "rule on": ["Turned a rule back on", "重新打开了一条规矩"], "rule restore": ["Restored default rules", "恢复了默认规矩"],
  "contact add": ["Added a contact", "新建了联系人"], "contact update": ["Changed a contact", "改了联系人"], "contact delete": ["Deleted a contact", "删了联系人"],
  "contact merge": ["Merged two contacts", "合并了两个联系人"], "contact batch": ["Changed several people at once", "批量改了几个人"],
  "contact account set": ["Set an account", "设置了账号"], "contact account remove": ["Removed an account", "删了账号"],
  "group add": ["Added a chat", "新建了群"], "group update": ["Changed a chat", "改了群"], "group remove": ["Deleted a chat", "删了群"],
  "pack add": ["Made a rule pack", "新建了规矩包"], "pack update": ["Changed a rule pack", "改了规矩包"], "pack attach": ["Attached a rule pack", "挂上了规矩包"],
  "pack detach": ["Took a rule pack off", "拿下了规矩包"], "pack remove": ["Deleted a rule pack", "删了规矩包"],
  "knob set": ["Changed a setting", "改了一项设置"], "tag add": ["Added a tag", "加了标签"], "tag remove": ["Removed a tag", "删了标签"],
  "setup confirm": ["Confirmed the people from setup", "确认了导入的人"], "setup apply": ["Applied setup", "应用了导入"], setup: ["Applied setup", "应用了导入"],
  "tag update": ["Changed a tag", "改了标签"], "attribute define": ["Added an attribute", "加了一项属性"], "attribute remove": ["Removed an attribute", "删了一项属性"],
  "contact link": ["Linked a contact", "关联了联系人"], "contact unlink": ["Unlinked a contact", "取消了联系人关联"],
  "group account set": ["Set a chat's account", "设置了群的账号"], "group account remove": ["Removed a chat's account", "删了群的账号"],
  "group member add": ["Added someone to a chat", "把人加进了群"], "group member remove": ["Took someone out of a chat", "把人移出了群"],
  "sensitivity add": ["Added something sensitive", "加了一项敏感内容"], "sensitivity remove": ["Removed something sensitive", "删了一项敏感内容"],
  "format add": ["Made a message format", "新建了消息格式"], "format copy": ["Copied a message format", "复制了消息格式"],
  "format update": ["Changed a message format", "改了消息格式"], "format remove": ["Deleted a message format", "删了消息格式"],
  migration: ["Updated by an a2h upgrade", "a2h 升级时自动调整"],
}
const actions: Record<string, [string, string]> = {
  rule_add: ["Added", "加了"], rule_update: ["Changed", "改了"], rule_remove: ["Deleted", "删了"], rule_delete: ["Deleted", "删了"],
  rule_off: ["Turned off", "关掉了"], rule_on: ["Turned back on", "重新打开了"], rule_restore: ["Restored", "恢复了"],
}

/** A change in words: the structured fields when recorded (which rule, for whom), else the command. */
export function useDescribeChange() {
  const { phrasing } = useStrings()
  const contacts = useContacts(), groups = useGroups(), roles = useRoles()
  const audiences: Record<string, [string, string]> = { dm: ["all direct messages", "所有私聊"], group: ["all group chats", "所有群聊"], public: ["all public posts", "所有公开发布"] }
  const platformLabel = usePlatformLabel()
  const scopeName = (scope?: string) => {
    if (!scope || scope === "global") return phrasing("anywhere", "任何场合")
    const [kind, id] = scope.split(/:(.*)/s)
    if (kind === "audience" && audiences[id]) return phrasing(`for ${audiences[id][0]}`, `对${audiences[id][1]}`)
    if (kind === "platform" || kind === "channel") return phrasing(`on ${platformLabel(id)}`, `在 ${platformLabel(id)} 上`)
    const named = kind === "contact" ? contacts.data?.find((c) => c.id === id)?.name : kind === "group" ? groups.data?.find((g) => g.id === id)?.name : kind === "role" ? roles.data?.find((r) => r.id === id)?.name : undefined
    const kinds: Record<string, [string, string]> = { contact: ["for", "对"], group: ["in", "在群"], role: ["for the role", "对角色"], tag: ["for the tag", "对标签"],
      audience: ["for", "对"], platform: ["on", "在平台"], channel: ["on", "在平台"], pack: ["in the pack", "在规矩包"] }
    const k = kinds[kind]
    return k ? phrasing(`${k[0]} ${named ?? id}`, `${k[1]} ${named ?? id}`) : scope
  }
  const describe = (v: PolicyVersion) => {
    if (v.summary) return v.summary
    if (v.scope_name && v.action && actions[v.action] && v.rule_text) {
      const verb = phrasing(...actions[v.action])
      return phrasing(`${verb} “${v.rule_text}” (for ${v.scope_name})`, `${verb}『${v.rule_text}』（对${v.scope_name}）`)
    }
    if (v.action && actions[v.action]) {
      const verb = phrasing(...actions[v.action])
      return v.rule_text ? phrasing(`${verb} “${v.rule_text}” (${scopeName(v.scope)})`, `${verb}『${v.rule_text}』（${scopeName(v.scope)}）`) : phrasing(`${verb} a rule`, `${verb}一条规矩`)
    }
    const [origin, rest = ""] = v.source.split(/:(.*)/s)
    if (origin === "init") return phrasing("Started with the default rules", "用默认规矩开始")
    if (origin === "apply") { const file = rest.split(/[\\/]/).pop(); return phrasing(`Applied a policy file (${file})`, `导入了策略文件（${file}）`) }
    const known = (v.action && commands[v.action.replace(/_/g, " ")]) ?? commands[rest] ?? commands[v.source] ?? commands[origin]
    // never the internal command name: an unknown change still reads as a change
    const base = known ? phrasing(...known) : phrasing("Changed the rules", "改了规矩")
    const target = [v.pack && phrasing(`“${v.pack}”`, `「${v.pack}」`), v.scope && v.scope !== "global" && `(${scopeName(v.scope)})`].filter(Boolean).join(" ")
    return target ? `${base} ${target}` : base
  }
  return describe
}

export function ChangeLog() {
  const { phrasing, locale } = useStrings()
  const versions = useQuery({ queryKey: ["policy/versions?limit=200"], queryFn: ({ signal }) => api<PolicyVersion[]>("policy/versions?limit=200", signal) })
  const time = useMemo(() => new Intl.DateTimeFormat(locale, { timeStyle: "short" }), [locale])
  const day = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: "medium" }), [locale])
  const describe = useDescribeChange()
  const days: { label: string; items: PolicyVersion[] }[] = []
  for (const v of versions.data ?? []) {
    const label = day.format(new Date(v.created_at))
    if (days.at(-1)?.label === label) days.at(-1)!.items.push(v)
    else days.push({ label, items: [v] })
  }
  return <>
    <header className="layer-head"><div className="min-w-0"><h2>{phrasing("Change log", "改动记录")}</h2>
      <p className="layer-stats"><span className="muted">{phrasing("Every change to rules and people: when, what, where you agreed and in what words. A trail, not proof.",
        "每一次对规矩和人的改动：什么时候、改了什么、在哪儿同意的、原话。是记录，不是凭证。")}</span></p></div></header>
    {versions.error != null && <ErrorNotice error={versions.error} />}
    {versions.isSuccess && !versions.data.length && <p className="muted">{phrasing("No changes yet.", "还没有改动。")}</p>}
    {days.map((d) => <section className="panel change-day" key={d.label} aria-label={d.label}><h3>{d.label}</h3>
      <ol className="change-list">{d.items.map((v) => <li key={v.id} className={v.consent ? "consented" : ""}>
        <time dateTime={v.created_at}>{time.format(new Date(v.created_at))}</time>
        <div className="min-w-0">
          <p className="change-what">{describe(v)}<ViaChip via={v.via} /></p>
          {v.consent && <p className="change-consent"><ShieldCheck size={13} aria-hidden="true" />{phrasing("Agreed to: ", "同意了：")}{v.consent.replace(/^[a-z_]+: /gm, "")}</p>}
          <SaidQuote said={v.said} />
        </div>
      </li>)}</ol>
    </section>)}
  </>
}
