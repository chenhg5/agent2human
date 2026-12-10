import { useEffect, useRef, useState } from "react"
import { Eye, EyeOff } from "lucide-react"
import { api, type Account, type Named, type Platform } from "../api"
import { useStrings } from "../strings"
import { ErrorNotice, nameOf } from "./common"
import { Button } from "./ui"

const labels: Record<string, [string, string]> = {
  name: ["Name", "姓名"], nickname: ["Nickname", "昵称"], remark: ["Contact remark", "备注名"],
  display_name: ["Display name", "显示名"], handle: ["Username", "用户名"], workspace: ["Workspace", "工作区"],
  chat_id: ["Chat ID", "群标识"], channel_id: ["Channel ID", "频道标识"], chatroom_id: ["Chatroom ID", "群聊标识"],
  server: ["Server", "服务器"], corp: ["Company", "公司"], phone: ["Phone", "手机"], email: ["Email", "邮箱"],
  user_id: ["User ID", "用户 ID"], open_id: ["Open ID", "Open ID"], union_id: ["Union ID", "Union ID"],
  wxid: ["Internal ID (wxid)", "内部 ID（wxid）"], wechat_id: ["WeChat ID", "微信号"], wa_id: ["WhatsApp ID", "WhatsApp ID"],
  external_userid: ["External contact ID", "外部联系人 ID"], open_conversation_id: ["Conversation ID", "会话 ID"], group_id: ["Group ID", "群组 ID"],
}

// Platforms that use a generic field name for something with its own name.
const platformLabels: Record<string, Record<string, [string, string]>> = {
  slack: { user_id: ["Member ID", "成员 ID"] },
  teams: { user_id: ["Object ID", "对象 ID"] },
  wecom: { user_id: ["Member ID", "成员 ID"] },
}

export function fieldLabel(platform: string, field: string): [string, string] | undefined {
  return platformLabels[platform]?.[field] ?? labels[field]
}

export function AccountsPanel({ owner, platforms, collection = "contacts" }: {
  owner: Named & { accounts: Account[] }; platforms: Platform[]; collection?: "contacts" | "groups"
}) {
  const { phrasing } = useStrings()
  const groups = new Map<string, Account[]>()
  for (const account of owner.accounts) {
    const group = groups.get(account.platform) ?? []
    group.push(account)
    groups.set(account.platform, group)
  }

  return <section className="accounts-panel" aria-labelledby="accounts-heading">
    <h3 id="accounts-heading">{collection === "groups" ? phrasing("Chat accounts", "群账号") : phrasing("Platform accounts", "平台账号")}</h3>
    {groups.size === 0 && <p className="panel plain-row muted">{phrasing("No platform accounts on file.", "还没有登记平台账号。")}</p>}
    {[...groups].map(([id, accounts]) => <AccountCard key={id} chat={collection === "groups"} id={id} path={`${collection}/${encodeURIComponent(owner.id)}/accounts`} accounts={accounts}
      name={nameOf(platforms, id)} platform={platforms.find((item) => item.id === id)} />)}
  </section>
}

function AccountCard({ id, path, name, platform, accounts, chat }: {
  id: string; path: string; name: string; chat: boolean; platform?: Platform; accounts: Account[]
}) {
  const { phrasing, t } = useStrings()
  const [revealed, setRevealed] = useState<Account[]>()
  const [error, setError] = useState<unknown>()
  const [busy, setBusy] = useState(false)
  const request = useRef<AbortController | null>(null)
  const hasIDs = accounts.some((account) => account.masked?.length)

  useEffect(() => () => request.current?.abort(), [])

  async function toggle() {
    if (revealed) {
      setRevealed(undefined)
      return
    }
    const controller = new AbortController()
    request.current = controller
    setError(undefined)
    setBusy(true)
    try {
      const query = new URLSearchParams({ reveal: "1", platform: id })
      const result = await api<Account[]>(`${path}?${query}`, controller.signal)
      // Keep the clear values only in this mounted card, outside the query cache.
      if (!controller.signal.aborted) setRevealed(result)
    } catch (error) {
      if (!controller.signal.aborted) setError(error)
    } finally {
      if (!controller.signal.aborted) setBusy(false)
    }
  }

  return <section className="panel account-card" aria-label={name}>
    <header className="account-card-header">
      <h4>{name}</h4>
      {hasIDs && <Button className="subtle ml-auto" onClick={toggle} disabled={busy} aria-pressed={!!revealed}
        aria-label={revealed ? phrasing(`Hide identifiers for ${name}`, `隐藏${name}标识`) : phrasing(`Show identifiers for ${name}`, `显示${name}标识`)}>
        {revealed ? <EyeOff size={15} /> : <Eye size={15} />}
        {busy ? t("loading") : revealed ? phrasing("Hide", "隐藏") : phrasing("Show", "显示")}
      </Button>}
    </header>
    {error != null && <ErrorNotice error={error} />}
    {(revealed ?? accounts).map((account) => {
      const configured = accounts.find(({ label }) => label === account.label)
      // A label only tells several accounts on one platform apart; primary marks the one account to use by default.
      const title = account.label
      return <div className="account-entry" key={account.label ?? ""}>
        {(title || account.primary) && <div className="account-meta">
          {title && <span>{title}</span>}
          {account.primary && <span className="chip" title={phrasing("Used when nothing else names a platform", "没有另外指定平台时，用这个账号联系")}>{phrasing("Preferred", "首选")}</span>}
        </div>}
        <dl>
          {Object.entries(account.fields).map(([field, value]) => {
            const descriptor = [...(chat ? platform?.group_fields ?? [] : platform?.id_fields ?? []), ...(platform?.descriptive_fields ?? [])].find(({ name }) => name === field)
            const known = fieldLabel(id, field)
            const label = chat && field === "name" ? phrasing("Name", "名称") : known ? phrasing(...known) : field
            return <div className="account-field" key={field}>
              <dt title={[field, descriptor?.description].filter(Boolean).join(" · ")}>{label}</dt>
              <dd>{configured?.masked?.includes(field) ? <code>{value}</code> : value}</dd>
            </div>
          })}
        </dl>
      </div>
    })}
  </section>
}
