// The v0.5 workbench end to end on the real API (docs/api.md): people, rules,
// what to keep in mind, trying a message, the judge, messages and the to-do list.
import { spawn, execFileSync, type ChildProcess } from "node:child_process"
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { test, expect, type Page } from "@playwright/test"
import AxeBuilder from "@axe-core/playwright"

const root = resolve(process.cwd(), "..")
const binary = join(root, "bin", "a2h")
let home: string
let server: ChildProcess
let startupURL: string

test.beforeEach(async ({ locale }) => {
  home = mkdtempSync(join(tmpdir(), "a2h-v05-"))
  const env = { ...process.env, A2H_HOME: home }
  const english = locale === "en-US"
  execFileSync(binary, ["init", "--lang", english ? "en" : "zh"], { env })
  execFileSync(binary, ["policy", "apply", "--file", join(root, "examples", english ? "en/people.yaml" : "people.yaml")], { env })
  server = spawn(binary, ["ui", "--no-open", "--format", "json"], { env })
  startupURL = await new Promise<string>((resolve, reject) => {
    let stdout = ""
    server.stdout?.on("data", (data) => { stdout += data; try { resolve(JSON.parse(stdout).url) } catch { /* wait */ } })
    server.once("exit", (code) => reject(new Error(`a2h ui exited ${code}`)))
  })
})

test.afterEach(async () => {
  if (server?.exitCode === null) {
    const stopped = new Promise((resolve) => server.once("exit", resolve))
    server.kill()
    await stopped
  }
  if (home) rmSync(home, { recursive: true, force: true })
})

function a2h(...args: string[]) {
  return JSON.parse(execFileSync(binary, [...args, "--format", "json"], { env: { ...process.env, A2H_HOME: home } }).toString())
}

/** draft check on stdin; exit codes 20-22 are verdicts, not failures. */
function draftCheck(to: string, text: string): { check_id: string; verdict: string } {
  try {
    return JSON.parse(execFileSync(binary, ["draft", "check", "--to", to, "--file", "-", "--format", "json"], { env: { ...process.env, A2H_HOME: home }, input: JSON.stringify({ text }) }).toString())
  } catch (e) {
    return JSON.parse(String((e as { stdout: Buffer }).stdout))
  }
}

/** A judge command that answers every question "fine" after a pause, so the hard-rules-first state is visible. */
function fakeJudge(delaySeconds: number) {
  const file = join(home, "fake-judge.mjs")
  writeFileSync(file, `#!/usr/bin/env node
let input = ""
process.stdin.on("data", (d) => { input += d })
process.stdin.on("end", () => setTimeout(() => {
  const { questions } = JSON.parse(input)
  process.stdout.write(JSON.stringify({ answers: questions.map((q) => ({ rule_id: q.id, ok: true, quote: "", reason: "Fine." })) }))
}, ${delaySeconds * 1000}))
`)
  chmodSync(file, 0o755)
  return file
}

