import { createContext, useContext } from "react"

const en = {
  workbench: "Workbench", policy: "Policy", check: "Draft check", brief: "Brief preview", contacts: "Contacts", records: "Records", groups: "Groups",
  sensitivity: "Sensitive information", sensitivitySub: "Review the categories defined in your policy",
  clearance: "Clearance", informationBoundary: "Information boundary", withheld: "Categories to leave out",
  noWithheld: "No categories are withheld at this clearance.", keywords: "Keywords",
  public: "Public", internal: "Internal", confidential: "Confidential", restricted: "Restricted",
  defaultClearance: "Default clearance", groupSetting: "Group setting", personalSetting: "Personal setting",
  checkSub: "Pick a recipient and scenario, then check your draft", briefSub: "See the policy behind each choice",
  contactsSub: "People, relationships, and preferences", recordsSub: "Messages and their draft checks", search: "Search people, rules, scenarios",
  groupsSub: "Chats, teams, and projects", chat: "Group chats", team: "Teams", project: "Projects",
  aliases: "Aliases", responsibilities: "Responsibilities", familiarity: "Familiarity", stranger: "Stranger",
  acquaintance: "Acquaintance", familiar: "Familiar", closeContact: "Close",
  familiarityUnset: "Familiarity is unset. The agent may ask how well you know this person when it matters.",
  reportsTo: "Reports to", directReports: "Direct reports", memberships: "Group memberships", attributes: "Custom attributes",
  findGroup: "Search groups", noGroups: "No groups found", groupEmpty: "Select a group to see its details.", purpose: "Purpose",
  members: "Members", relatedGroups: "Related groups", keyMember: "Key member", keyMembers: "Key members", chatBrief: "Who shapes this chat’s brief",
  chatBriefNote: "The brief combines the chat’s policy with these key members’ requirements.",
  noKeyMembers: "This chat’s brief uses the chat’s policy. No key members are configured.",
  chats: "Group chats", chatLabel: "Group chat", people: "People", group: "Group", mention: "Mention required", addressAs: "Address as",
  findAbout: "Find who to ask", findPlaceholder: "Describe what you need help with", findSubmit: "Find", findBack: "Back to search",
  findResults: "People to ask", findGroups: "Relevant groups", fallback: "Fallback", score: "Score", matched: "Matched",
  noFindResults: "No people or groups matched. Try a project name or a specific responsibility.",
  local: "Local data", loading: "Loading…", theme: "Appearance", system: "System", light: "Light", dark: "Dark",
  interfaceLanguage: "Interface language", changeLanguage: "Change interface language",
  languageNote: "Policy text and draft check explanations stay in the language set by your policy.",
  to: "To", scenario: "Scenario", channel: "Channel", choosePeople: "Select recipients", chooseScenario: "Select a scenario",
  noChannel: "None", viewBrief: "View brief", copy: "Copy result", copied: "Copied", copyFailed: "Could not copy the result.",
  form: "Structured", text: "Plain text", summary: "Summary", points: "Points", ask: "Request", options: "Options",
  deadline: "Deadline", addPoint: "Add a point", addOption: "Add an option", remove: "Remove",
  preview: "Preview", previewSub: "What the recipient would see", previewEmpty: "The checked draft will appear here.",
  over: "Line limit", lines: "lines", chars: "characters", questions: "questions", emoji: "emoji",
  autosave: "Checks run after edits", run: "Check draft", checking: "Checking draft…",
  blocked: "Blocked", blockedSub: "A mandatory rule failed. Revise the draft before using it.",
  revise: "Needs revision", reviseSub: "Review the suggestions and check again.",
  pass: "Passed", passSub: "All programmatic checks passed.", ready: "Ready to check",
  stepRecipient: "Choose recipients", stepScenario: "Choose a scenario", stepDraft: "Write a draft", approval: "Needs a human review",
  quiet: "Quiet hours", failed: "Failed checks", passed: "Passed checks", pending: "Needs judgment", unevaluated: "Not scored",
  must: "Must", should: "Should", avoid: "Avoid", guide: "Guidance", program: "Programmatic check",
  judge: "Model review", approvalRule: "Human review", source: "Source", recipient: "Selected for",
  layers: "Policy layers", layersSub: "Select a layer to see its contribution", global: "Global principles",
  selected: "Selected", locale: "Locale", role: "Role", person: "Contact", knobs: "Tone and length", rules: "Rules",
  trigger: "Checks that will run", disabled: "Disabled rules", noItems: "No items in this layer.", all: "All layers",
  noRole: "No primary role", findContact: "Search contacts", noContacts: "No contacts found", contactEmpty: "Choose a contact to see their details.",
  identities: "Identities", preferences: "Personal preferences", notes: "Notes", personalRules: "Personal rules",
  roleDefault: "Role default", reveal: "Show identities", hide: "Hide identities", noData: "Nothing to show.",
  init: "Initialize a local policy with a2h init. To try synthetic contacts, run a2h policy apply --file examples/people.yaml.",
  emptyDirectory: "Your address book is empty.", noMatches: "No matches", actions: "Pages", close: "Close",
  history: "Recent checks", previous: "Previous", latest: "Latest", current: "Current draft",
  noSelection: "Select a recipient and scenario to see the effective policy.", skip: "Skip to content",
} as const
type Key = keyof typeof en
const zh: Record<Key, string> = {
  workbench: "工作台", policy: "策略", check: "草稿试检", brief: "简报预览", contacts: "通讯录", records: "记录", groups: "组",
  sensitivity: "敏感信息", sensitivitySub: "查看策略中定义的敏感类别",
  clearance: "知悉级别", informationBoundary: "信息边界", withheld: "不能提的类别",
  noWithheld: "当前知悉级别下没有需要避开的类别。", keywords: "关键词",
  public: "公开", internal: "内部", confidential: "机密", restricted: "绝密",
  defaultClearance: "默认知悉级别", groupSetting: "群设置", personalSetting: "个人设置",
  checkSub: "写给谁、什么场景，写完立即检查", briefSub: "查看每一项生效策略的来源",
  contactsSub: "联系人、关系和个人偏好", recordsSub: "查看留存的消息与检查结果", search: "搜索人、规则、场景",
  groupsSub: "查看聊天群、团队和项目", chat: "聊天群", team: "团队", project: "项目",
  aliases: "别名", responsibilities: "职责", familiarity: "熟悉程度", stranger: "陌生",
  acquaintance: "认识", familiar: "熟悉", closeContact: "亲近",
  familiarityUnset: "还没记录你和这位联系人的熟悉程度。有需要时，代理会向你确认。",
  reportsTo: "汇报对象", directReports: "直接下属", memberships: "所在的组", attributes: "自定义属性",
  findGroup: "搜索组", noGroups: "未找到组", groupEmpty: "选择一个组查看详情。", purpose: "用途",
  members: "成员", relatedGroups: "关联的组", keyMember: "关键成员", keyMembers: "关键成员", chatBrief: "群简报会考虑谁",
  chatBriefNote: "简报会合并这个群的策略和以下关键成员的要求。",
  noKeyMembers: "这个群还没有设置关键成员，简报按群策略生成。",
  chats: "聊天群", chatLabel: "聊天群", people: "联系人", group: "组", mention: "需要 @", addressAs: "称呼",
  findAbout: "找人", findPlaceholder: "描述一件你需要找人帮忙的事", findSubmit: "查找", findBack: "返回搜索",
  findResults: "候选联系人", findGroups: "相关的组", fallback: "替补", score: "得分", matched: "匹配到",
  noFindResults: "没有找到匹配的联系人或组。可以试试项目名称或具体职责。",
  local: "本机数据", loading: "正在加载…", theme: "外观", system: "跟随系统", light: "浅色", dark: "深色",
  interfaceLanguage: "界面语言", changeLanguage: "切换界面语言",
  languageNote: "这里只切换界面文字。策略原文和检查说明仍按沟通策略显示。",
  to: "发给", scenario: "场景", channel: "渠道", choosePeople: "选择收件人", chooseScenario: "选择场景",
  noChannel: "未指定", viewBrief: "查看简报", copy: "复制结果", copied: "已复制", copyFailed: "无法复制结果。",
  form: "结构化", text: "纯文本", summary: "结论", points: "要点", ask: "请求", options: "选项",
  deadline: "截止", addPoint: "添加要点", addOption: "添加选项", remove: "移除",
  preview: "预览", previewSub: "发出去的样子", previewEmpty: "通过检查接口渲染的草稿会显示在这里。",
  over: "行数上限", lines: "行", chars: "字", questions: "个问题", emoji: "表情",
  autosave: "改动后自动重新检查", run: "立即检查", checking: "正在检查草稿…",
  blocked: "已拦截", blockedSub: "有必须遵守的规则未通过，修改后再使用。",
  revise: "需修改", reviseSub: "按建议修改后重新检查。",
  pass: "通过", passSub: "所有程序检查均已通过。", ready: "等待检查",
  stepRecipient: "选收件人", stepScenario: "选场景", stepDraft: "写草稿", approval: "需要本人先过目",
  quiet: "免打扰", failed: "未通过", passed: "已通过", pending: "需要判断", unevaluated: "尚未评分",
  must: "必须", should: "建议", avoid: "避免", guide: "仅指导", program: "程序检查",
  judge: "人工判断", approvalRule: "本人审批", source: "来源", recipient: "取值对象",
  layers: "合成顺序", layersSub: "点击一层，查看它的贡献", global: "通用原则",
  selected: "已选择", locale: "语言地区", role: "角色", person: "联系人", knobs: "语气与篇幅", rules: "规则",
  trigger: "会触发的检查", disabled: "已关闭", noItems: "这一层没有生效项。", all: "全部层级",
  noRole: "无主要角色", findContact: "搜索联系人", noContacts: "未找到联系人", contactEmpty: "选择联系人查看详情。",
  identities: "身份", preferences: "个人偏好", notes: "备注", personalRules: "个人规则",
  roleDefault: "角色默认值", reveal: "显示身份", hide: "隐藏身份", noData: "暂无内容。",
  init: "用 a2h init 初始化本地策略。要试用合成联系人，请运行 a2h policy apply --file examples/people.yaml。",
  emptyDirectory: "通讯录还是空的。", noMatches: "无匹配项", actions: "页面", close: "关闭",
  history: "最近检查", previous: "上一次", latest: "本次", current: "当前草稿",
  noSelection: "选择收件人和场景，查看生效策略。", skip: "跳到正文",
}

