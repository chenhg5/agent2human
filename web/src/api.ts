export type Page = "check" | "brief" | "contacts" | "records" | "groups" | "sensitivity" | "setup"
export type Setting = string | number | boolean
export type Strength = "must" | "should" | "avoid" | "hint"
export type Named = { id: string; name: string }
export type Role = Named & { chain: string[]; knobs?: Record<string, unknown> }
export type Platform = Named & {
  id_fields: { name: string; description: string }[]
  descriptive_fields: { name: string; description: string }[]
  group_fields: { name: string; description: string }[]
}
export type Account = { platform: string; label?: string; primary: boolean; fields: Record<string, string>; masked?: string[] }
export type MessageIdentity = "agent" | "as_user"
export type MessageFlag = "text_changed_after_check" | "unchecked" | "approval_missing"
// A signature the user asked for one message (draft check identity/said).
export type IdentityOverride = { mode: MessageIdentity; configured: MessageIdentity | "as_user_direct"; configured_from: string; said?: string; via: "cli" | "web" | "chat" }
export type MessageSummary = {
  id: string; created_at: string; to: string[]; platform: string; scenario: string; method: string; status: string; flags: MessageFlag[]; identity?: MessageIdentity
  identity_override?: IdentityOverride
}
export type MessageDetail = MessageSummary & { text: string | null; check_id?: string; verdict?: Report["verdict"]; policy_version?: string }
export type Identity = { kind: string; value: string; masked: boolean }
export type Familiarity = "stranger" | "acquaintance" | "familiar" | "close"
export type GroupRef = Named & { kind: "chat" | "team" | "project" | "public" }
export type GroupMember = { contact: string; name: string; role?: string; key: boolean }
export type Clearance = "public" | "internal" | "confidential" | "restricted"
export type LimitedBy = Named & { via?: string; from: string }
export type Withheld = Named & { level: Clearance }
export type Sensitivity = Withheld & { terms: string[]; description?: string }
export type Disclosure = { clearance: Clearance; limited_by?: LimitedBy; withheld: Withheld[] }
export type Group = GroupRef & {
  clearance: Clearance; limited_by?: LimitedBy
  aliases: string[]; purpose?: string; members: GroupMember[]; links: GroupRef[]; linked_from: GroupRef[]; accounts: Account[]
  knobs?: Record<string, unknown>
  /** group or public; a public place has a platform and who reads it, and no members */
  audience?: "group" | "public"; platform?: string; audience_note?: string
}
export type Attribute = { name: string; description: string }
export type AboutResult = {
  candidates: (Named & { score: number; reasons: string[]; fallback?: { contact: string; name: string; why: string }[] })[]
  groups: (GroupRef & { term: string; chats: GroupRef[] })[]
}
export type Contact = Named & {
  primary_role?: string; roles: { role: string; primary: boolean }[]; locale?: string; org?: string; title?: string
  clearance: Clearance; clearance_from: string
  aliases: string[]; responsibilities: string[]; familiarity?: Familiarity; reports_to?: string; direct_reports: string[]
  groups: { group: string; name: string; kind: GroupRef["kind"]; role?: string; key: boolean }[]; attrs?: Record<string, string>
  notes?: string; identities: Identity[]; accounts: Account[]; tags: string[]; knobs?: Record<string, unknown>; rules: string[]
  confirmed_by_user: boolean; has_avatar: boolean; external?: boolean; guessed?: Record<string, string>; evidence?: string[]
  warnings?: string[]; style_observed?: UserStyle
}
export type UserStyle = {
  messages: number; avg_chars?: number; p90_chars?: number; punctuation?: "none" | "light" | "standard"; emoji?: "never" | "sometimes" | "often"
  emoji_common?: string[]; openings?: string[]; closings?: string[]; phrases?: string[]; address?: string
}
export type StyleExample = { id: string; contact?: string; text: string; created_at: string }
export type StyleView = { contact?: string; name?: string; observed: UserStyle | null; sources?: Record<string, string>; examples: StyleExample[] }
export type Voice = {
  for?: string; avg_chars?: number; p90_chars?: number; punctuation?: UserStyle["punctuation"]; emoji?: UserStyle["emoji"]; emoji_common?: string[]
  openings?: string[]; closings?: string[]; phrases?: string[]; address?: string
  examples: { text: string; source: string }[]; sources: Record<string, string>; advice: string
}
export type CandidateStatus = "pending" | "guessed" | "confirmed" | "skipped" | "merged"
export type SetupCandidate = {
  id: string; kind: "person" | "group"; name: string; status: CandidateStatus; sources: string[]
  accounts: { platform: string; field?: string; value: string }[]
  email?: string; title?: string; department?: string; tenant?: string; external?: boolean
  dm_count_in?: number; dm_count_out?: number; last_contact?: string; shared_groups?: string[]; hints?: string[]
  user_style?: UserStyle; score: number; guess?: { role?: string; familiarity?: Familiarity; clearance?: Clearance; group_kind?: GroupRef["kind"]; evidence: string[] }
  contact_id?: string; group_id?: string; has_avatar?: boolean; confirmed_by_user: boolean
  values: Record<string, string>; guessed: string[]
  members?: string[]; member_count?: number; message_count?: number; last_active?: string
  answer?: { key_members?: string[] }; suggestions?: string[]
}
export type SetupView = {
  session: { id: string; status: string; sources: string[]; exclude?: string[]; user_style?: UserStyle; applied_version?: string
    /** when, where (web, chat, cli) and in what words the user confirmed setup */
    confirmed_at?: string; confirmed_via?: string; confirmed_said?: string }
  progress: { total: number; pending: number; guessed: number; confirmed: number; skipped: number; merged: number }
  done: boolean; candidates: SetupCandidate[]
}
export type Rule = { id: string; statement: string; scope: string; strength: Strength; enforcement: string[] }
export type Knob = { value: Setting; from: string; recipient?: string; sources?: { from: string; recipient: string }[] }
export type RuleItem = { rule_id: string; text: string; from: string; enforcement?: string[] }
export type CheckSpec = { rule_id: string; type: string; strength: Strength; from: string; params: { value?: number } }
export type Gate = { approval: "required" | "none"; reasons: RuleItem[] }
export type Capabilities = { card: boolean; collapsible: boolean; footer: boolean; markdown: boolean }
export type MessageFormat = {
  layout: "plain" | "layered"; max_lines?: number; max_chars?: number; details_max_lines?: number
  identity: MessageIdentity; footer: string; capabilities: Capabilities; advice: string
  // Set when the brief was asked for with identity (GET /api/brief?identity=...&said=...).
  identity_from?: "request"; identity_configured?: { mode: MessageIdentity | "as_user_direct"; from: string }
}
export type DraftPreview = { visible_text: string; details_text: string; footer: string; capabilities: Capabilities }
export type Brief = {
  to: (Named & { roles: string[]; primary_role?: string; locale: string; honorific?: string
    clearance: Clearance; kind?: "chat"; mention?: boolean; via?: string; group_role?: string; familiarity?: Familiarity })[]
  disclosure: Disclosure
  format: MessageFormat
  locale: string; scenario: Named; channel: Named | null; policy_version: string; knobs: Record<string, Knob>
  template: string[]; must: RuleItem[]; should: RuleItem[]; avoid: RuleItem[]; checks: CheckSpec[] | null
  gate: Gate; disabled: RuleItem[]; warnings: string[]; voice?: Voice
}
export type Selection = { to: string[]; scenario: string; channel: string }
export type Draft = { text: string } | { summary: string; points?: string[]; ask?: { question: string; options?: string[]; deadline?: string } }
export type Evidence = { snippet: string; start: number; end: number; in?: string; section?: "conclusion" | "details"; note?: string }
export type Check = Omit<CheckSpec, "params"> & { pass: boolean; evidence?: Evidence[]; suggestion?: string }
export type Report = {
  preview?: DraftPreview
  verdict: "blocked" | "revise" | "pass"; text: string; checks: Check[]; judge: RuleItem[]
  gate: Gate; policy_version: string
  identity_override?: IdentityOverride
}
// Optional body fields of POST /api/draft/check for a signature asked for this message only.
export type DraftIdentity = { identity?: "agent" | "as_user"; said?: string }
export type Policy = { policy_version: string; database: string; app_version?: string }