async function open(page: Page, hash: string) {
  await page.goto(startupURL)
  await expect(page).not.toHaveURL(/token=/)
  await page.goto(page.url().replace(/#.*$/, "") + "#" + hash)
}

async function noAxeViolations(page: Page) {
  const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze()
  expect(result.violations.map(({ id, nodes }) => ({ id, targets: nodes.map((node) => node.target) }))).toEqual([])
}

test.describe("people zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1360, height: 900 } })

  test("shows all of a person's rules by source, and turns one off and back on", async ({ page }) => {
    await open(page, "people/c_zhang")
    const rules = page.getByRole("region", { name: "张总的全部规矩" })
    await expect(rules.locator(".rule-source-head").filter({ hasText: "所有人" })).toBeVisible()
    await expect(rules.locator(".rule-source-head").filter({ hasText: "老板" })).toBeVisible()
    await expect(rules.locator(".rule-source-head").filter({ hasText: "只对 TA" })).toBeVisible()
    const builtin = rules.locator(".rule-row").filter({ hasText: "不否认自己是 agent" })
    await expect(builtin.getByRole("button")).toHaveCount(0)
    const row = rules.locator(".rule-row").filter({ hasText: "先说结论或请求" })
    await row.hover()
    await row.getByRole("button", { name: "对 TA 关掉" }).click()
    await expect(row).toHaveClass(/\boff\b/)
    await expect(row).toContainText("对 TA 关掉了")
    expect(a2h("contact", "get", "--id", "c_zhang").disable_rules).toContain("conclusion_first")
    await row.getByRole("button", { name: "恢复" }).click()
    await expect(row).not.toHaveClass(/\boff\b/)
    await noAxeViolations(page)
  })

  test("adds a rule to a tag after showing who it affects", async ({ page }) => {
    await open(page, "people/c_zhang")
    const rules = page.getByRole("region", { name: "张总的全部规矩" })
    await rules.locator(".rule-source-head").filter({ hasText: "决策人" }).getByRole("button", { name: "加一条" }).click()
    const dialog = page.getByRole("dialog", { name: "加一条规矩" })
    await expect(dialog.getByRole("note")).toContainText("会影响 1 个人")
    await expect(dialog.getByRole("note")).toContainText("张总")
    await dialog.getByRole("textbox", { name: "一句话" }).fill("拍板的事给两个选项")
    await dialog.getByRole("button", { name: "最好" }).click()
    await dialog.getByRole("button", { name: "加上" }).click()
    await expect(dialog).toHaveCount(0)
    const tagged = rules.locator(".rule-source-group").filter({ hasText: "决策人" })
    await expect(tagged.locator(".rule-row").filter({ hasText: "拍板的事给两个选项" })).toBeVisible()
    await expect(tagged.locator(".rule-tag")).toHaveText(["最好"])
  })

  test("creates a contact with two accounts and deletes it, keeping messages", async ({ page }) => {
    await open(page, "people")
    await page.getByRole("button", { name: "新建联系人" }).click()
    const dialog = page.getByRole("dialog", { name: "新建联系人" })
    await dialog.getByRole("textbox", { name: "名字 *" }).fill("赵工")
    await dialog.getByRole("textbox", { name: "称呼" }).fill("赵工")
    await dialog.getByRole("combobox", { name: /^关系/ }).click()
    await page.getByRole("option", { name: "平级" }).click()
    await dialog.getByRole("textbox", { name: "标签" }).fill("支付, 新同事")
    await dialog.getByRole("combobox", { name: /^平台/ }).first().click()
    await page.getByRole("option", { name: "飞书" }).click()
    await dialog.locator(".account-row input:not([type])").first().fill("ou_example_zhao")
    await dialog.getByRole("button", { name: "加一个账号" }).click()
    await dialog.getByRole("combobox", { name: /^平台/ }).nth(1).click()
    await page.getByRole("option", { name: "Slack" }).click()
    await dialog.locator(".account-row input:not([type])").nth(1).fill("U0EXAMPLE9")
    await dialog.getByRole("button", { name: "创建" }).click()
    await expect(dialog).toHaveCount(0)
    const detail = page.locator(".person-page")
    await expect(detail.getByRole("heading", { name: "赵工", exact: true, level: 2 })).toBeVisible()
    await expect(detail.locator(".contact-tags")).toContainText("新同事")
    const contact = a2h("contact", "get", "--id", "c_zhao")
    expect(contact.accounts.map((a: { platform: string }) => a.platform).sort()).toEqual(["lark", "slack"])
    expect(contact.accounts.find((a: { platform: string }) => a.platform === "lark").primary).toBe(true)

    await detail.getByRole("button", { name: "删除赵工" }).click()
    const confirm = page.getByRole("dialog", { name: "删除赵工？" })
    await expect(confirm).toContainText("消息记录保留（0 条）")
    await confirm.getByRole("button", { name: "删除" }).click()
    await expect(confirm).toHaveCount(0)
    await expect(page.locator(".contact-list").getByText("赵工")).toHaveCount(0)
  })

  test("adds a tag to several people at once and marks a chat's key member", async ({ page }) => {
    await open(page, "people")
    await page.getByRole("checkbox", { name: "选择李工" }).check()
    await page.getByRole("checkbox", { name: "选择周工" }).check()
    const bar = page.getByRole("toolbar", { name: "已选的人" })
    await expect(bar).toContainText("已选 2 人")
    await bar.getByRole("combobox", { name: "要加的标签" }).fill("值班")
    await bar.getByRole("combobox", { name: "要加的标签" }).press("Enter")
    await expect.poll(() => a2h("contact", "get", "--id", "c_zhou").tags).toContain("值班")
    expect(a2h("contact", "get", "--id", "c_li").tags).toContain("值班")

    await page.locator(".contact-list").getByRole("button", { name: /支付项目对接群/ }).click()
    const member = page.locator(".person-page .kv").filter({ hasText: "周工" })
    await member.getByRole("button", { name: "关键成员" }).click()
    await expect(member.getByRole("button", { name: "关键成员" })).toHaveAttribute("aria-pressed", "true")
  })
})

test.describe("rules en dark", () => {
  test.use({ locale: "en-US", colorScheme: "dark", viewport: { width: 1360, height: 900 } })

  test("adds, edits and deletes a role's rule; built-in rules stay read only", async ({ page }) => {
    await open(page, "rules")
    await page.locator(".layer-list .contact-row").filter({ hasText: "Manager" }).click()
    await expect(page.locator(".layer-head")).toContainText("Affects 2")
    const panel = page.locator(".scope-rules")
    await panel.getByRole("button", { name: "Add a rule" }).click()
    const dialog = page.getByRole("dialog", { name: "Add a rule" })
    await expect(dialog.getByRole("note")).toContainText("Affects 2 people")
    await dialog.getByRole("textbox", { name: "In one sentence" }).fill("Flag risks before Friday")
    await dialog.getByRole("button", { name: "Add", exact: true }).click()
    const row = panel.locator(".rule-row").filter({ hasText: "Flag risks before Friday" })
    await expect(row.locator(".rule-tag")).toHaveText("Must")
    await row.getByRole("button", { name: "Edit: Flag risks before Friday" }).click()
    const edit = page.getByRole("dialog", { name: "Edit the rule" })
    await edit.getByRole("button", { name: "Try not to" }).click()
    await edit.getByRole("button", { name: "Save" }).click()
    await expect(row.locator(".rule-tag")).toHaveText("Try not to")
    await row.getByRole("button", { name: "Delete: Flag risks before Friday" }).click()
    const confirm = page.getByRole("dialog", { name: "Delete this rule?" })
    await expect(confirm).toContainText("It applies to 2 people.")
    await confirm.getByRole("button", { name: "Delete" }).click()
    await expect(row).toHaveCount(0)
    await noAxeViolations(page)
  })

  test("creates, renames and deletes a tag, showing what deleting takes with it", async ({ page }) => {
    await open(page, "rules")
    await page.getByRole("button", { name: "Manage tags" }).click()
    const dialog = page.getByRole("dialog", { name: "Tags" })
    await dialog.getByRole("textbox", { name: "New tag" }).fill("on call")
    await dialog.getByRole("button", { name: "Add", exact: true }).click()
    const row = dialog.locator(".tag-manage .kv").filter({ hasText: "on call" })
    await expect(row).toContainText("0 people · 0 rules")
    await row.getByRole("button", { name: "Rename" }).click()
    await dialog.getByRole("textbox", { name: "New name" }).fill("on duty")
    await dialog.getByRole("textbox", { name: "New name" }).press("Enter")
    const renamed = dialog.locator(".tag-manage .kv").filter({ hasText: "on duty" })
    await expect(renamed).toBeVisible()
    await renamed.getByRole("button", { name: "Delete on duty" }).click()
    await expect(dialog.getByRole("alert")).toContainText("0 people lose the tag")
    await dialog.getByRole("alert").getByRole("button", { name: "Delete" }).click()
    await expect(dialog.locator(".tag-manage .kv").filter({ hasText: "on duty" })).toHaveCount(0)
  })
})

// Behaviours carried over from the v0.4 suite that the new pages keep.
const avatarPNG = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAFklEQVR4nGNgYPj/n4GBgYGB4T+QAQAz+AT9IMhcOAAAAABJRU5ErkJggg==", "base64")

test.describe("workbench zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1360, height: 700 } })

  test("redeems the entry link once, needs the session, and never scrolls the window", async ({ page, browser }) => {
    await page.goto(startupURL)
    await expect(page).not.toHaveURL(/token=/)
    await expect(page.getByRole("heading", { name: "待处理", exact: true })).toBeVisible()
    const clean = page.url()
    const stranger = await browser.newContext()
    const other = await stranger.newPage()
    const response = await other.goto(clean)
    expect(response?.status()).toBe(401)
    expect(await response?.json()).toMatchObject({ error: "session_required" })
    const reused = await other.goto(startupURL)
    expect(reused?.status()).toBe(401)
    await stranger.close()

    await page.goto(clean.replace(/#.*$/, "") + "#people/c_zhang")
    const detail = page.locator(".person-page")
    await expect(detail.getByRole("heading", { name: "张总", level: 2 })).toBeVisible()
    await detail.evaluate((element) => { element.scrollTop = element.scrollHeight })
    expect(await detail.evaluate((element) => element.scrollTop)).toBeGreaterThan(0)
    expect(await page.locator(".list-body").evaluate((element) => element.scrollTop)).toBe(0)
    expect(await page.evaluate(() => ({ height: document.documentElement.scrollHeight, inner: innerHeight, y: scrollY }))).toEqual({ height: 700, inner: 700, y: 0 })
    await expect(page.locator(".app-version")).toHaveText(/^a2h \S+$/)
  })

  test("switches appearance and language live, and follows the system in System mode", async ({ page }) => {
    await open(page, "settings")
    const appearance = page.getByRole("group", { name: "外观" }).first()
    await appearance.getByRole("button", { name: "深色" }).click()
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark")
    expect(await page.evaluate(() => localStorage.getItem("a2h-ui-theme"))).toBe("dark")
    await appearance.getByRole("button", { name: "跟随系统" }).click()
    await page.emulateMedia({ colorScheme: "dark" })
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark")
    await page.emulateMedia({ colorScheme: "light" })
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light")

    await page.getByRole("combobox", { name: "界面语言" }).click()
    await page.getByRole("option", { name: "English" }).click()
    await expect(page.locator("html")).toHaveAttribute("lang", "en")
    await expect(page).toHaveTitle("Settings · agent2human")
    await expect(page.getByRole("link", { name: "People" })).toBeVisible()
    await page.reload()
    await expect(page.getByRole("link", { name: "People" })).toBeVisible()
    await page.getByRole("combobox", { name: "Interface language" }).click()
    await page.getByRole("option", { name: "System" }).click()
    await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN")
    await noAxeViolations(page)
  })

  test("lands setup review on unconfirmed people; confirming one and then all finishes setup", async ({ page }) => {
    a2h("setup", "import", "--file", join(root, "examples", "setup", "candidates.json"))
    a2h("setup", "apply")
    const guessed = (a2h("contact", "list") as { id: string; name: string; confirmed_by_user: boolean }[]).filter((c) => !c.confirmed_by_user)
    expect(guessed.length).toBeGreaterThan(1)
    await page.goto(`${startupURL}&page=setup`)
    await expect(page).toHaveURL(/#people$/)
    await expect(page.getByRole("button", { name: /^未确认/ })).toHaveAttribute("aria-pressed", "true")
    const list = page.locator(".contact-list .contact-row")
    await expect(list.filter({ has: page.locator(".guess-mark") })).toHaveCount(guessed.length)
    await list.filter({ hasText: guessed[0].name }).click()
    const banner = page.locator(".person-page .guess-banner")
    await expect(banner).toBeVisible()
    await banner.getByRole("button", { name: "没问题" }).click()
    await expect(banner).toHaveCount(0)
    expect(a2h("contact", "get", "--id", guessed[0].id).confirmed_by_user).toBe(true)

    const setup = page.getByRole("region", { name: "导入" })
    await setup.getByRole("button", { name: "全部确认" }).click()
    await expect(setup).toContainText("导入已确认")
    expect(a2h("setup", "status").done).toBe(true)
  })

  test("edits a contact and its photo, and marks writing in their name", async ({ page }) => {
    try { execFileSync(binary, ["contact", "update", "--id", "c_wang", "--identity-mode", "as_user", "--dry-run"], { env: { ...process.env, A2H_HOME: home } }) } catch { /* a dry run exits 10 */ }
    a2h("contact", "update", "--id", "c_wang", "--identity-mode", "as_user")
    await open(page, "people/c_wang")
    const detail = page.locator(".person-page")
    await expect(detail.locator(".person-fact").filter({ hasText: "署名" })).toContainText("以你的名义")
    await detail.getByRole("button", { name: "编辑" }).click()
    const form = page.getByRole("form", { name: "编辑王经理" })
    await form.getByRole("textbox", { name: "职位" }).fill("研发总监")
    await form.getByLabel("选择头像").setInputFiles({ name: "photo.png", mimeType: "image/png", buffer: avatarPNG })
    await expect(detail.locator(".contact-header .avatar img")).toBeVisible()
    await form.getByRole("button", { name: "保存" }).click()
    await expect(form).toHaveCount(0)
    await expect(detail.locator(".contact-header")).toContainText("研发总监")
    const saved = a2h("contact", "get", "--id", "c_wang")
    expect(saved.title).toBe("研发总监")
    expect(saved.has_avatar).toBe(true)
    await expect(page.locator(".contact-list").getByRole("button", { name: /王经理/ }).locator(".avatar img")).toBeVisible()
  })

  test("shows settings in effect, with the layers they override folded away", async ({ page }) => {
    await open(page, "people/c_zhang")
    const row = page.locator(".setting-row").filter({ hasText: "字数上限" })
    await expect(row.locator("b")).toHaveText("300")
    const more = row.getByRole("button", { name: /^覆盖了 \d+ 层$/ })
    await expect(row.locator(".overridden-list")).toHaveCount(0)
    await more.click()
    await expect(row.locator(".overridden-list li")).not.toHaveCount(0)
    await expect(row.locator(".overridden-list")).toContainText("所有人")
    await expect(page.locator(".setting-row").filter({ hasText: "亲近程度" })).toBeVisible()
  })
})

test.describe("search en dark", () => {
  test.use({ locale: "en-US", colorScheme: "dark", viewport: { width: 1360, height: 900 } })

  test("finds people, chats, tags and rules with the keyboard and jumps to them", async ({ page }) => {
    await open(page, "inbox")
    await page.keyboard.press("Control+k")
    const box = page.getByRole("combobox", { name: "Search people, chats, tags and rules" })
    await expect(box).toBeFocused()
    await box.fill("riley")
    await expect(page.getByRole("option").first()).toContainText("Riley Park")
    await box.press("Enter")
    await expect(page).toHaveURL(/#people\/c_riley$/)
    await expect(page.locator(".person-page").getByRole("heading", { name: "Riley Park", level: 2 })).toBeVisible()

    await page.getByRole("button", { name: /^Search people and rules/ }).click()
    await box.fill("quiet hours")
    await expect(page.getByRole("option").filter({ hasText: "Rule" }).first()).toBeVisible()
    await box.press("Enter")
    await expect(page).toHaveURL(/#rules\/global$/)
    await expect(page.locator(".layer-head h2")).toHaveText("Everyone")

    await page.keyboard.press("Control+k")
    await box.fill("payments")
    const chat = page.getByRole("option").filter({ hasText: "Chat" }).first()
    await expect(chat).toBeVisible()
    await box.press("ArrowDown")
    await chat.click()
    await expect(page).toHaveURL(/#people\/g_/)
    await page.keyboard.press("Control+k")
    await box.fill("zzzz")
    await expect(page.getByText("Nothing found")).toBeVisible()
    await noAxeViolations(page)
    await page.keyboard.press("Escape")
    await expect(box).toHaveCount(0)
  })
})

test.describe("checking zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1360, height: 900 } })

  test("shows what to keep in mind for a person, by what the message is about, with why", async ({ page }) => {
    await open(page, "people/c_zhang")
    const guide = page.getByRole("region", { name: "跟张总说话要注意" })
    const about = guide.getByRole("group", { name: "要说的事" })
    await expect(about.getByRole("button", { name: "随便说说" })).toHaveAttribute("aria-pressed", "true")
    const lines = guide.locator(".guide-lines > li")
    await expect(lines.first()).toBeVisible()
    await expect(guide.locator(".guide-lines")).not.toContainText("坏消息开门见山")
    await about.getByRole("button", { name: "汇报坏消息" }).click()
    await expect(about.getByRole("button", { name: "汇报坏消息" })).toHaveAttribute("aria-pressed", "true")
    const early = lines.filter({ hasText: "坏消息开门见山" })
    await early.locator("summary").click()
    await expect(early.locator("details p")).toHaveText("为什么：要说的事 · 汇报坏消息")
    await noAxeViolations(page)
  })

  test("blocks an insult at once, highlights it, and never says it can go out without a judge", async ({ page }) => {
    await open(page, "people/c_li")
    const panel = page.getByRole("region", { name: "试写一条" })
    const box = panel.getByRole("textbox", { name: "要发的话" })
    await box.fill("你这个蠢货，方案明天再说")
    await expect(panel.getByRole("status")).toHaveText("不能发")
    await expect(panel.locator(".try-text mark")).toHaveText("蠢货")
    await expect(panel.locator(".try-issues")).toContainText("不骂人")
    await expect(panel.locator(".checked-what")).toContainText("已经不能发了")
    await box.fill("接口文档我今晚更新，明早给你")
    await expect(panel.getByRole("status")).toHaveText("硬规则没问题，语气没检查")
    await expect(panel.getByText("能发", { exact: true })).toHaveCount(0)
    await expect(panel.getByRole("link", { name: "去设置" })).toHaveAttribute("href", "#settings")
    await noAxeViolations(page)
  })

  test("shows what to keep in mind in a group chat and checks a message to it", async ({ page }) => {
    await open(page, "people/g_pay_chat")
    const guide = page.getByRole("region", { name: "在这个群里说话要注意" })
    await expect(guide.locator(".guide-lines")).toContainText("「薪酬」")
    const panel = page.getByRole("region", { name: "试写一条" })
    await expect(panel).toContainText("给支付项目对接群")
    await panel.getByRole("textbox", { name: "要发的话" }).fill("你这个蠢货")
    await expect(panel.getByRole("status")).toHaveText("不能发")
  })
})

test.describe("checking en dark", () => {
  test.use({ locale: "en-US", colorScheme: "dark", viewport: { width: 1440, height: 900 } })

  test("blocks what the recipient may not know, naming the topic and their level", async ({ page }) => {
    await open(page, "people/c_casey")
    const panel = page.getByRole("region", { name: "Try a message" })
    await panel.getByRole("textbox", { name: "Your message" }).fill("The contract amount is $50,000.")
    await expect(panel.getByRole("status")).toHaveText("Don't send")
    await expect(panel.locator(".try-text mark")).toHaveText("contract amount")
    const issue = panel.locator(".try-issues li").filter({ hasText: "Sensitive information" })
    await expect(issue).toContainText("Contract value and commercial terms")
    await expect(issue).toContainText("Casey Brooks may know up to: public")
    await noAxeViolations(page)
  })

  test("sets up a command judge, tries it, and shows hard rules first, then the judge's answer", async ({ page }) => {
    const judge = fakeJudge(1.5)
    await open(page, "settings")
    const settings = page.getByRole("region", { name: "Checking model" })
    await expect(settings.getByText("Not set up")).toBeVisible()
    await settings.getByRole("button", { name: "Your own command" }).click()
    await settings.getByRole("textbox", { name: "Command" }).fill(judge)
    await settings.getByRole("button", { name: "Save and try once" }).click()
    await expect(settings.getByRole("status")).toContainText("Works")
    expect(a2h("judge", "show").type).toBe("command")
    await noAxeViolations(page)

    await page.goto(page.url().replace(/#.*$/, "") + "#people/c_alex")
    const panel = page.getByRole("region", { name: "Try a message" })
    await panel.getByRole("textbox", { name: "Your message" }).fill("I'll update the API doc tonight and send it over tomorrow morning.")
    await expect(panel.getByRole("status")).toHaveText("Hard rules are fine; tone not judged yet")
    await expect(panel.getByRole("status")).toHaveText("Good to send", { timeout: 10_000 })
    await expect(panel.locator(".checked-what .judged-by")).toHaveText(/^Command · /)

    await page.goto(page.url().replace(/#.*$/, "") + "#settings")
    await settings.getByRole("button", { name: "Turn off" }).click()
    await expect(settings.getByText("Not set up")).toBeVisible()
    expect(a2h("judge", "show").configured).toBe(false)
  })

  test("lists what needs you, filters the message log and shows who judged a message", async ({ page }) => {
    const checked = draftCheck("c_dana", "Payments migration is done; rollback plan is in the doc.")
    a2h("message", "log", "add", "--to", "c_dana", "--method", "api", "--status", "sent", "--check-id", checked.check_id, "--text", "Payments migration is done; rollback plan is in the doc.", "--platform", "lark")
    a2h("message", "log", "add", "--to", "c_alex", "--method", "human", "--status", "sent", "--text", "Ok, will look tonight", "--platform", "wechat")
    await open(page, "inbox")
    await expect(page.getByRole("navigation", { name: "Pages" }).getByRole("link", { name: /^To do/ })).toContainText("2")
    const unchecked = page.getByRole("region", { name: "Sent without a check" })
    await expect(unchecked).toContainText("To Alex Kim")
    await expect(page.getByRole("region", { name: "Sent without your check" })).toContainText("To Dana Chen")
    await noAxeViolations(page)
    await unchecked.getByRole("button", { name: "Open To Alex Kim" }).click()
    await expect(page).toHaveURL(/#messages\/ml_/)
    const details = page.getByRole("region", { name: "Message", exact: true })
    await expect(details).toContainText("Ok, will look tonight")
    await expect(details).toContainText("Not checked")

    const log = page.getByRole("list", { name: "Messages" })
    await expect(log.getByRole("listitem")).toHaveCount(2)
    await page.getByRole("button", { name: "Sent without your check", exact: true }).click()
    await expect(log.getByRole("listitem")).toHaveCount(1)
    await log.getByRole("button", { name: /Dana Chen/ }).click()
    await expect(details).toContainText("Hard rules fine, tone not checked")
    await expect(details.locator(".judged-by")).toHaveText("Not checked")
    await page.getByRole("button", { name: "In your name", exact: true }).click()
    await expect(page.getByText("No messages match.")).toBeVisible()
    await noAxeViolations(page)
  })
})