const settingNames: Record<string, [string, string]> = {
  formality: ["Formality", "正式程度"], directness: ["Directness", "直接程度"], warmth: ["Warmth", "温度"],
  "length.level": ["Length", "篇幅"], "length.max_lines": ["Line limit", "行数上限"], "length.max_chars": ["Character limit", "字数上限"],
  emoji: ["Emoji", "表情"], structure: ["Structure", "结构"], language: ["Language", "语言"],
  ask_style: ["Request style", "提问方式"], "timing.quiet_hours": ["Quiet hours", "免打扰"], honorific: ["Form of address", "称呼"],
  "timing.timezone": ["Time zone", "时区"], "timing.cooldown_minutes": ["Cooldown (minutes)", "冷却（分钟）"],
}
const settingValues: Record<string, [string, string]> = {
  none: ["None", "不使用"], few: ["A few", "少量"], free: ["Allowed", "允许"], very_short: ["Very short", "很短"],
  short: ["Short", "短"], medium: ["Medium", "中等"], long: ["Long", "长"], zh: ["Chinese", "中文"], en: ["English", "英文"],
  mixed: ["Mixed", "中英混用"], conclusion_first: ["Conclusion first", "先说结论"], context_first: ["Context first", "先说背景"],
  bullets: ["Bullet points", "要点列表"], options: ["Offer options", "给选项"], open: ["Open question", "开放式提问"],
}
const checkNames: Record<string, [string, string]> = {
  disclosure: ["Sensitive information", "敏感信息"],
  max_lines: ["Line limit", "行数上限"], max_chars: ["Character limit", "字数上限"], emoji_max: ["Emoji limit", "表情上限"],
  question_max: ["Question limit", "问题数上限"], mention_max: ["Mention limit", "提及上限"], commitment_terms: ["Commitment language", "承诺用语"],
  secret_patterns: ["Credentials", "凭证"], link_domain_allow: ["Allowed links", "链接域名"], language_is: ["Language", "语言"],
  forbid_terms: ["Forbidden terms", "禁用词"], require_any: ["Required terms", "必备词"], regex_forbid: ["Forbidden pattern", "禁用模式"],
}
export function stringsFor(locale: string) {
  const chinese = /^zh\b/i.test(locale)
  const t = (key: Key) => chinese ? zh[key] : en[key]
  const phrasing = (english: string, simplified: string) => chinese ? simplified : english
  return {
    locale, chinese, t, phrasing,
    settingName: (key: string) => settingNames[key] ? phrasing(...settingNames[key]) : key,
    settingValue: (value: unknown) => typeof value === "string" && settingValues[value] ? phrasing(...settingValues[value]) : String(value),
    checkName: (key: string) => checkNames[key] ? phrasing(...checkNames[key]) : key,
    enforcement: (key: string) => ({ check: t("program"), guide: t("guide"), judge: t("judge"), approval: t("approvalRule") })[key] ?? key,
  }
}

export function familiarityName(level: import("./api").Familiarity) {
  return level === "close" ? "closeContact" : level
}

export type Strings = ReturnType<typeof stringsFor>
export const StringsContext = createContext(stringsFor("en"))
export const useStrings = () => useContext(StringsContext)
