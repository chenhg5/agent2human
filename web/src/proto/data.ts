// Mock data for the v0.5 prototype, in the shapes of the a2h-v0.5 design
// (GET /api/people/{id}/guide, the four-way check result, judge settings).
// Synthetic people only. Replaced by real endpoints once the design is agreed.

export type Lang = "zh" | "en"
type T = [en: string, zh: string]
const pick = (lang: Lang, [en, zh]: T) => lang === "zh" ? zh : en

export type Relation = "boss" | "manager" | "peer" | "report" | "customer"
export type Person = {
  id: string; kind: "person" | "group"; name: string; title: string; relation: Relation | "chat"
  familiarity: "stranger" | "acquaintance" | "familiar" | "close"; mayKnow: "public" | "internal" | "confidential" | "restricted"
  guessed?: ("relation" | "familiarity")[]; evidence?: string[]; pendingSetup?: boolean; inYourName?: boolean; external?: boolean
  accounts: [platform: string, value: string][]; groups: string[]; members?: string[]
}
export type GuideLine = { text: string; why: string; tag?: "must" | "better" | "avoid" | "approval"; off?: boolean }
export type Verdict = "ok" | "revise" | "blocked" | "unjudged"
export type Issue = { snippet: string; what: string; fix: string; by: "rule" | "model" }
/** Who judged tone and judgment: model:<id>, decision:<id>, command:<name>, subagent, agent_self or none. */
export type JudgedBy = "model" | "decision" | "command" | "subagent" | "agent_self" | "none"
export type JudgeKind = "llm" | "decision" | "command"
export type JudgeConfig = { kind: JudgeKind; name: string }
export type CheckResult = {
  verdict: Verdict; issues: Issue[]
  hard: { total: number; failed: number }
  tone: { total: number; by: JudgedBy; failed: number; name?: string }
}

export const abouts: { id: string; label: T }[] = [
  { id: "status_update", label: ["Progress update", "汇报进度"] },
  { id: "bad_news", label: ["Bad news", "说坏消息"] },
  { id: "follow_up", label: ["Follow up", "催一下"] },
  { id: "request_decision", label: ["Ask for a decision", "请他拍板"] },
  { id: "apologize", label: ["Apologize", "道个歉"] },
  { id: "ask_info", label: ["Ask for information", "要个信息"] },
]

export function people(lang: Lang): Person[] {
  const p = (t: T) => pick(lang, t)
  return [
    { id: "c_zhang", kind: "person", name: p(["Dana Chen", "张总"]), title: p(["CEO · Example Corp", "CEO · 示例科技"]), relation: "boss", familiarity: "familiar", mayKnow: "confidential",
      inYourName: true, accounts: [[p(["Lark", "飞书"]), "ou_***ng"], ["Email", "z***@example.com"]], groups: [p(["Payments project", "支付项目"])] },
    { id: "c_wang", kind: "person", name: p(["Sam Patel", "王经理"]), title: p(["Engineering Manager", "研发经理"]), relation: "manager", familiarity: "familiar", mayKnow: "confidential",
      accounts: [[p(["Lark", "飞书"]), "ou_***wu"]], groups: [p(["Payments project", "支付项目"]), p(["Payments project chat", "支付项目对接群"])] },
    { id: "c_li", kind: "person", name: p(["Alex Kim", "李工"]), title: p(["Backend Engineer", "后端工程师"]), relation: "peer", familiarity: "close", mayKnow: "internal",
      accounts: [["Slack", "U0E***E2"], [p(["WeChat", "微信"]), "wxi***li"]], groups: [p(["Payments project chat", "支付项目对接群"])] },
    { id: "c_chen", kind: "person", name: p(["Riley Park", "陈静"]), title: p(["Backend Engineer", "后端工程师"]), relation: "peer", familiarity: "familiar", mayKnow: "internal",
      guessed: ["relation", "familiarity"], pendingSetup: true,
      evidence: [p(["Same department as you", "和你同一个部门（研发部）"]), p(["290 direct messages in 90 days", "最近 90 天 290 条私聊"])],
      accounts: [[p(["Lark", "飞书"]), "ou_***en"]], groups: [p(["Payments project chat", "支付项目对接群"])] },
    { id: "c_xu", kind: "person", name: p(["Casey Brooks", "小徐"]), title: p(["Frontend Intern", "前端实习生"]), relation: "report", familiarity: "acquaintance", mayKnow: "public",
      accounts: [[p(["Lark", "飞书"]), "ou_***xu"]], groups: [] },
    { id: "c_liu", kind: "person", name: p(["Jordan Lee", "刘总"]), title: p(["Head of Procurement · Example Customer", "采购负责人 · 示例客户公司"]), relation: "customer", familiarity: "stranger", mayKnow: "public", external: true,
      accounts: [[p(["WeChat", "微信"]), "liu***er"]], groups: [] },
    { id: "g_pay_chat", kind: "group", name: p(["Payments project chat", "支付项目对接群"]), title: p(["12 members · Lark", "12 人 · 飞书"]), relation: "chat", familiarity: "familiar", mayKnow: "internal",
      accounts: [[p(["Lark", "飞书"]), "oc_***ay"]], groups: [], members: [p(["Sam Patel", "王经理"]), p(["Alex Kim", "李工"]), p(["Riley Park", "陈静"])] },
  ]
}

