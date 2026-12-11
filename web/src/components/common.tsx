import type { Contact, Group, Named, Role } from "../api"
import { useStrings } from "../strings"

export type Catalog = { contacts: Contact[]; groups: Group[]; roles: Role[]; scenarios: Named[]; channels: Named[] }
export const nameOf = (items: Named[], id?: string) => items.find((item) => item.id === id)?.name ?? id ?? ""

const errorCopy: Record<string, string> = {
  missing_reason: "退回要写一句原因，agent 才知道怎么改。",
  approval_decided: "这条已经处理过了，刷新看看最新状态。",
  approval_not_found: "找不到这条审批，可能已经被删除。",
  empty_text: "改后的正文是空的。",
  missing_selection: "请选择收件人和场景。",
  invalid_draft: "无法检查这份草稿。检查草稿字段后重试。",
  request_too_large: "草稿超过大小上限。请缩短后重试。",
  contact_not_found: "找不到此联系人。请刷新后重新选择。",
  scenario_not_found: "找不到此场景。请刷新后重新选择。",
  channel_not_found: "找不到这个平台。请刷新后重新选择。",
  session_required: "网页会话已结束。重新运行 a2h ui 打开新会话。",
  example_too_long: "例句最多 50 个字。请挑短一点的句子。",
  too_many_examples: "例句已经到上限了。先删掉一条再添加。",
  example_not_found: "这条例句已经不在了。请刷新页面。",
  candidate_not_found: "找不到这个人。请刷新页面。",
  invalid_avatar: "头像要是 PNG、JPEG 或 WebP 图片，不超过 256 KB。",
  missing_name: "名字不能为空。",
  invalid_familiarity: "熟悉程度的值不对。请从列表里选。",
  invalid_clearance: "知悉级别的值不对。请从列表里选。",
  role_not_found: "找不到这个角色。请刷新页面后重选。",
  invalid_answer: "这个值不能用。请换一个。",
}

export function ErrorNotice({ error }: { error: unknown }) {
  const { chinese, t, phrasing } = useStrings()
  const detail = error as { code?: string; message?: string; suggestion?: string }
  if (detail.code === "not_initialized") return <p className="error" role="alert">{t("init")}</p>
  const fallback = phrasing("The request failed. Check that a2h ui is running and reload this page.", "请求失败。请确认 a2h ui 仍在运行，再刷新页面。")
  return <div className="error" role="alert">
    <p>{chinese ? errorCopy[detail.code ?? ""] ?? fallback : detail.message ?? fallback}</p>
    {chinese
      ? detail.code && <details><summary>错误标识</summary><code>{detail.code}</code></details>
      : detail.suggestion && <details><summary>Details</summary><p>{detail.suggestion}</p></details>}
  </div>
}

export function matches(value: string, query: string) {
  return value.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())
}
