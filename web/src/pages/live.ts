// v0.5 endpoints (docs/api.md): rules, a person's rules, scopes, tags, contact and group writes.
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { api, RequestError, type Contact, type Group, type Role, type SetupView } from "../api"

export type Layer = "global" | "audience" | "pack" | "locale" | "role" | "familiarity" | "attr" | "tag" | "group" | "contact" | "scenario" | "channel"
export type Source = { layer: Layer; id: string; scope: string; name: string }
export type Kind = "must" | "should" | "avoid" | "no_topic" | "approve"
export type RuleView = {
  id: string; scope: string; source: Source; text: string; kind: Kind; why?: string
  auto_check: boolean; can_turn_off: boolean; affects: number
  /** as_user: applies only to messages sent as the user */
  when?: string
  /** the wider rule this one turns off in its layer */
  exception_of?: string
  /** narrower rules that turn this one off in their layer */
  excepted_by?: { rule_id: string; scope: string }[]
}
export type PersonRef = { id: string; name: string; has_avatar: boolean }
export type PersonRules = {
  person: PersonRef
  sources: { source: Source; affects: number }[]
  rules: { rule: RuleView; status: "active" | "off" | "overridden"; by?: Source; only_in?: Source; pack?: string; via?: Source }[]
  knobs: { path: string; value: unknown; source: Source; overridden?: { value: unknown; source: Source }[] }[]
}
export type TagView = { name: string; description: string; members: number; rules: number; knobs: boolean }
export type Members = { scope: string; source: Source; count: number; members: PersonRef[]; turned_off?: RuleView[] }

const get = <T,>(path: string) => ({ queryKey: [path], queryFn: ({ signal }: { signal: AbortSignal }) => api<T>(path, signal) })
export const useContacts = () => useQuery(get<Contact[]>("contacts"))
export const useGroups = () => useQuery(get<Group[]>("groups"))
export const useRoles = () => useQuery(get<Role[]>("roles"))
export const useTags = () => useQuery(get<TagView[]>("tags"))
export const useAllRules = () => useQuery(get<RuleView[]>("rules"))
export const usePersonRules = (id: string) => useQuery(get<PersonRules>(`people/${encodeURIComponent(id)}/rules`))
export const useMembers = (scope: string) => useQuery({ ...get<Members>(`scopes/${encodeURIComponent(scope)}/members`), enabled: !!scope })

/** After a write: everything may have moved (counts, statuses, lists). */
export function useRefresh() {
  const client = useQueryClient()
  return () => client.invalidateQueries()
}

/** Sends a write; with dryRun the server answers without saving. */
export function write<T>(path: string, method: "POST" | "PATCH" | "PUT" | "DELETE", body?: unknown, dryRun = false) {
  return api<T>(dryRun ? `${path}${path.includes("?") ? "&" : "?"}dry_run=1` : path, undefined, body, method)
}

/** The guided-setup session, or null when there is none (the API answers 404 then). Fetched once per page load. */
export function useSetup() {
  return useQuery({
    queryKey: ["setup"], retry: false, staleTime: 60_000, refetchOnWindowFocus: false,
    queryFn: ({ signal }) => api<SetupView>("setup", signal).catch((e) => { if (e instanceof RequestError && e.code === "not_found") return null; throw e }),
  })
}

/** How wide a scope is: a rule can be an exception only to a wider one. */
export function scopeRank(scope: string) {
  const layer = scope.split(":")[0]
  return ({ global: 0, audience: 0.5, pack: 0.5, locale: 1, familiarity: 1, attr: 1, role: 2, tag: 3, group: 4, contact: 5 } as Record<string, number>)[layer] ?? 9
}

export type Pack = { id: string; name: string; description?: string; off: boolean; scopes: Source[]; rules: RuleView[]; knobs?: Record<string, unknown>; affects: number }
export type Capabilities = { max_chars?: number; title_max_chars?: number; hashtags?: boolean; public?: boolean; markdown?: boolean }
export type Channel = { id: string; name: string; description?: string; capabilities?: Capabilities; knobs?: Record<string, unknown> }
export const usePacks = () => useQuery(get<Pack[]>("packs"))
export const useChannels = () => useQuery(get<Channel[]>("channels"))