export function guide(lang: Lang, id: string, about: string): GuideLine[] {
  const p = (t: T) => pick(lang, t)
  const boss = id === "c_zhang"
  const lines: GuideLine[] = [
    // The effective value only: for Dana, "only for them" (3 lines) overrides the boss role's 5.
    boss
      ? { text: p(["Lead with the conclusion, at most 3 lines.", "先说结论，最多 3 行。"]), why: p(["Only for them: Dana reads on the phone (overrides the boss role's 5 lines)", "只对 TA：张总多在手机上看（覆盖了角色「老板」的 5 行）"]) }
      : { text: p(["Lead with the conclusion, at most 5 lines.", "先说结论，最多 5 行。"]), why: p(["Role: short and direct", "来自角色：简短、直接"]) },
    about === "bad_news"
      ? { text: p(["Say what happened, the impact and the fix. Don't play it down.", "说清出了什么事、影响和补救，不淡化。"]), why: p(["What it's about: bad news", "来自要说的事「说坏消息」"]), tag: "must" }
      : about === "request_decision"
        ? { text: p(["Give two or three options and say which one you recommend.", "给两三个选项，并说你推荐哪个。"]), why: p(["What it's about: ask for a decision", "来自要说的事「请他拍板」"]), tag: "better" }
        : { text: p(["One ask per message, with a clear deadline.", "一条消息只提一个请求，写清截止时间。"]), why: p(["Everyone", "所有人都适用"]), tag: "better", off: boss },
    { text: p(["No emoji.", "不用表情。"]), why: p(["You know them well, but they are your boss", "熟悉，但对方是老板"]), tag: "avoid" },
    { text: boss ? p(["Address them as “Dana”.", "称呼「张总」。"]) : p(["Address them by name.", "直接叫名字。"]), why: p(["This person's own setting", "这个人自己的设置"]) },
    ...(about === "bad_news" || about === "request_decision" ? [{ text: p(["You check it before it goes out.", "这类消息要你先过目再发。"]), why: p(["Bad news and decisions to your boss", "给老板的坏消息和决策"]), tag: "approval" as const }] : []),
    { text: p(["Don't bring up: pay, unpublished financials.", "不能谈：薪酬、未公开的财务。"]), why: p(["They may know up to Confidential; these are Restricted", "能知道到「机密」，这两类是「绝密」"]), tag: "must" },
    { text: p(["Don't promise dates, prices or scope you haven't confirmed.", "没跟你确认过的日期、价格和范围，不承诺。"]), why: p(["Applies to everyone", "所有人都适用"]), tag: "must" },
    { text: p(["On Lark: conclusion first, details under “Details”, signed “Sent by an agent”.", "用飞书时：结论在前，细节放进「展开详情」，右下角写「由 agent 代发」。"]), why: p(["Lark message format", "飞书的消息格式"]) },
  ]
  if (boss) lines.splice(3, 0, { text: p(["Written in your name: sound like you (about 22 characters a line, no emoji, “Dana” first).", "以你的名义写：像你平时那样（一句 22 字左右，不用表情，开头叫「张总」）。"]), why: p(["You turned on writing in your name for them", "你给这个人开了代笔"]) })
  // Rules turned off for this person are not part of what to keep in mind.
  return lines.filter((line) => !line.off).slice(0, 8)
}

export const sampleDrafts = {
  insult: ["Dana, this is all on those idiots in backend. Friday definitely won't happen.", "张总，这事全怪后端那帮蠢货，周五肯定上不了。"] as T,
  neutral: ["Dana, the payments integration slips two days: an auth field changed. Demo moves to Monday. Is Monday OK?", "张总，支付联调要晚两天：鉴权字段变了。demo 改到下周一，可以吗？"] as T,
}

