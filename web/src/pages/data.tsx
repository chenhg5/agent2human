// Settings → Data (docs/api.md, backups and policy files): export and import the rules,
// download a whole backup and restore one. Imports and restores are previewed first and
// change nothing until confirmed. Loaded on demand with the settings dialog.
import { useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { AlertTriangle, Archive, Download, FileUp, RotateCcw, Upload } from "lucide-react"
import { RequestError, SESSION_EXPIRED, type BackupCounts, type Change, type PolicyPreview, type RestoreResult } from "../api"
import { useStrings } from "../strings"
import { Button } from "../components/ui"
import { ErrorNotice } from "../components/common"
import { useContacts, useGroups, useRoles, useAllRules, usePacks } from "./live"
import { useFormats } from "./formats"

/** Sends a file as the request body; errors come back as RequestError like every other call. */
async function upload<T>(path: string, file: File): Promise<T> {
  const response = await fetch(`/api/${path}${path.includes("?") ? "&" : "?"}name=${encodeURIComponent(file.name)}`, {
    method: "POST", body: file, credentials: "same-origin", cache: "no-store",
    headers: { "Content-Type": file.type || "application/octet-stream" },
  })
  const result = await response.json().catch(() => ({}))
  if (response.status === 401 && result.error === "session_required") dispatchEvent(new Event(SESSION_EXPIRED))
  if (!response.ok) throw new RequestError(result.error ?? `http_${response.status}`, result.message ?? response.statusText, result.suggestion ?? "", result.details)
  return result as T
}

const kinds: Record<string, [string, string]> = {
  contact: ["Contact", "联系人"], group: ["Chat", "群"], role: ["Role", "角色"], tag: ["Tag", "标签"], rule: ["Rule", "规矩"], format: ["Message format", "消息格式"],
  pack: ["Rule pack", "规矩包"], platform: ["Platform", "平台"], audience: ["Audience", "对象"], knobs: ["Settings", "设置"], global: ["Settings for everyone", "任何场合的设置"],
  attribute: ["Attribute", "属性"], sensitivity: ["Something sensitive", "敏感内容"], familiarity: ["Familiarity", "熟悉程度"], locale: ["Language", "语言"],
  scenario: ["Removed scenario", "已去掉的场景"], policy: ["Policy", "规矩文件"],
}
const ops: Record<string, [string, string]> = { create: ["Adds", "新增"], update: ["Changes", "修改"], delete: ["Deletes", "删除"], remove: ["Deletes", "删除"] }
const fieldNames: Record<string, [string, string]> = {
  name: ["name", "名字"], title: ["title", "职位"], org: ["organization", "公司"], knobs: ["settings", "说话方式和署名"], roles: ["roles", "角色"], tags: ["tags", "标签"],
  notes: ["notes", "备注"], aliases: ["other names", "别名"], responsibilities: ["responsibilities", "职责"], accounts: ["accounts", "账号"], identities: ["identities", "身份"],
  familiarity: ["familiarity", "熟悉程度"], reports_to: ["reports to", "汇报对象"], locale: ["language", "语言地区"], statement: ["wording", "内容"], text: ["wording", "内容"],
  strength: ["kind", "类型"], kind: ["kind", "类型"], scope: ["where it applies", "挂在哪"], why: ["why", "原因"], slots: ["parts", "格子"], look: ["look", "样子"], example: ["example", "示例"],
  members: ["members", "成员"], description: ["description", "说明"], disable_rules: ["rules turned off", "关掉的规矩"], enabled: ["on or off", "开关"], scopes: ["where it is attached", "挂在哪"],
  check: ["automatic check", "自动检查"], when: ["when it applies", "什么时候适用"], exception_of: ["exception", "例外"], purpose: ["purpose", "用途"], clearance: ["what they may know", "能知道到哪一级"],
}
const countNames: [keyof BackupCounts, [string, string]][] = [
  ["contacts", ["People", "联系人"]], ["groups", ["Chats", "群"]], ["rules", ["Rules", "规矩"]], ["formats", ["Message formats", "消息格式"]],
  ["messages", ["Messages", "消息记录"]], ["approvals", ["Drafts you checked", "过目记录"]], ["voice_examples", ["Voice examples", "口吻样本"]],
  ["voice_corrections", ["Voice corrections", "你改过的说法"]], ["checks", ["Checks", "检查记录"]], ["policy_versions", ["Rule versions", "规矩版本"]],
]

/** Names of what a file adds, read from the file itself: "- id: x" items with a name or statement (YAML), or objects (JSON). */
function namesIn(text: string): Map<string, string> {
  const out = new Map<string, string>()
  try {
    const walk = (v: unknown) => {
      if (Array.isArray(v)) v.forEach(walk)
      else if (v && typeof v === "object") {
        const o = v as Record<string, unknown>
        const label = o.name ?? o.statement ?? o.text
        if (typeof o.id === "string" && typeof label === "string") out.set(o.id, label)
        Object.values(o).forEach(walk)
      }
    }
    walk(JSON.parse(text))
    return out
  } catch { /* YAML */ }
  const lines = text.split("\n")
  lines.forEach((line, i) => {
    const m = line.match(/^(\s*)- id:\s*["']?([^"'\s#]+)/)
    if (!m) return
    const inner = m[1].length + 2
    for (let j = i + 1; j < lines.length && j < i + 40; j++) {
      const l = lines[j], indent = l.search(/\S/)
      if (indent >= 0 && indent < inner) break
      const f = indent === inner && l.match(/^\s*(name|statement|text):\s*["']?(.*?)["']?\s*$/)
      if (f && f[2]) { out.set(m[2], f[2]); break }
    }
  })
  return out
}

function useNameOf() {
  const contacts = useContacts(), groups = useGroups(), roles = useRoles(), rules = useAllRules(), formats = useFormats(), packs = usePacks()
  return (kind: string, target: string, fromFile: Map<string, string>) => {
    const id = target.replace(/^[a-z_]+:/, "")
    const known = kind === "contact" ? contacts.data?.find((c) => c.id === id)?.name : kind === "group" ? groups.data?.find((g) => g.id === id)?.name
      : kind === "role" ? roles.data?.find((r) => r.id === id)?.name : kind === "rule" ? rules.data?.find((r) => r.id === id)?.text
      : kind === "format" ? formats.data?.find((f) => f.id === id)?.name : kind === "pack" ? packs.data?.find((p) => p.id === id)?.name
      : kind === "tag" || kind === "platform" ? id : undefined
    return fromFile.get(id) ?? known
  }
}

const plain = (w: string) => w.replace(/^[a-z_]+: /, "")
const isGhostwriting = (w: string) => /^identity_as_user/.test(w)

export function DataSection() {
  const { phrasing } = useStrings()
  return <section className="panel data-section" aria-labelledby="data-title">
    <h3 id="data-title">{phrasing("Data", "数据")}</h3>
    <div className="data-row">
      <div><b>{phrasing("Export the rules", "导出规矩")}</b>
        <p className="muted">{phrasing("People, chats, roles, tags, rules, settings, message formats and rule packs, in one file you can keep or move. Not included: photos, voice examples and the message log.",
          "人、群、角色、标签、规矩、设置、消息格式和规矩包，存成一个文件，可以留底或搬到别处。不包含：头像、口吻样本和消息记录。")}</p></div>
      <div className="data-actions"><a className="btn primary" href="/api/policy/export?format=yaml" download><Download size={14} />{phrasing("Download (YAML)", "下载 YAML")}</a>
        <a className="btn subtle" href="/api/policy/export?format=json" download>JSON</a></div>
    </div>
    <ImportPolicy />
    <div className="data-row">
      <div><b>{phrasing("Download a backup", "下载备份")}</b>
        <p className="muted">{phrasing("Everything: the rules, the message log, voice examples and photos. No keys or passwords are in it. Keep it yourself and don't send it to anyone.",
          "全部数据：规矩、消息记录、口吻样本和头像。里面没有任何密钥。请自己保管，不要发给别人。")}</p></div>
      <div className="data-actions"><a className="btn" href="/api/backup" download><Archive size={14} />{phrasing("Download backup", "下载备份")}</a></div>
    </div>
    <RestoreBackup />
  </section>
}

function ImportPolicy() {
  const { phrasing } = useStrings()
  const client = useQueryClient()
  const nameOf = useNameOf()
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File>()
  const [names, setNames] = useState<Map<string, string>>(new Map())
  const [preview, setPreview] = useState<PolicyPreview>()
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)
  const [error, setError] = useState<unknown>()
  const reset = () => { setFile(undefined); setPreview(undefined); setError(undefined) }
  const pick = async (f?: File) => {
    if (!f) return
    reset(); setDone(false); setFile(f); setBusy(true)
    try { setNames(namesIn(await f.text())); setPreview(await upload<PolicyPreview>("policy/preview", f)) } catch (e) { setError(e) } finally { setBusy(false) }
  }
  const apply = async () => {
    if (!file) return
    setBusy(true); setError(undefined)
    try { await upload("policy/apply?confirm=1", file); await client.invalidateQueries(); reset(); setDone(true) } catch (e) { setError(e) } finally { setBusy(false) }
  }
  const warnings = [...(preview?.apply.warnings ?? []), ...(preview?.validate.warnings ?? [])]
  const ghost = warnings.filter(isGhostwriting), other = warnings.filter((w) => !isGhostwriting(w))
  const changes = preview?.apply.changes ?? []
  const describe = (c: Change) => {
    const kind = phrasing(...(kinds[c.kind] ?? ["Item", "一项"]))
    const name = nameOf(c.kind, c.target, names)
    const fields = (c.fields ?? []).map((f) => phrasing(...(fieldNames[f] ?? ["other details", "其他内容"])))
    return { op: phrasing(...(ops[c.op] ?? ["Changes", "修改"])), what: name ? phrasing(`${kind} “${name}”`, `${kind}「${name}」`) : kind,
      fields: c.op === "update" && fields.length ? phrasing(`: ${[...new Set(fields)].join(", ")}`, `：${[...new Set(fields)].join("、")}`) : "" }
  }
  return <div className="data-row data-flow">
    <div><b>{phrasing("Import rules", "导入规矩")}</b>
      <p className="muted">{phrasing("Pick a rules file (YAML or JSON, up to 4 MB). You see what it would change first; nothing changes until you confirm.",
        "选一个规矩文件（YAML 或 JSON，最大 4 MB）。先列出会改什么，你确认之前什么都不会变。")}</p></div>
    <div className="data-actions">
      <Button disabled={busy} onClick={() => input.current?.click()}><FileUp size={14} />{phrasing("Choose a file…", "选文件…")}</Button>
      <input ref={input} type="file" hidden accept=".yaml,.yml,.json,application/json,application/yaml,text/yaml" aria-label={phrasing("Rules file", "规矩文件")}
        onChange={(e) => { void pick(e.target.files?.[0]); e.target.value = "" }} /></div>
    {done && <p className="notice data-done" role="status">{phrasing("Imported. The pages show the new rules.", "已导入，页面已经按新规矩显示。")}</p>}
    {error != null && <div className="data-preview"><ImportError error={error} /></div>}
    {preview && file && <div className="data-preview" role="region" aria-label={phrasing("What the import would change", "导入会改什么")}>
      <p className="data-file"><b>{file.name}</b>{!preview.apply.changed ? <span className="muted">{phrasing(" · nothing would change", " · 不会有任何改动")}</span>
        : <span className="muted"> · {[["create", "Adds", "新增"], ["update", "Changes", "修改"], ["delete", "Deletes", "删除"]].map(([k, en, zh]) => phrasing(`${en} ${preview.apply.summary[k] ?? 0}`, `${zh} ${preview.apply.summary[k] ?? 0}`)).join(" · ")}</span>}</p>
      {ghost.length > 0 && <div className="notice data-ghost" role="alert"><AlertTriangle size={15} aria-hidden="true" /><div>
        <b>{phrasing("This file turns on writing in your voice", "这个文件会打开「用你的口吻发」")}</b>
        <ul>{ghost.map((w) => <li key={w}>{plain(w)}</li>)}</ul></div></div>}
      {changes.length > 0 && <ul className="data-changes">{changes.slice(0, 60).map((c, i) => { const d = describe(c)
        return <li key={i} className={`change-${c.op}`}><span className="data-op">{d.op}</span><span>{d.what}<span className="muted">{d.fields}</span></span></li> })}
        {changes.length > 60 && <li className="muted">{phrasing(`and ${changes.length - 60} more`, `还有 ${changes.length - 60} 项`)}</li>}</ul>}
      {other.length > 0 && <ul className="data-warnings muted">{other.map((w) => <li key={w}>{plain(w)}</li>)}</ul>}
      <div className="data-confirm">
        <Button className={ghost.length ? "danger" : "primary"} disabled={busy || !preview.apply.changed} onClick={() => void apply()}><Upload size={14} />
          {ghost.length ? phrasing("Import, including writing in my voice", "确认导入（包括用我的口吻发）") : phrasing("Import these changes", "导入这些改动")}</Button>
        <Button className="subtle" disabled={busy} onClick={reset}>{phrasing("Cancel", "取消")}</Button></div>
    </div>}
  </div>
}

function ImportError({ error }: { error: unknown }) {
  const { phrasing } = useStrings()
  if (error instanceof RequestError && error.code === "upload_too_large")
    return <p className="notice" role="alert">{phrasing("That file is too large. A rules file is at most 4 MB and a backup at most 1 GB.", "文件太大了。规矩文件最大 4 MB，备份最大 1 GB。")}</p>
  if (error instanceof RequestError && error.code === "invalid_policy") {
    const problems = (error.details as { problems?: { line?: number; message: string }[] } | undefined)?.problems ?? []
    return <div className="notice" role="alert"><div><b>{phrasing("This isn't a rules file a2h can read.", "这不是 a2h 能读的规矩文件。")}</b>
      <ul>{problems.slice(0, 5).map((p, i) => <li key={i}>{p.line ? phrasing(`Line ${p.line}: `, `第 ${p.line} 行：`) : ""}{p.message}</li>)}</ul></div></div>
  }
  if (error instanceof RequestError && error.code === "backup_too_new")
    return <p className="notice" role="alert">{phrasing("This backup was made by a newer a2h. Update a2h first (tell your agent “update a2h”), then restore it.", "这份备份是更新版本的 a2h 做的。请先更新 a2h（在对话里跟 agent 说「更新 a2h」），再恢复。")}</p>
  if (error instanceof RequestError && /^invalid_backup|backup_/.test(error.code))
    return <p className="notice" role="alert">{phrasing("This isn't an a2h backup, or it is damaged. ", "这不是 a2h 的备份，或者文件已损坏。")}<span className="muted">{error.message}</span></p>
  return <ErrorNotice error={error} />
}

function RestoreBackup() {
  const { phrasing, locale } = useStrings()
  const client = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File>()
  const [preview, setPreview] = useState<RestoreResult>()
  const [sure, setSure] = useState(false)
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState<RestoreResult>()
  const [error, setError] = useState<unknown>()
  const reset = () => { setFile(undefined); setPreview(undefined); setSure(false); setError(undefined) }
  const pick = async (f?: File) => {
    if (!f) return
    reset(); setDone(undefined); setFile(f); setBusy(true)
    try { setPreview(await upload<RestoreResult>("backup/preview", f)) } catch (e) { setError(e) } finally { setBusy(false) }
  }
  const restore = async () => {
    if (!file || !sure) return
    setBusy(true); setError(undefined)
    try { const r = await upload<RestoreResult>("backup/restore?confirm=1", file); reset(); setDone(r); await client.invalidateQueries() } catch (e) { setError(e) } finally { setBusy(false) }
  }
  const when = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" })
  return <div className="data-row data-flow">
    <div><b>{phrasing("Restore a backup", "恢复备份")}</b>
      <p className="muted">{phrasing("Replaces all of the current data with a backup. You see what is in it first.", "用备份把当前数据整个替换掉。会先给你看备份里有什么。")}</p></div>
    <div className="data-actions">
      <Button disabled={busy} onClick={() => input.current?.click()}><RotateCcw size={14} />{phrasing("Choose a backup…", "选备份文件…")}</Button>
      <input ref={input} type="file" hidden accept=".gz,.tgz,application/gzip" aria-label={phrasing("Backup file", "备份文件")}
        onChange={(e) => { void pick(e.target.files?.[0]); e.target.value = "" }} /></div>
    {done && <p className="notice data-done" role="status">{phrasing("Restored. ", "已恢复。")}
      {done.auto_backup && <>{phrasing("Your data from before is saved at ", "恢复前的数据另存在：")}<code>{done.auto_backup}</code></>}</p>}
    {error != null && <div className="data-preview"><ImportError error={error} /></div>}
    {preview && file && <div className="data-preview" role="region" aria-label={phrasing("What the backup holds", "备份里有什么")}>
      <p className="data-file"><b>{file.name}</b><span className="muted"> · {phrasing(`made ${when.format(new Date(preview.manifest.created_at))} by a2h ${preview.manifest.a2h_version}`,
        `${when.format(new Date(preview.manifest.created_at))} 由 a2h ${preview.manifest.a2h_version} 做的`)}{preview.migrated ? phrasing(" · it will be upgraded", " · 恢复时会自动升级") : ""}</span></p>
      <table className="data-counts"><thead><tr><th scope="col"></th><th scope="col">{phrasing("In the backup", "备份里")}</th><th scope="col">{phrasing("Now", "现在")}</th></tr></thead>
        <tbody>{countNames.filter(([k]) => preview.backup[k] !== undefined || preview.current?.[k] !== undefined).map(([k, label]) => <tr key={k}>
          <th scope="row">{phrasing(...label)}</th><td>{preview.backup[k] ?? 0}</td><td className={(preview.current?.[k] ?? 0) !== (preview.backup[k] ?? 0) ? "differs" : ""}>{preview.current?.[k] ?? 0}</td></tr>)}
          <tr><th scope="row">{phrasing("Photos", "头像")}</th><td>{preview.manifest.avatars}</td><td /></tr></tbody></table>
      <div className="notice data-ghost" role="note"><AlertTriangle size={15} aria-hidden="true" /><div>
        <b>{phrasing("This replaces all of the current data.", "会整个替换当前数据。")}</b>
        <span>{phrasing(" Before replacing, a2h saves a copy of the current data automatically.", "替换前会自动另存一份当前数据。")}</span></div></div>
      <label className="data-sure"><input type="checkbox" checked={sure} onChange={(e) => setSure(e.target.checked)} />
        {phrasing("I understand the current data will be replaced by this backup", "我知道当前数据会被这份备份替换")}</label>
      <div className="data-confirm">
        <Button className="danger" disabled={busy || !sure} onClick={() => void restore()}><RotateCcw size={14} />{phrasing("Restore this backup", "恢复这份备份")}</Button>
        <Button className="subtle" disabled={busy} onClick={reset}>{phrasing("Cancel", "取消")}</Button></div>
    </div>}
  </div>
}
