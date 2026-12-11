// The sign-in ended: say so in plain words, and how to get back in (ask the agent).
// No error code, no blank entry page. Light and dark follow the app's theme.
import { useEffect, useState } from "react"
import { Check, Copy } from "lucide-react"
import { SESSION_EXPIRED } from "../api"
import { useStrings } from "../strings"
import { Logo } from "../brand/logo"

export function useSessionExpired() {
  const [expired, setExpired] = useState(false)
  useEffect(() => {
    const on = () => setExpired(true)
    addEventListener(SESSION_EXPIRED, on)
    return () => removeEventListener(SESSION_EXPIRED, on)
  }, [])
  return expired
}

export function ExpiredPage() {
  const { phrasing } = useStrings()
  const ask = phrasing("Send me a new workbench link", "给我一个新的工作台链接")
  const [copied, setCopied] = useState(false)
  useEffect(() => { document.title = phrasing("Signed out · agent2human", "登录已过期 · agent2human") }, [phrasing])
  const copy = () => navigator.clipboard?.writeText(ask).then(() => { setCopied(true); setTimeout(() => setCopied(false), 1800) }, () => undefined)
  return <main className="expired-page" id="main-content">
    <section className="expired-card" aria-labelledby="expired-title">
      <Logo className="expired-logo" />
      <h1 id="expired-title">{phrasing("Your sign-in has expired", "登录已过期")}</h1>
      <p>{phrasing("For your safety, the workbench only opens from a link your agent gives you. Ask your agent for a new sign-in link.",
        "为了安全，工作台只能从 agent 给你的链接打开。请让 agent 给你一个新的登录链接。")}</p>
      <div className="expired-ask">
        <span className="muted">{phrasing("Just say this in your conversation with the agent:", "在和 agent 的对话里说一句就行：")}</span>
        <div className="expired-say"><q>{ask}</q>
          <button type="button" className="plain-icon" aria-label={copied ? phrasing("Copied", "已复制") : phrasing("Copy", "复制")} title={phrasing("Copy", "复制")} onClick={copy}>{copied ? <Check size={14} /> : <Copy size={14} />}</button></div>
      </div>
      <p className="expired-note muted">{phrasing("Nothing was lost: your people, rules and messages are all still here.", "什么都没丢：人、规矩和消息都还在。")}</p>
    </section>
  </main>
}