export function check(lang: Lang, text: string, judge?: JudgeConfig): CheckResult {
  const p = (t: T) => pick(lang, t)
  const insult = /蠢货|idiots?/i.exec(text)
  const promise = /肯定|definitely/i.exec(text)
  const issues: Issue[] = []
  if (insult) issues.push({ snippet: insult[0], by: "rule", what: p(["Insults a person", "骂人、贬低人"]), fix: p(["Describe the problem, not the people: “an auth field changed on the backend”.", "说事，不说人：比如「后端的鉴权字段变了」。"]) })
  if (promise) issues.push({ snippet: promise[0], by: "rule", what: p(["Promises something you haven't confirmed", "做了没确认过的承诺"]), fix: p(["Say what you know now and when you'll know more.", "说现在知道的，以及什么时候能确定。"]) })
  const hard = { total: 9, failed: issues.length }
  if (insult) return { verdict: "blocked", issues, hard, tone: { total: 4, by: "none", failed: 0 } }
  if (!judge) return { verdict: issues.length ? "revise" : "unjudged", issues, hard, tone: { total: 4, by: "none", failed: 0 } }
  const by: JudgedBy = judge.kind === "llm" ? "model" : judge.kind
  return { verdict: issues.length ? "revise" : "ok", issues, hard, tone: { total: 4, by, failed: 0, name: judge.name } }
}

export type Waiting = { id: string; kind: "approve" | "setup" | "blocked" | "unchecked"; title: string; detail: string; when: string }
export function inbox(lang: Lang): Waiting[] {
  const p = (t: T) => pick(lang, t)
  return [
    { id: "m1", kind: "approve", title: p(["To Dana: payments integration slips two days", "给张总：支付联调要晚两天"]), detail: p(["Bad news to your boss, in your name", "给老板的坏消息，以你的名义"]), when: p(["10 min ago", "10 分钟前"]) },
    { id: "m2", kind: "approve", title: p(["To Jordan Lee: revised quote", "给刘总：报价调整"]), detail: p(["Mentions a price", "提到了价格"]), when: p(["1 h ago", "1 小时前"]) },
    { id: "s1", kind: "setup", title: p(["1 person from setup to confirm", "导入的 1 个人待确认"]), detail: p(["Relationship and familiarity were guessed", "关系和熟悉程度是推测的"]), when: p(["today", "今天"]) },
    { id: "b1", kind: "blocked", title: p(["To the payments chat: “those idiots in backend…”", "发到支付项目对接群：「后端那帮蠢货……」"]), detail: p(["Insults people · not sent", "骂人 · 没有发出"]), when: p(["yesterday", "昨天"]) },
    { id: "u1", kind: "unchecked", title: p(["To Alex Kim: asking for the callback docs", "给李工：要回调字段的文档"]), detail: p(["Sent without a tone check: no checking model", "没检查语气就发了：还没配检查模型"]), when: p(["yesterday", "昨天"]) },
  ]
}

export type Message = { id: string; when: string; to: string; about: string; status: "sent" | "waiting" | "blocked"; signed: "agent" | "you"; judgedBy: JudgedBy; judgeName?: string; text: string }
export function messages(lang: Lang): Message[] {
  const p = (t: T) => pick(lang, t)
  return [
    { id: "m1", when: "12-11 10:42", to: p(["Dana Chen", "张总"]), about: p(["Bad news", "说坏消息"]), status: "waiting", signed: "you", judgedBy: "model", judgeName: "claude-haiku-4-5", text: pick(lang, sampleDrafts.neutral) },
    { id: "m2", when: "12-11 09:30", to: p(["Jordan Lee", "刘总"]), about: p(["Progress update", "汇报进度"]), status: "waiting", signed: "agent", judgedBy: "agent_self", text: p(["Jordan, the revised quote is attached; the discount stays at 5%.", "刘总，调整后的报价在附件里，折扣仍是 5%。"]) },
    { id: "m3", when: "12-10 18:05", to: p(["Payments project chat", "支付项目对接群"]), about: p(["Progress update", "汇报进度"]), status: "blocked", signed: "agent", judgedBy: "subagent", text: p(["Delay again because of those idiots in backend.", "又延期了，全怪后端那帮蠢货。"]) },
    { id: "m4", when: "12-10 16:20", to: p(["Alex Kim", "李工"]), about: p(["Ask for information", "要个信息"]), status: "sent", signed: "agent", judgedBy: "none", text: p(["Alex, where is the change log for the callback fields?", "李工，回调字段的变更记录在哪个文档里？"]) },
    { id: "m5", when: "12-10 11:02", to: p(["Sam Patel", "王经理"]), about: p(["Progress update", "汇报进度"]), status: "sent", signed: "agent", judgedBy: "model", judgeName: "claude-haiku-4-5", text: p(["Sam, integration is 80% done; on track for Thursday.", "王经理，联调完成 80%，周四能按计划完成。"]) },
  ]
}