export class RequestError extends Error {
  constructor(readonly code: string, message: string, readonly suggestion: string, readonly details?: unknown) {
    super(message)
  }
}

export const SESSION_EXPIRED = "a2h-session-expired"

export async function api<T>(path: string, signal?: AbortSignal, body?: unknown, method?: "POST" | "PATCH" | "PUT" | "DELETE"): Promise<T> {
  const response = await fetch(`/api/${path}`, {
    signal, cache: "no-store", credentials: "same-origin",
    ...(body === undefined ? method ? { method } : {} : {
      method: method ?? "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
    }),
  })
  const result = await response.json().catch(() => ({}))
  // The browser session ended (30 days, or the workbench was reset): the whole page says so, once.
  if (response.status === 401 && result.error === "session_required") dispatchEvent(new Event(SESSION_EXPIRED))
  if (!response.ok) throw new RequestError(result.error, result.message, result.suggestion, result.details)
  return result as T
}

export function briefPath(selection: Selection) {
  return `brief?${new URLSearchParams({ ...selection, to: selection.to.join(",") })}`
}

// Backups and policy import/export (GET /api/backup, POST /api/backup/preview|restore,
// GET /api/policy/export, POST /api/policy/preview|apply). Uploads are the raw file as the body.
export type BackupCounts = Partial<Record<"contacts" | "groups" | "rules" | "formats" | "voice_examples" | "voice_corrections" | "messages" | "checks" | "approvals" | "policy_versions", number>>
export type BackupManifest = {
  format: number; a2h_version: string; schema_version: number; policy_format: number; created_at: string
  counts: BackupCounts; avatars: number; files: { name: string; size: number; sha256: string }[]
}
export type Change = { op: string; kind: string; target: string; detail?: string; fields?: string[] }
export type RestoreResult = {
  file: string; manifest: BackupManifest; backup: BackupCounts; current: BackupCounts | null; changes: Change[]
  dry_run?: boolean; migrated: boolean; auto_backup?: string; policy_version?: { id: string; source: string; via?: string }; note: string
}
export type PolicyPreview = {
  validate: { valid: boolean; file: string; sha256: string; counts: Record<string, number>; warnings: string[] }
  apply: { changed: boolean; changes: Change[]; summary: Record<string, number>; warnings?: string[]; still_approve?: unknown[] }
}
