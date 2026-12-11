// §5 of the v0.5 design: where rules hang, a person's whole rule set, tags,
// and contact add/edit/delete, on mock data.
import { useState, type ReactNode } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import { Plus, Tag as TagIcon, Trash2, Users, X } from "lucide-react"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import * as mock from "./data"

export const kindNames: Record<mock.Kind, [string, string]> = {
  must: ["Must", "一定要"], better: ["Better to", "最好"], avoid: ["Try not to", "尽量别"], no_topic: ["Don't bring up", "不能谈"], approve: ["You check it first", "要你先过目"],
}
const layerType: Record<mock.Layer["type"], [string, string]> = {
  everyone: ["Everyone", "所有人"], role: ["Role", "角色"], tag: ["Tag", "标签"], group: ["Chat", "群"], person: ["Only for them", "只对 TA"],
}

function KindTag({ kind }: { kind: mock.Kind }) {
  const { phrasing } = useStrings()
  return <span className={`rule-tag ${kind}`}>{phrasing(...kindNames[kind])}</span>
}

function Modal({ open, onOpenChange, title, children, footer }: { open: boolean; onOpenChange: (o: boolean) => void; title: string; children: ReactNode; footer: ReactNode }) {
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

/** The rule form: one sentence, a kind, where it hangs, an optional why. */
export function AddRuleDialog({ lang, open, onOpenChange, scope }: { lang: mock.Lang; open: boolean; onOpenChange: (o: boolean) => void; scope: string }) {
  const { phrasing } = useStrings()
  const layers = mock.layers(lang)
  const [where, setWhere] = useState(scope)
  const [kind, setKind] = useState<mock.Kind>("must")
  const layer = layers.find((l) => l.scope === where)
  const names = Object.fromEntries(mock.people(lang).map((p) => [p.id, p.name]))
  return <Modal open={open} onOpenChange={onOpenChange} title={phrasing("Add a rule", "加一条规矩")} footer={<>
    <Button onClick={() => onOpenChange(false)}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" onClick={() => onOpenChange(false)}>{phrasing("Add", "加上")}</Button></>}>
    <label className="edit-field"><span>{phrasing("In one sentence", "一句话")}</span>
      <input autoFocus defaultValue={phrasing("Don't mention the delay before Friday's review.", "周五评审前不提延期的事。")} /></label>
    <div className="edit-field"><span>{phrasing("Kind", "类型")}</span>
      <div className="segments kind-choice" role="radiogroup" aria-label={phrasing("Kind", "类型")}>
        {(Object.keys(kindNames) as mock.Kind[]).map((k) => <Button key={k} role="radio" aria-checked={kind === k} aria-pressed={kind === k} onClick={() => setKind(k)}>{phrasing(...kindNames[k])}</Button>)}
      </div></div>
    <label className="edit-field"><span>{phrasing("Applies to", "挂在哪")}</span>
      <select value={where} onChange={(e) => setWhere(e.target.value)}>
        {layers.map((l) => <option key={l.scope} value={l.scope}>{phrasing(...layerType[l.type])} · {l.name}</option>)}
        <option value="contact:c_zhang">{phrasing("Only for them", "只对 TA")} · {names.c_zhang}</option>
      </select></label>
    <label className="edit-field"><span>{phrasing("Why (optional)", "为什么（可选）")}</span><input placeholder={phrasing("Helps you remember later", "以后回头看时有用")} /></label>
    {layer && layer.type !== "person" && <div className="notice impact" role="note"><Users size={15} /><div>
      <b>{phrasing(`Affects ${layer.members.length} ${layer.members.length === 1 ? "person" : "people"}`, `会影响 ${layer.members.length} 个人`)}</b>
      <div>{layer.members.map((id) => names[id]).join(phrasing(", ", "、"))}</div></div></div>}
    <p className="field-hint muted">{phrasing("a2h works out by itself whether a rule can be checked automatically (words, length) or needs a read for tone.",
      "能不能自动检查（关键词、长度）由 a2h 自己判断，不用你选。")}</p>
  </Modal>
}

/** A person's whole rule set, by where each rule comes from. */
export function AllRules({ lang, person }: { lang: mock.Lang; person: mock.Person }) {
  const { phrasing } = useStrings()
  const data = mock.personRules(lang, person.id)
  const [adding, setAdding] = useState<string>()
  return <section className="panel all-rules" aria-labelledby="all-rules">
    <h3 id="all-rules">{phrasing(`All rules for ${person.name}`, `${person.name}的全部规矩`)}<span className="muted">{phrasing("by where they come from", "按来源")}</span></h3>
    {data.groups.map((group) => <div className="rule-source-group" key={group.scope}>
      <div className="rule-source-head"><span className={`source-kind ${group.type}`}>{phrasing(...layerType[group.type])}</span>
        {group.type !== "everyone" && group.type !== "person" && <b>{group.name}</b>}
        <Button className="subtle ml-auto" onClick={() => setAdding(group.scope)}><Plus size={13} />{phrasing("Add", "加一条")}</Button></div>
      {group.rules.map((rule) => <div className={`rule-row ${rule.status}`} key={rule.id}>
        <KindTag kind={rule.kind} /><span>{rule.text}</span>
        {rule.status === "overridden" && <small>{phrasing(`Overridden by “${rule.by}”`, `被「${rule.by}」覆盖`)}</small>}
        {rule.status === "off" && <small className="off-mark">{phrasing("Turned off for them", "对 TA 关掉了")}</small>}
        {rule.status === "on" && group.type !== "person" && <Button className="subtle rule-off">{phrasing("Turn off for them", "对 TA 关掉")}</Button>}
      </div>)}
      {!group.rules.length && <p className="rule-row muted">{phrasing("Nothing here yet.", "还没有。")}</p>}
    </div>)}
    <div className="rule-source-group"><div className="rule-source-head"><b>{phrasing("Settings", "设置")}</b></div>
      {data.settings.map((s) => <div className="kv" key={s.name}><span>{s.name}</span><span>{s.value}</span><small className="muted">{s.from}</small></div>)}
    </div>
    {adding && <AddRuleDialog lang={lang} open onOpenChange={(o) => !o && setAdding(undefined)} scope={adding} />}
  </section>
}

/** The rules page, organized by where rules hang. */
export function RulesByLayer({ lang, extra }: { lang: mock.Lang; extra: ReactNode }) {
  const { phrasing } = useStrings()
  const layers = mock.layers(lang)
  const [current, setCurrent] = useState("global")
  const [adding, setAdding] = useState(false)
  const [tags, setTags] = useState(false)
  const active = layers.find((l) => l.scope === current)
  const names = Object.fromEntries(mock.people(lang).map((p) => [p.id, p.name]))
  return <div className="contacts-view">
    <div className="contact-list">
      <div className="list-body layer-list">
        {(["everyone", "role", "tag", "group"] as const).map((type) => <section key={type}>
          <h2 className="nav-group">{phrasing(...layerType[type])}{type === "tag" && <button type="button" className="link-button" onClick={() => setTags(true)}>{phrasing("Manage", "管理")}</button>}</h2>
          {layers.filter((l) => l.type === type).map((l) => <button type="button" key={l.scope} className="contact-row" aria-current={l.scope === current} onClick={() => setCurrent(l.scope)}>
            <span className="min-w-0"><b>{l.name}</b><small>{phrasing(`${l.rules.length} rules · affects ${l.members.length}`, `${l.rules.length} 条 · 影响 ${l.members.length} 人`)}</small></span>
          </button>)}
        </section>)}
        <section><h2 className="nav-group">{phrasing("More", "更多")}</h2>
          <button type="button" className="contact-row" aria-current={current === "more"} onClick={() => setCurrent("more")}><span><b>{phrasing("Topics, signing, format", "不能说的事、署名、格式")}</b><small>{phrasing("Also familiarity, channel and language layers", "还有熟悉程度、渠道、语言这几层")}</small></span></button>
        </section>
      </div>
    </div>
    <div className="contact-detail">
      {active ? <>
        <header className="layer-head"><div><span className={`source-kind ${active.type}`}>{phrasing(...layerType[active.type])}</span><h2>{active.name}</h2>
          <p className="muted">{phrasing(`Affects ${active.members.length}: `, `影响 ${active.members.length} 人：`)}{active.members.map((id) => names[id]).join(phrasing(", ", "、"))}</p></div>
          <Button className="primary ml-auto" onClick={() => setAdding(true)}><Plus size={14} />{phrasing("Add a rule", "加一条")}</Button></header>
        <section className="panel">{active.rules.map((r) => <div className="rule-row" key={r.id}><KindTag kind={r.kind} /><span>{r.text}</span>
          <Button className="subtle ml-auto">{phrasing("Edit", "改")}</Button></div>)}
          {!active.rules.length && <p className="rule-row muted">{phrasing("No rules here yet.", "这里还没有规矩。")}</p>}</section>
      </> : extra}
    </div>
    {adding && <AddRuleDialog lang={lang} open onOpenChange={setAdding} scope={current} />}
    <Modal open={tags} onOpenChange={setTags} title={phrasing("Tags", "标签")} footer={<Button className="primary" onClick={() => setTags(false)}>{phrasing("Done", "完成")}</Button>}>
      <div className="tag-manage">{layers.filter((l) => l.type === "tag").map((l) => <div className="kv" key={l.scope}>
        <span className="chip"><TagIcon size={11} />{l.name}</span>
        <small className="muted">{phrasing(`${l.members.length} people · ${l.rules.length} rules`, `${l.members.length} 人 · ${l.rules.length} 条规矩`)}</small>
        <span className="flex gap-1"><Button className="subtle">{phrasing("Rename", "改名")}</Button><Button className="subtle">{phrasing("Members", "成员")}</Button>
          <Button className="subtle" aria-label={phrasing(`Delete ${l.name}`, `删除${l.name}`)}><Trash2 size={13} /></Button></span>
      </div>)}</div>
      <p className="notice impact"><Trash2 size={15} /><span>{phrasing("Deleting “Payments project” takes the tag off 4 people and deletes its 1 rule.", "删除「支付项目」会让 4 个人失去这个标签，它的 1 条规矩一起删除。")}</span></p>
      <div className="example-form"><input aria-label={phrasing("New tag", "新标签")} placeholder={phrasing("New tag", "新标签")} /><Button><Plus size={14} />{phrasing("Add", "新建")}</Button></div>
    </Modal>
  </div>
}

/** Shown when people are selected in the list. */
export function BatchBar({ count, onClear }: { count: number; onClear: () => void }) {
  const { phrasing } = useStrings()
  return <div className="batch-bar" role="toolbar" aria-label={phrasing("Selected people", "已选的人")}>
    <b>{phrasing(`${count} selected`, `已选 ${count} 人`)}</b>
    <Button className="subtle"><TagIcon size={13} />{phrasing("Add tag", "加标签")}</Button>
    <Button className="subtle">{phrasing("Remove tag", "去掉标签")}</Button>
    <Button className="subtle">{phrasing("Set role", "设角色")}</Button>
    <Button className="icon-button ml-auto" aria-label={phrasing("Clear selection", "取消选择")} onClick={onClear}><X size={14} /></Button>
  </div>
}

export function NewContactDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { phrasing } = useStrings()
  return <Modal open={open} onOpenChange={onOpenChange} title={phrasing("New contact", "新建联系人")} footer={<>
    <Button onClick={() => onOpenChange(false)}>{phrasing("Cancel", "取消")}</Button><Button className="primary" onClick={() => onOpenChange(false)}>{phrasing("Create", "创建")}</Button></>}>
    <label className="edit-field"><span>{phrasing("Name", "名字")} *</span><input autoFocus defaultValue={phrasing("Morgan Diaz", "周工")} /></label>
    <label className="edit-field"><span>{phrasing("Call them", "称呼")}</span><input defaultValue={phrasing("Morgan", "周工")} /></label>
    <div className="edit-field"><span>{phrasing("Role", "角色")}</span><span className="directory-tags"><span className="chip">{phrasing("Peer", "平级")}</span></span></div>
    <div className="edit-field"><span>{phrasing("Tags", "标签")}</span><span className="directory-tags"><span className="chip">{phrasing("Payments project", "支付项目")}</span><span className="chip muted">+</span></span></div>
    <div className="edit-field"><span>{phrasing("How well you know them", "熟悉程度")}</span><span className="directory-tags"><span className="chip">{phrasing("Know a little", "认识")}</span></span></div>
    <div className="edit-field accounts-field"><span>{phrasing("Accounts", "账号")}</span><div className="account-rows">
      {[[phrasing("Lark", "飞书"), "ou_example_zhou", true], ["Slack", "U0EXAMPLE5", false], [phrasing("Email", "邮箱"), "zhou@example.com", false]].map(([platform, value, primary]) =>
        <div className="account-row" key={String(platform)}><span className="chip">{platform}</span><input defaultValue={String(value)} aria-label={String(platform)} />
          <label className="primary-account"><input type="radio" name="primary" defaultChecked={!!primary} />{phrasing("Main", "主账号")}</label></div>)}
      <Button className="subtle"><Plus size={13} />{phrasing("Add an account", "加一个账号")}</Button>
    </div></div>
  </Modal>
}

export function DeleteDialog({ name, open, onOpenChange }: { name: string; open: boolean; onOpenChange: (o: boolean) => void }) {
  const { phrasing } = useStrings()
  return <Modal open={open} onOpenChange={onOpenChange} title={phrasing(`Delete ${name}?`, `删除${name}？`)} footer={<>
    <Button onClick={() => onOpenChange(false)}>{phrasing("Keep", "不删了")}</Button><Button className="danger" onClick={() => onOpenChange(false)}><Trash2 size={14} />{phrasing("Delete", "删除")}</Button></>}>
    <ul className="delete-effects">
      <li>{phrasing("The 2 rules only for them are deleted too.", "只对 TA 的 2 条规矩会一起删除。")}</li>
      <li>{phrasing("Their accounts, tags and group memberships go with them.", "TA 的账号、标签和所在群的成员关系一起去掉。")}</li>
      <li>{phrasing("Message records stay.", "消息记录保留。")}</li>
    </ul>
  </Modal>
}