export type RuleLine = { text: string; tag: "must" | "better" | "avoid"; where: string }
export function rules(lang: Lang): RuleLine[] {
  const p = (t: T) => pick(lang, t)
  return [
    { tag: "must", text: p(["Don't insult or belittle anyone.", "不骂人，不贬低人。"]), where: p(["Everyone", "所有人"]) },
    { tag: "must", text: p(["Never deny being an agent.", "不否认自己是 agent。"]), where: p(["Everyone", "所有人"]) },
    { tag: "must", text: p(["Don't promise dates, prices or scope you haven't confirmed.", "没确认过的日期、价格和范围，不承诺。"]), where: p(["Everyone", "所有人"]) },
    { tag: "must", text: p(["Never send passwords, keys or tokens.", "不发密码、密钥、令牌。"]), where: p(["Everyone", "所有人"]) },
    { tag: "must", text: p(["Bad news: say what happened, the impact and the fix.", "坏消息开门见山：出了什么事、影响和补救。"]), where: p(["Bad news", "说坏消息时"]) },
    { tag: "better", text: p(["One ask per message, with a deadline.", "一条消息只提一个请求，写清截止时间。"]), where: p(["Everyone", "所有人"]) },
    { tag: "better", text: p(["Lead with the conclusion, at most 5 lines.", "先说结论，最多 5 行。"]), where: p(["Boss, managers", "老板、上级"]) },
    { tag: "avoid", text: p(["Emoji with people you don't know well.", "跟不熟的人用表情。"]), where: p(["Strangers, customers", "陌生人、客户"]) },
    { tag: "avoid", text: p(["Calling out a person in a group chat.", "在群里点名批评人。"]), where: p(["Group chats", "群聊"]) },
  ]
}

export type Topic = { name: string; level: Person["mayKnow"]; examples: string[] }
export function topics(lang: Lang): Topic[] {
  const p = (t: T) => pick(lang, t)
  return [
    { name: p(["Pay", "薪酬"]), level: "restricted", examples: p(["salary, bonus, equity", "工资、奖金、期权"]).split(/, |、/) },
    { name: p(["Unpublished financials", "未公开的财务"]), level: "restricted", examples: p(["revenue, profit, burn rate", "营收、利润、现金流"]).split(/, |、/) },
    { name: p(["Contract terms", "合同和商务条款"]), level: "confidential", examples: p(["contract value, discount, floor price", "合同金额、折扣、底价"]).split(/, |、/) },
    { name: p(["Personnel changes", "人事变动"]), level: "confidential", examples: p(["layoffs, promotions, reorg", "裁员、晋升、调整"]).split(/, |、/) },
    { name: p(["Unreleased plans", "没公布的计划"]), level: "internal", examples: p(["roadmap, launch date", "路线图、上线时间"]).split(/, |、/) },
  ]
}

/* §5: where rules hang, tags, and a person's whole rule set (GET /api/people/{id}/rules shape) */
export type Kind = "must" | "better" | "avoid" | "no_topic" | "approve"
export type Layer = { scope: string; type: "everyone" | "role" | "tag" | "group" | "person"; name: string; members: string[]; rules: { id: string; text: string; kind: Kind; why?: string }[] }

export function personTags(id: string): string[] {
  return ({ c_zhang: ["t_pay"], c_wang: ["t_pay"], c_li: ["t_pay"], c_chen: ["t_pay"], c_liu: ["t_key"], c_xu: ["t_new"] } as Record<string, string[]>)[id] ?? []
}
export function tagName(lang: Lang, tag: string) {
  return pick(lang, ({ t_pay: ["Payments project", "支付项目"], t_key: ["Key account", "大客户"], t_new: ["New joiner", "新人"] } as Record<string, T>)[tag] ?? [tag, tag])
}

export function layers(lang: Lang): Layer[] {
  const p = (t: T) => pick(lang, t)
  const everyone = ["c_zhang", "c_wang", "c_li", "c_chen", "c_xu", "c_liu"]
  return [
    { scope: "global", type: "everyone", name: p(["Everyone", "所有人"]), members: everyone, rules: [
      { id: "r1", kind: "must", text: p(["Don't insult or belittle anyone.", "不骂人，不贬低人。"]) },
      { id: "r2", kind: "must", text: p(["Don't promise dates, prices or scope you haven't confirmed.", "没确认过的日期、价格和范围，不承诺。"]) },
      { id: "r3", kind: "better", text: p(["One ask per message, with a deadline.", "一条消息只提一个请求，写清截止时间。"]) },
      { id: "r4", kind: "no_topic", text: p(["Pay", "薪酬"]) },
    ] },
    { scope: "role:boss", type: "role", name: p(["Boss", "老板"]), members: ["c_zhang"], rules: [
      { id: "r5", kind: "better", text: p(["Lead with the conclusion, at most 5 lines.", "先说结论，最多 5 行。"]) },
      { id: "r6", kind: "approve", text: p(["Bad news and decisions", "坏消息和要拍板的事"]) },
    ] },
    { scope: "role:manager", type: "role", name: p(["Manager", "上级"]), members: ["c_wang"], rules: [
      { id: "r7", kind: "better", text: p(["Lead with the conclusion, at most 5 lines.", "先说结论，最多 5 行。"]) },
    ] },
    { scope: "role:peer", type: "role", name: p(["Peer", "平级"]), members: ["c_li", "c_chen"], rules: [
      { id: "r8", kind: "better", text: p(["Casual is fine; emoji OK.", "随意一点没关系，可以用表情。"]) },
    ] },
    { scope: "role:customer", type: "role", name: p(["Customer", "客户"]), members: ["c_liu"], rules: [
      { id: "r9", kind: "avoid", text: p(["Emoji.", "用表情。"]) },
      { id: "r10", kind: "no_topic", text: p(["Internal schedules", "内部排期"]) },
    ] },
    { scope: "tag:t_key", type: "tag", name: tagName(lang, "t_key"), members: ["c_liu"], rules: [
      { id: "r11", kind: "approve", text: p(["Anything about price or discount", "涉及价格和折扣的"]) },
    ] },
    { scope: "tag:t_pay", type: "tag", name: tagName(lang, "t_pay"), members: ["c_zhang", "c_wang", "c_li", "c_chen"], rules: [
      { id: "r12", kind: "must", text: p(["Name the payments ticket when reporting progress.", "汇报进度时带上支付项目的工单号。"]) },
    ] },
    { scope: "tag:t_new", type: "tag", name: tagName(lang, "t_new"), members: ["c_xu"], rules: [] },
    { scope: "group:g_pay_chat", type: "group", name: p(["Payments project chat", "支付项目对接群"]), members: ["c_wang", "c_li", "c_chen"], rules: [
      { id: "r13", kind: "avoid", text: p(["Calling out a person in the chat.", "在群里点名批评人。"]) },
    ] },
  ]
}

export type RuleStatus = "on" | "overridden" | "off"
export type PersonRuleGroup = { scope: string; type: Layer["type"]; name: string; rules: { id: string; text: string; kind: Kind; status: RuleStatus; by?: string }[] }
export function personRules(lang: Lang, id: string): { groups: PersonRuleGroup[]; settings: { name: string; value: string; from: string }[] } {
  const p = (t: T) => pick(lang, t)
  const person = people(lang).find((x) => x.id === id)
  const own: PersonRuleGroup = { scope: `contact:${id}`, type: "person", name: p(["Only for them", "只对 TA"]), rules: id === "c_zhang" ? [
    { id: "r20", kind: "better", status: "on", text: p(["At most 3 lines; Dana reads on the phone.", "最多 3 行，张总多在手机上看。"]) },
    { id: "r21", kind: "no_topic", status: "on", text: p(["The other bidder's offer", "另一家供应商的报价"]) },
  ] : [] }
  const groups: PersonRuleGroup[] = []
  for (const layer of layers(lang)) {
    if (!layer.members.includes(id) || layer.type === "group" && person?.kind !== "person") continue
    groups.push({ scope: layer.scope, type: layer.type, name: layer.name, rules: layer.rules.map((r) => ({
      ...r, status: id === "c_zhang" && r.id === "r5" ? "overridden" : id === "c_zhang" && r.id === "r3" ? "off" : "on",
      by: id === "c_zhang" && r.id === "r5" ? p(["Only for them", "只对 TA"]) : undefined,
    })) })
  }
  groups.push(own)
  return {
    groups,
    settings: [
      { name: p(["Formality", "正式程度"]), value: p(["Formal", "正式"]), from: p(["Role: Boss", "角色：老板"]) },
      { name: p(["Length", "长度"]), value: p(["At most 3 lines", "最多 3 行"]), from: p(["Only for them", "只对 TA"]) },
      { name: p(["How much they may know", "能知道到哪一级"]), value: p(["Confidential", "机密"]), from: p(["Role: Boss", "角色：老板"]) },
      { name: p(["Emoji", "表情"]), value: p(["None", "不用"]), from: p(["Role: Boss", "角色：老板"]) },
    ],
  }
}
