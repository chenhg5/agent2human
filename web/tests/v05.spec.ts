// The v0.5 workbench end to end on the real API (docs/api.md): people, rules,
// what to keep in mind, trying a message, the judge, messages and the to-do list.
import { spawn, execFileSync, type ChildProcess } from "node:child_process"
import { createServer, type Server } from "node:http"
import { chmodSync, copyFileSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { test, expect, type Page } from "@playwright/test"
import AxeBuilder from "@axe-core/playwright"

const root = resolve(process.cwd(), "..")
const binary = join(root, "bin", "a2h")
let home: string
let server: ChildProcess
let startupURL: string
// A stand-in TypeSafe key for the fake service below; a2h reads keys from the environment by name.
process.env.A2H_FAKE_TYPESAFE_KEY = "fake-key"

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

async function signIn(page: Page, entry = startupURL) {
  await page.goto(entry)
  await page.getByRole("button", { name: /^(进入工作台|Open workbench)$/ }).click()
  await expect(page).not.toHaveURL(/token=/)
  await expect(page.getByRole("navigation", { name: /^(Pages|页面)$/ })).toBeVisible()
}

async function open(page: Page, hash: string) {
  await signIn(page)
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
    const rules = page.getByRole("region", { name: "张总的规矩" })
    await expect(rules.locator(".rule-source-head").filter({ hasText: "任何场合" })).toBeVisible()
    await expect(rules.locator(".rule-source-head").filter({ hasText: "工作沟通" })).toContainText("挂在「私聊」上")
    await expect(rules.locator(".rule-source-head").filter({ hasText: "老板" })).toBeVisible()
    await expect(rules.locator(".rule-source-head").filter({ hasText: "只对 TA" })).toBeVisible()
    await expect(rules.getByText("a2h 内置")).toHaveCount(0)
    const formerlyBuiltin = rules.locator(".rule-source-group").filter({ hasText: "任何场合" }).locator(".rule-row").filter({ hasText: "不否认自己是 agent" })
    await expect(formerlyBuiltin.getByRole("link")).toHaveAttribute("href", /#rules\/global\/no_denying_agent$/)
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

  test("asks before turning off a rule that must hold, then turns it off for one person", async ({ page }) => {
    await open(page, "people/c_zhang")
    const rules = page.getByRole("region", { name: "张总的规矩" })
    const row = rules.locator(".rule-row").filter({ hasText: "不骂人、不贬低人" })
    await row.hover()
    await row.getByRole("button", { name: "对 TA 关掉" }).click()
    const dialog = page.getByRole("dialog", { name: "对张总关掉这条？" })
    await expect(dialog.getByRole("note")).toHaveText("这条是一定要遵守的，关掉后 agent 给 TA 写的东西不会再检查这一点")
    await noAxeViolations(page)
    await dialog.getByRole("button", { name: "不关了" }).click()
    await expect(dialog).toHaveCount(0)
    await expect(row).not.toHaveClass(/\boff\b/)
    expect(a2h("contact", "get", "--id", "c_zhang").disable_rules ?? []).not.toContain("no_insults")

    await row.hover()
    await row.getByRole("button", { name: "对 TA 关掉" }).click()
    await dialog.getByRole("button", { name: "关掉" }).click()
    await expect(row).toHaveClass(/\boff\b/)
    expect(a2h("contact", "get", "--id", "c_zhang").disable_rules).toContain("no_insults")
    expect(draftCheck("c_zhang", "张总，这事怪李工那个蠢货").verdict).not.toBe("blocked")
    await row.getByRole("button", { name: "恢复" }).click()
    await expect(row).not.toHaveClass(/\boff\b/)
    expect(draftCheck("c_zhang", "张总，这事怪李工那个蠢货").verdict).toBe("blocked")
  })

  test("adds a rule to a tag after showing who it affects", async ({ page }) => {
    await open(page, "people/c_zhang")
    const rules = page.getByRole("region", { name: "张总的规矩" })
    await rules.locator(".rule-source-head").filter({ hasText: "决策人" }).getByRole("button", { name: "加一条" }).click()
    const dialog = page.getByRole("dialog", { name: "加一条规矩" })
    await expect(dialog.getByRole("note")).toContainText("会影响 1 个人")
    await expect(dialog.getByRole("note")).toContainText("张总")
    await dialog.getByRole("textbox", { name: "一句话" }).fill("拍板的事给两个选项")
    await dialog.getByRole("button", { name: "最好" }).click()
    await addRuleKeepingBoth(dialog, "加上", "两条都留着") // the conflict hint may ask; both rules stay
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
    await dialog.getByRole("combobox", { name: "平台" }).first().fill("lark")
    await dialog.locator(".account-row input:not([type])").first().fill("ou_example_zhao")
    await dialog.getByRole("button", { name: "加一个账号" }).click()
    await dialog.getByRole("combobox", { name: "平台" }).nth(1).fill("slack")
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

    await page.getByRole("tab", { name: /^群/ }).click()
    await expect(page.getByRole("tabpanel", { name: "群" }).getByRole("button", { name: /李工/ })).toHaveCount(0)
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

  test("deletes the no-insults rule after saying what that means, and restores it as it came", async ({ page }) => {
    await open(page, "rules/global")
    const rules = page.locator(".scope-rules")
    const text = "No insults or belittling; address the issue, not the person"
    await rules.getByRole("button", { name: `Delete: ${text}` }).click()
    const dialog = page.getByRole("dialog", { name: "Delete this rule?" })
    await expect(dialog.getByRole("note")).toContainText("This rule is one to always follow. Once it is deleted, the messages the agent writes to 7 people: they are no longer checked for this.")
    await noAxeViolations(page)
    await dialog.getByRole("button", { name: "Delete" }).click()
    await expect(rules.getByText(text)).toHaveCount(0)
    expect((a2h("rule", "list") as { id: string }[]).map((r) => r.id)).not.toContain("no_insults")

    expect(draftCheck("c_dana", "Dana, Alex is an idiot.").verdict).not.toBe("blocked")

    await rules.getByRole("button", { name: "Restore default rules (1)" }).click()
    const restore = page.getByRole("dialog", { name: "Restore default rules" })
    await expect(restore).toContainText(text)
    await restore.getByRole("button", { name: "Restore" }).click()
    await expect(restore).toContainText("All default rules are back.")
    await restore.getByRole("button", { name: "Done" }).click()
    await expect(rules.locator(".rule-row").filter({ hasText: text })).toContainText("Must")
    await expect(rules.getByRole("button", { name: /^Restore default rules/ })).toHaveCount(0)
    expect(draftCheck("c_dana", "Dana, Alex is an idiot.").verdict).toBe("blocked")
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
    const visitor = await browser.newContext()
    const preview = await visitor.newPage()
    expect((await preview.goto(startupURL))?.status()).toBe(200)
    expect((await visitor.cookies()).length).toBe(0)
    await visitor.close()
    await signIn(page)
    await expect(page.getByRole("heading", { name: "首页", exact: true })).toBeVisible()
    const clean = page.url()
    const stranger = await browser.newContext({ locale: "en-US" })
    const other = await stranger.newPage()
    const response = await other.goto(clean)
    expect(response?.status()).toBe(401)
    await expect(other.getByText(/fresh URL/)).toBeVisible()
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
    await page.getByRole("button", { name: "设置" }).click()
    await expect(page.getByRole("dialog", { name: "设置" }).getByText(/^a2h \S+$/)).toBeVisible()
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
    await expect(page.getByRole("dialog", { name: "Settings" })).toBeVisible()
    await page.reload()
    await expect(page.getByRole("link", { name: "People" })).toBeVisible()
    await page.getByRole("button", { name: "Settings" }).click()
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
    await signIn(page, `${startupURL}&page=setup`)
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
    a2h("contact", "update", "--id", "c_wang", "--identity-mode", "as_user", "--yes")
    await open(page, "people/c_wang")
    const detail = page.locator(".person-page")
    await expect(detail.locator(".person-fact").filter({ hasText: "署名" })).toContainText("代你发，重要的先给你看")
    await detail.getByRole("button", { name: "编辑" }).click()
    const form = page.getByRole("form", { name: "编辑王经理" })
    await form.getByRole("textbox", { name: "职位" }).fill("研发总监")
    const familiarity = form.getByRole("radiogroup", { name: "熟悉程度" })
    await familiarity.getByRole("radio", { name: "熟悉" }).click()
    await expect(familiarity.getByRole("radio", { name: "熟悉" })).toHaveAttribute("aria-checked", "true")
    await familiarity.getByRole("radio", { name: "熟悉" }).press("ArrowRight")
    await expect(familiarity.getByRole("radio", { name: "亲近" })).toHaveAttribute("aria-checked", "true")
    await detail.getByLabel("选择头像").setInputFiles({ name: "photo.png", mimeType: "image/png", buffer: avatarPNG })
    const crop = page.getByRole("dialog", { name: "王经理的头像" })
    await expect(crop.getByRole("slider", { name: "缩放" })).toBeVisible()
    await crop.getByRole("button", { name: "用这张" }).click()
    await expect(crop).toHaveCount(0)
    await expect(detail.locator(".contact-header .avatar img")).toBeVisible()
    await form.getByRole("button", { name: "保存" }).click()
    await expect(form).toHaveCount(0)
    await expect(detail.locator(".contact-header")).toContainText("研发总监")
    const saved = a2h("contact", "get", "--id", "c_wang")
    expect(saved.title).toBe("研发总监")
    expect(saved.has_avatar).toBe(true)
    await expect(page.locator(".contact-list").getByRole("button", { name: /王经理/ }).locator(".avatar img")).toBeVisible()
  })

  test("folds the rules block, shows notes and responsibilities, and centres a lone name", async ({ page }) => {
    a2h("contact", "add", "--id", "c_yao", "--name", "姚安琪", "--role", "cross_team")
    a2h("contact", "update", "--id", "c_li", "--notes", "周二下午在客户现场，消息晚点回。")
    await open(page, "people/c_li")
    const about = page.getByRole("region", { name: "关于李工" })
    await expect(about).toContainText("支付接口")
    await expect(about).toContainText("周二下午在客户现场")
    const rules = page.getByRole("region", { name: "李工的规矩" })
    const toggle = rules.getByRole("button", { name: "李工的规矩" })
    await expect(toggle).toHaveAttribute("aria-expanded", "true")
    await toggle.click()
    await expect(toggle).toHaveAttribute("aria-expanded", "false")
    await expect(rules.locator(".rule-row")).toHaveCount(0)
    await expect(rules).toContainText(/生效 \d+ 条/)
    await page.reload()
    await expect(page.getByRole("button", { name: "李工的规矩" })).toHaveAttribute("aria-expanded", "false")
    await noAxeViolations(page)
    await page.goto(page.url().replace(/#.*$/, "") + "#people/c_yao")
    await expect(page.locator(".contact-header")).toHaveClass(/name-only/)
    await expect(page.getByRole("region", { name: "关于姚安琪" })).toHaveCount(0)
  })

  test("takes a large photo dropped on the header, crops and shrinks it, and removes it again", async ({ page }) => {
    await open(page, "people/c_li")
    const detail = page.locator(".person-page")
    await detail.getByRole("button", { name: "编辑" }).click()
    // A noisy 1600×1200 PNG, far over the server's 256 KB, dropped onto the header.
    const drop = await page.evaluateHandle(async () => {
      const canvas = document.createElement("canvas"); canvas.width = 1600; canvas.height = 1200
      const ctx = canvas.getContext("2d")!, data = ctx.createImageData(1600, 1200)
      for (let i = 0; i < data.data.length; i++) data.data[i] = (i * 2654435761) % 251
      ctx.putImageData(data, 0, 0)
      const blob = await new Promise<Blob>((r) => canvas.toBlob((b) => r(b!), "image/png"))
      const dt = new DataTransfer(); dt.items.add(new File([blob], "big.png", { type: "image/png" }))
      return { dt, size: blob.size }
    })
    expect(await drop.evaluate((d) => d.size)).toBeGreaterThan(256 * 1024)
    const header = detail.locator(".contact-header")
    await header.dispatchEvent("dragover", { dataTransfer: await drop.evaluateHandle((d) => d.dt) })
    await expect(header).toHaveClass(/dragging/)
    await header.dispatchEvent("drop", { dataTransfer: await drop.evaluateHandle((d) => d.dt) })
    const crop = page.getByRole("dialog", { name: "李工的头像" })
    await crop.getByRole("button", { name: "放大" }).click()
    await crop.getByRole("img", { name: /裁剪区域/ }).press("ArrowLeft")
    await noAxeViolations(page)
    await crop.getByRole("button", { name: "用这张" }).click()
    await expect(crop).toHaveCount(0)
    await expect(header.locator(".avatar img")).toBeVisible()
    expect(a2h("contact", "get", "--id", "c_li").has_avatar).toBe(true)
    await header.getByRole("button", { name: "移除头像" }).click()
    await expect(header.locator(".avatar img")).toHaveCount(0)
    expect(a2h("contact", "get", "--id", "c_li").has_avatar).toBeFalsy()
  })

  test("sets how messages are signed from the edit form", async ({ page }) => {
    await open(page, "people/c_li")
    const detail = page.locator(".person-page")
    await detail.getByRole("button", { name: "编辑" }).click()
    const signing = page.getByRole("form", { name: "编辑李工" }).getByRole("radiogroup", { name: "署名" })
    await expect(signing.getByRole("radio", { name: /署名 agent/ })).toBeChecked()
    await signing.getByRole("radio", { name: /代你发，不用审核/ }).click()
    const dialog = page.getByRole("dialog", { name: "给李工的消息怎么署名" })
    await expect(dialog.getByRole("radio", { name: /代你发，不用审核/ })).toBeChecked()
    await expect(dialog.getByRole("note")).toBeVisible()
    await dialog.getByRole("button", { name: "确定，代我发" }).click()
    await expect(dialog).toHaveCount(0)
    await expect(signing.getByRole("radio", { name: /代你发，不用审核/ })).toBeChecked()
    expect(a2h("contact", "get", "--id", "c_li").knobs.identity.mode).toBe("as_user_direct")
  })

  test("shows settings in effect, with the layers they override folded away", async ({ page }) => {
    await open(page, "people/c_zhang")
    const row = page.locator(".setting-row").filter({ hasText: "字数上限" })
    await expect(row.locator("b")).toHaveText("300")
    const more = row.getByRole("button", { name: /^覆盖了 \d+ 层$/ })
    await expect(row.locator(".overridden-list")).toHaveCount(0)
    await more.click()
    await expect(row.locator(".overridden-list li")).not.toHaveCount(0)
    await expect(row.locator(".overridden-list")).toContainText("对象 · 私聊")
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
    await expect(page).toHaveURL(/#rules\/pack:work$/)
    await expect(page.locator(".layer-head h2")).toHaveText("Work")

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

  test("says calmly when nothing needs you, and goes back and forth after jumping to a rule", async ({ page }) => {
    await open(page, "inbox")
    const empty = page.getByRole("region", { name: "都处理完了" })
    await expect(empty).toBeVisible()
    const watched = empty.getByRole("list", { name: "待处理在留意的事" })
    await expect(watched.getByRole("listitem")).toHaveCount(3)
    await expect(watched.locator(".todo-zero")).toHaveText(["0", "0", "0"])
    await noAxeViolations(page)

    await page.goto(page.url().replace(/#.*$/, "") + "#people/c_li")
    const back = page.locator(".toolbar").getByRole("button", { name: "后退" })
    const forward = page.locator(".toolbar").getByRole("button", { name: "前进" })
    await expect(forward).toBeDisabled()
    await page.locator(".person-page .rule-open").first().click()
    await expect(page).toHaveURL(/#rules\//)
    await expect(back).toBeEnabled()
    await back.click()
    await expect(page).toHaveURL(/#people\/c_li$/)
    await expect(forward).toBeEnabled()
    await forward.click()
    await expect(page).toHaveURL(/#rules\//)
    await expect(forward).toBeDisabled()
  })

  test("opens each rule where it is kept, and changes a setting for one person", async ({ page }) => {
    await open(page, "people/c_zhang")
    const rules = page.getByRole("region", { name: "张总的规矩" })
    await expect(rules.locator(".rule-source-head").filter({ hasText: "a2h 内置" }).getByRole("link")).toHaveCount(0)
    await rules.locator(".rule-row").filter({ hasText: "先说结论或请求" }).getByRole("link").click()
    await expect(page).toHaveURL(/#rules\/pack%3Awork\//)
    const focused = page.locator(".scope-rules .rule-row.focused")
    await expect(focused).toContainText("先说结论或请求")
    await expect(focused).toBeInViewport()
    await page.goBack()

    const how = page.getByRole("region", { name: "说话方式" })
    await how.getByRole("button", { name: "改「正式程度」" }).click()
    const dialog = page.getByRole("dialog", { name: "改「正式程度」" })
    await expect(dialog.getByRole("button", { name: "只对张总" })).toHaveAttribute("aria-pressed", "true")
    await dialog.getByRole("radiogroup", { name: "改成" }).getByRole("radio", { name: "5 / 5" }).click()
    await expect(dialog.getByRole("radio", { name: "5 / 5" })).toHaveAttribute("aria-checked", "true")
    await noAxeViolations(page)
    await dialog.getByRole("button", { name: "保存" }).click()
    await expect(dialog).toHaveCount(0)
    const row = how.locator(".setting-row").filter({ hasText: "正式程度" })
    await expect(row.getByRole("img", { name: "5 / 5" })).toBeVisible()
    await expect(row).toContainText("只对 TA")
    expect(a2h("contact", "get", "--id", "c_zhang").knobs.formality).toBe(5)

    await how.getByRole("button", { name: "改「正式程度」" }).click()
    await dialog.getByRole("button", { name: "不再单独给 TA 设" }).click()
    await expect(row).not.toContainText("只对 TA")
  })

  test("folds the sidebar from the top bar, keeps the list, and resizes the list", async ({ page }) => {
    await open(page, "people/c_zhang")
    const list = page.locator(".contact-list")
    const before = (await list.boundingBox())!.width
    const splitter = page.getByRole("separator", { name: "列表宽度" })
    await splitter.focus()
    await page.keyboard.press("ArrowRight")
    await page.keyboard.press("ArrowRight")
    await expect.poll(async () => (await list.boundingBox())!.width).toBe(before + 40)
    const box = (await splitter.boundingBox())!
    await page.mouse.move(box.x + 1, box.y + 200)
    await page.mouse.down()
    await page.mouse.move(box.x - 59, box.y + 200, { steps: 4 })
    await page.mouse.up()
    await expect.poll(async () => (await list.boundingBox())!.width).toBe(before - 20)

    await expect(page.getByRole("button", { name: "收起列表" })).toHaveCount(0)
    const toggle = page.locator(".toolbar").getByRole("button", { name: "收起侧栏" })
    await toggle.click()
    await expect(page.locator(".app-shell")).toHaveClass(/sidebar-folded/)
    await expect(page.getByRole("navigation", { name: "页面" }).getByRole("link", { name: "人" })).toBeVisible()
    await expect(page.getByRole("heading", { name: "人", level: 1 })).toBeAttached()
    await noAxeViolations(page)
    await page.reload()
    await expect(page.locator(".app-shell")).toHaveClass(/sidebar-folded/)
    await page.locator(".toolbar").getByRole("button", { name: "展开侧栏" }).click()
    await expect.poll(async () => (await list.boundingBox())!.width).toBe(before - 20)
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

  test("checks a message to a group chat", async ({ page }) => {
    await open(page, "people/g_pay_chat")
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

  test("home shows how things stand and leads to To do", async ({ page }) => {
    const checked = draftCheck("c_dana", "Payments migration is done; rollback plan is in the doc.")
    a2h("message", "log", "add", "--to", "c_dana", "--method", "api", "--status", "sent", "--check-id", checked.check_id, "--text", "Payments migration is done; rollback plan is in the doc.", "--platform", "lark")
    a2h("message", "log", "add", "--to", "c_alex", "--method", "human", "--status", "sent", "--text", "Ok, will look tonight", "--platform", "wechat")
    await open(page, "home")
    await expect(page.getByRole("navigation", { name: "Pages" }).getByRole("link", { name: "Home" })).toHaveAttribute("aria-current", "page")
    await expect(page.getByRole("heading", { name: "2 things need you." })).toBeVisible()
    await expect(page.getByText("2 messages sent in the last 7 days; 2 need a look.")).toBeVisible()
    const quality = page.getByRole("region", { name: "How they went out" })
    await expect(quality.getByRole("listitem").filter({ hasText: "Sent without a check" })).toContainText("1")
    await expect(quality.getByRole("listitem").filter({ hasText: "No problem" })).toContainText("0")
    const chart = page.getByRole("region", { name: "Messages sent" })
    await expect(chart.getByRole("table")).toContainText("Today")
    await chart.locator(".daily-col.today").hover()
    await expect(chart.locator(".daily-tip")).toContainText("2 messages")
    await expect(chart.getByRole("img", { name: "Today: 2 messages" })).toBeVisible()
    await expect(page.getByRole("region", { name: "Latest messages" })).toContainText("Ok, will look tonight")
    await expect(page.getByRole("region", { name: "Getting set up" }).getByRole("button", { name: "Choose who checks tone and judgment" })).toBeVisible()
    await noAxeViolations(page)
    await page.getByRole("button", { name: "Open To do (2)" }).click()
    await expect(page).toHaveURL(/#inbox$/)
    await expect(page.getByRole("region", { name: "Sent with a problem" }).getByRole("listitem")).toHaveCount(2)
  })

  test("lists what needs you, filters the message log and shows who judged a message", async ({ page }) => {
    const checked = draftCheck("c_dana", "Payments migration is done; rollback plan is in the doc.")
    a2h("message", "log", "add", "--to", "c_dana", "--method", "api", "--status", "sent", "--check-id", checked.check_id, "--text", "Payments migration is done; rollback plan is in the doc.", "--platform", "lark")
    a2h("message", "log", "add", "--to", "c_alex", "--method", "human", "--status", "sent", "--text", "Ok, will look tonight", "--platform", "wechat")
    await open(page, "inbox")
    await expect(page.getByRole("navigation", { name: "Pages" }).getByRole("link", { name: /^To do/ })).toContainText("2")
    const problems = page.getByRole("region", { name: "Sent with a problem" })
    await expect(problems.getByRole("listitem")).toHaveCount(2)
    await expect(problems).toContainText("Ok, will look tonight")
    await noAxeViolations(page)
    await problems.getByRole("button", { name: "To Alex Kim · Sent without a check" }).click()
    await expect(page).toHaveURL(/#messages\/ml_/)
    const details = page.getByRole("region", { name: "Message", exact: true })
    await expect(details).toContainText("The agent didn't check this message")
    await expect(details).toContainText("Not checked")

    const log = page.getByRole("region", { name: "Messages", exact: true })
    await expect(log.getByRole("listitem")).toHaveCount(2)
    await expect(page.getByText("2 messages · 2 with a problem")).toBeVisible()
    await page.getByRole("combobox", { name: /^Problems/ }).click()
    await page.getByRole("option", { name: "Sent without your check" }).click()
    await expect(log.getByRole("listitem")).toHaveCount(1)
    await log.getByRole("button", { name: /Dana Chen/ }).click()
    await expect(details).toContainText("Hard rules fine, tone not checked")
    await expect(details.locator(".judged-by")).toHaveText("Not checked")
    await expect(details).toContainText("The rules say this one comes to you first")
    await page.getByRole("combobox", { name: /^Signed/ }).click()
    await page.getByRole("option", { name: "As you" }).click()
    await expect(page.getByText("No messages match.")).toBeVisible()
    await page.getByRole("button", { name: "Clear filters" }).click()
    await expect(log.getByRole("listitem")).toHaveCount(2)
    const search = page.getByPlaceholder("Search what was said, or who it went to")
    await search.fill("wechat")
    await expect(log.getByRole("listitem")).toHaveCount(1)
    await expect(log).toContainText("Alex Kim")
    await search.fill("ROLLBACK")
    await expect(log.getByRole("listitem")).toHaveCount(1)
    await expect(log.locator("mark")).toHaveText("rollback")
    await expect(log).toContainText("Dana Chen")
    await noAxeViolations(page)
  })
})

// "You check it first": approve, edit then approve (including an edit that fails), send back.
const approvalCopy = {
  zh: { boss: "c_zhang", to: "给张总", ok: "张总，支付迁移已完成，回滚方案见文档。", edited: "张总，支付迁移已完成，回滚演练也做过了，方案见文档。", insult: "张总，迁移延期都怪李工那个蠢货。", word: "蠢货",
    approve: "通过", edit: "改了再通过", save: "改好了，通过", back: "退回", why: "退回原因", reason: "先别提迁移，等回滚演练做完", decided: "已处理",
    approved: "已通过", editedDone: "改过后通过", rejected: "已退回", fails: "改后的这版没过，还在等你处理", todo: /^待处理/, pages: "页面", textbox: "改后的正文",
    byYou: "你通过的", youEdited: "你改过正文", message: "消息", note: "张总今天上午问过", agentSays: "agent 说" },
  en: { boss: "c_dana", to: "To Dana Chen", ok: "Dana, the payments migration is done and the rollback plan is in the doc.", edited: "Dana, the payments migration is done; we rehearsed the rollback too, plan in the doc.",
    insult: "Dana, the migration slipped because Alex is an idiot.", word: "idiot", approve: "Approve", edit: "Edit, then approve", save: "Approve the edited message", back: "Send back", why: "Why",
    reason: "Hold the migration news until the rollback drill is done", decided: "Decided", approved: "Approved", editedDone: "Approved after editing", rejected: "Sent back",
    fails: "The edited message doesn't pass; it is still waiting", todo: /^To do/, pages: "Pages", textbox: "Edited message", byYou: "By you", youEdited: "you edited the text", message: "Message",
    note: "Dana asked this morning", agentSays: "The agent says" },
}

function requestApproval(boss: string, text: string, note: string) {
  a2h("judge", "set", "--type", "command", "--command", fakeJudge(0))
  const check = draftCheck(boss, text)
  expect(check.verdict).toBe("ok")
  return a2h("approval", "request", "--check-id", check.check_id, "--note", note).id as string
}

for (const [locale, colorScheme] of [["zh-CN", "light"], ["en-US", "dark"], ["zh-CN", "dark"], ["en-US", "light"]] as const) {
  const c = locale === "zh-CN" ? approvalCopy.zh : approvalCopy.en
  test.describe(`approvals ${locale} ${colorScheme}`, () => {
    test.use({ locale, colorScheme, viewport: { width: 1280, height: 900 } })

    test("approves a draft as it is, and counts it in To do until then", async ({ page }) => {
      const id = requestApproval(c.boss, c.ok, c.note)
      await open(page, "inbox")
      await expect(page.getByRole("navigation", { name: c.pages }).getByRole("link", { name: c.todo })).toContainText("1")
      const card = page.getByRole("article", { name: new RegExp(c.to) })
      await expect(card).toContainText(c.ok)
      await expect(card).toContainText(`${c.agentSays}${c.note}`)
      await noAxeViolations(page)
      await card.getByRole("button", { name: c.approve, exact: true }).click()
      await expect(card).toHaveCount(0)
      expect(a2h("approval", "get", "--id", id).status).toBe("approved")
      await page.getByText(c.decided, { exact: true }).click()
      await expect(page.locator(".decided-row").filter({ hasText: c.approved })).toContainText(c.ok)
    })

    test("edits then approves; an edit that fails is shown and stays waiting", async ({ page }) => {
      const id = requestApproval(c.boss, c.ok, c.note)
      await open(page, "inbox")
      const card = page.getByRole("article", { name: new RegExp(c.to) })
      await card.getByRole("button", { name: c.edit }).click()
      const box = card.getByRole("textbox", { name: c.textbox })
      await box.fill(c.insult)
      await card.getByRole("button", { name: c.save }).click()
      const failed = card.getByRole("alert")
      await expect(failed).toContainText(c.fails)
      await expect(failed.locator(".try-text mark")).toHaveText(c.word)
      expect(a2h("approval", "get", "--id", id).status).toBe("pending")
      await noAxeViolations(page)
      await box.fill(c.edited)
      await expect(failed).toHaveCount(0)
      await card.getByRole("button", { name: c.save }).click()
      await expect(card).toHaveCount(0)
      const approval = a2h("approval", "get", "--id", id)
      expect(approval).toMatchObject({ status: "approved", edited: true, send_text: c.edited })
      await page.getByText(c.decided, { exact: true }).click()
      const row = page.locator(".decided-row").filter({ hasText: c.editedDone })
      await expect(row.locator("del")).toHaveText(c.ok)
      await expect(row.locator("ins")).toHaveText(c.edited)

      const sent = a2h("message", "log", "add", "--to", c.boss, "--method", "api", "--status", "sent", "--check-id", approval.send_check_id, "--text", approval.send_text)
      await page.goto(page.url().replace(/#.*$/, "") + `#messages/${sent.message.id}`)
      await page.reload() // logged outside the page, after its last fetch
      const details = page.getByRole("region", { name: c.message, exact: true })
      await expect(details).toContainText(c.byYou)
      await expect(details).toContainText(c.youEdited)
    })

    test("sends a draft back only with a reason", async ({ page }) => {
      const id = requestApproval(c.boss, c.ok, c.note)
      await open(page, "inbox")
      const card = page.getByRole("article", { name: new RegExp(c.to) })
      await card.getByRole("button", { name: c.back }).click()
      const send = card.getByRole("button", { name: c.back })
      await expect(send).toBeDisabled()
      await card.getByRole("textbox", { name: c.why }).fill(c.reason)
      await noAxeViolations(page)
      await send.click()
      await expect(card).toHaveCount(0)
      expect(a2h("approval", "get", "--id", id)).toMatchObject({ status: "rejected", reason: c.reason })
      await page.getByText(c.decided, { exact: true }).click()
      await expect(page.locator(".decided-row").filter({ hasText: c.rejected })).toContainText(c.reason)
    })
  })
}

test.describe("ghostwriting zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1360, height: 900 } })

  test("sends as you without review only after a warning, and can turn off the rules that still wait for you", async ({ page }) => {
    await open(page, "people/c_zhang")
    const signed = page.locator(".person-fact").filter({ hasText: "署名" })
    await expect(signed).toContainText("署名 agent")
    await signed.click()
    const dialog = page.getByRole("dialog", { name: "给张总的消息怎么署名" })
    await dialog.getByRole("radio", { name: /代你发，不用审核/ }).check()
    await expect(dialog.getByRole("note")).toContainText("不经你过目")
    const still = dialog.getByRole("group", { name: /要你先过目」的规矩还在生效/ })
    const boss = still.getByRole("checkbox", { name: /发给老板的消息需要本人先过目/ })
    await expect(boss).not.toBeChecked()
    await noAxeViolations(page)
    await boss.check()
    await dialog.getByRole("button", { name: "确定，代我发" }).click()
    await expect(dialog).toHaveCount(0)
    await expect(signed).toContainText("代你发，不用审核")
    const zhang = a2h("contact", "get", "--id", "c_zhang")
    expect(zhang.knobs.identity.mode).toBe("as_user_direct")
    expect(zhang.disable_rules).toContain("boss_approval")

    await signed.click()
    await dialog.getByRole("radio", { name: /署名 agent/ }).check()
    await expect(dialog.getByRole("note")).toHaveCount(0)
    await dialog.getByRole("button", { name: "保存" }).click()
    await expect(signed).toContainText("署名 agent")

    await page.goto(page.url().replace(/#.*$/, "") + "#people/g_pay_chat")
    const chat = page.locator(".person-fact").filter({ hasText: "署名" })
    await chat.click()
    const chatDialog = page.getByRole("dialog", { name: "给支付项目对接群的消息怎么署名" })
    await chatDialog.getByRole("radio", { name: /代你发，重要的先给你看/ }).check()
    await expect(chatDialog.getByRole("note")).toBeVisible()
    await chatDialog.getByRole("button", { name: "确定，代我发" }).click()
    await expect(chat).toContainText("代你发，重要的先给你看")
  })
})

test.describe("ghostwriting en dark", () => {
  test.use({ locale: "en-US", colorScheme: "dark", viewport: { width: 1360, height: 900 } })

  test("keeps examples of how you talk to someone, and checks messages sent as you for agent-style writing", async ({ page }) => {
    a2h("contact", "update", "--id", "c_alex", "--identity-mode", "as_user", "--yes")
    await open(page, "people/c_alex")
    const voice = page.getByRole("region", { name: "How you usually talk to Alex Kim" })
    await voice.getByRole("textbox", { name: "Something you wrote to them" }).fill("got it, will look later")
    await voice.getByRole("button", { name: "Add" }).click()
    await expect(voice).toContainText("got it, will look later")
    expect(a2h("style", "show", "--contact", "c_alex").examples.map((e: { text: string }) => e.text)).toContain("got it, will look later")
    await noAxeViolations(page)

    const panel = page.getByRole("region", { name: "Try a message" })
    await expect(panel).toContainText("Sent as you: it is also checked for whether it reads like you")
    await panel.getByRole("textbox", { name: "Your message" }).fill("**Got it!** I hope this helps.")
    await expect(panel.locator(".try-issues")).toContainText("Sounds like an agent")
    await expect(panel.locator(".try-text mark").first()).toHaveText("**Got it!**")
    await expect(panel.locator(".voice-checks")).toContainText("Found")
    await expect(panel.locator(".voice-checks")).toContainText("Not checked: no checking model yet")

    await voice.getByRole("button", { name: "Remove: got it, will look later" }).click()
    await expect(voice).toContainText("No examples for them yet.")
  })

  test("marks messages sent as you and filters them", async ({ page }) => {
    a2h("message", "log", "add", "--to", "c_alex", "--method", "api", "--status", "sent", "--identity", "as_user_direct", "--text", "ok, will finish tonight")
    a2h("message", "log", "add", "--to", "c_dana", "--method", "api", "--status", "sent", "--identity", "agent", "--text", "Dana, the report is attached.")
    await open(page, "messages")
    const log = page.getByRole("region", { name: "Messages", exact: true })
    await expect(log.getByRole("listitem")).toHaveCount(2)
    await expect(log.getByRole("listitem").filter({ hasText: "Alex Kim" })).toContainText("as you")
    await expect(log.getByRole("listitem").filter({ hasText: "Dana Chen" })).not.toContainText("as you")
    await page.getByRole("combobox", { name: /^Signed/ }).click()
    await page.getByRole("option", { name: "As you" }).click()
    await expect(log.getByRole("listitem")).toHaveCount(1)
    await log.getByRole("button", { name: /Alex Kim/ }).click()
    await expect(page.getByRole("region", { name: "Message", exact: true })).toContainText("As you, without review")
    await noAxeViolations(page)
  })
})

test.describe("exceptions zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1360, height: 900 } })

  test("lets people tagged to receive passwords get them, with the conflict pointed out, and turns the rule back on", async ({ page }) => {
    a2h("tag", "add", "--name", "可以收密码")
    a2h("contact", "update", "--id", "c_li", "--add-tag", "可以收密码")
    const secret = "password: Sup3rS3cret!x"
    expect(draftCheck("c_li", secret).verdict).toBe("blocked")

    await open(page, "rules/tag:可以收密码")
    const rules = page.locator(".scope-rules")
    await rules.getByRole("button", { name: "加一条" }).click()
    const form = page.getByRole("dialog", { name: "加一条规矩" })
    await form.getByRole("textbox", { name: "一句话" }).fill("可以直接发测试环境密码")
    await form.getByRole("button", { name: "最好", exact: true }).click()
    await form.getByRole("button", { name: "加上" }).click()
    await expect(form.getByRole("note")).toContainText("这条可能和『任何场合 · 不发送密码、密钥、令牌等凭证』冲突。现在两条都会生效，检查时还是会拦。要不要把它在这一层关掉？")
    await noAxeViolations(page)
    await form.getByRole("button", { name: "关掉它（例外）" }).click()
    await expect(form.getByRole("note")).toContainText("一定要遵守")
    await expect(form).toContainText("李工")
    await form.getByRole("button", { name: "确定，作为例外保存" }).click()
    await expect(form).toHaveCount(0)
    await expect(rules.locator(".rule-row").filter({ hasText: "可以直接发测试环境密码" })).toContainText("例外：不发送密码、密钥、令牌等凭证")
    const exceptions = page.getByRole("region", { name: "这一层的例外" })
    await expect(exceptions).toContainText("不发送密码、密钥、令牌等凭证")
    await expect(exceptions).toContainText("这一层改为：可以直接发测试环境密码")

    expect(draftCheck("c_li", secret).verdict).not.toBe("blocked")
    expect(draftCheck("c_zhou", secret).verdict).toBe("blocked")

    await page.goto(page.url().replace(/#.*$/, "") + "#people/c_li")
    const excepted = page.getByRole("region", { name: "李工的规矩" }).locator(".rule-row").filter({ hasText: "不发送密码、密钥、令牌等凭证" })
    await expect(excepted).toHaveClass(/overridden/)
    await excepted.getByRole("link", { name: "被『可以直接发测试环境密码』例外了" }).click()
    await expect(page).toHaveURL(/#rules\/tag%3A.*\/r_/)
    await expect(page.locator(".scope-rules .rule-row.focused")).toContainText("可以直接发测试环境密码")

    await exceptions.getByRole("button", { name: "重新打开" }).click()
    await expect(exceptions).toContainText("更宽的规矩在这一层都生效。")
    expect(draftCheck("c_li", secret).verdict).toBe("blocked")

    await exceptions.getByRole("button", { name: "在这一层例外…" }).click()
    const dialog = page.getByRole("dialog", { name: "在「可以收密码」这一层例外" })
    await dialog.getByRole("combobox", { name: /^要关掉的规矩/ }).click()
    await page.getByRole("option", { name: "任何场合 · 不发送密码、密钥、令牌等凭证" }).click()
    await expect(dialog.getByRole("note")).toBeVisible()
    await expect(dialog).toContainText("会对 1 人关掉：李工")
    await dialog.getByRole("button", { name: "在这一层关掉" }).click()
    await expect(exceptions).toContainText("不发送密码、密钥、令牌等凭证")
    expect(draftCheck("c_li", secret).verdict).not.toBe("blocked")
  })
})

/** Add from the rule form; if the dry run asks about possible conflicts, keep both rules. */
async function addRuleKeepingBoth(form: ReturnType<Page["getByRole"]>, add: string, keep: string) {
  await form.getByRole("button", { name: add, exact: true }).click()
  const keepBoth = form.getByRole("button", { name: keep })
  await Promise.race([form.waitFor({ state: "detached" }), keepBoth.waitFor()])
  if (await keepBoth.isVisible().catch(() => false)) await keepBoth.click()
  await expect(form).toHaveCount(0)
}

// Public places on an open platform: any name, its rules added on its layer (v0.8 open platforms).
for (const [locale, colorScheme, width] of [["zh-CN", "light", 1280], ["en-US", "dark", 1440]] as const) {
  const zh = locale === "zh-CN"
  const c = zh
    ? { pub: "公开", add: "新建公开发布", dialog: "新建公开发布", hint: "推特", platform: "平台", name: "我的长文", nameField: "名字", who: "谁会看到", note: "mastodon 上的关注者", ok: "加上", fixed: "固定",
        badName: "我的 平台", badMsg: "平台名里不能有空格、冒号或逗号。", guard: "发到这里时，一直这样", none: "还没有。", addLink: "给这个平台加规矩", addRule: "加一条", ruleDialog: "加一条规矩",
        check: /^自动检查/, template: "正文不超过 N 字", most: "最多多少字", sentence: "正文不超过 500 字", sentenceBox: /^一句话/,
        tryIt: "试写一条", box: "要发的话", draft: `李工上周把支付接口重构完了，内网文档 http://wiki.corp.local/pay ，${"很好".repeat(300)}`, colleague: "李工",
        names: "提到了通讯录里的人", links: "内部链接", length: "字数上限", blocked: "不能发", review: "要你先过目", keep: "两条都留着" }
    : { pub: "Public", add: "New public place", dialog: "New public place", hint: "Twitter/X", platform: "Platform", name: "My long posts", nameField: "Name", who: "Who reads it", note: "followers on mastodon", ok: "Add", fixed: "fixed",
        badName: "my place", badMsg: "No spaces, colons or commas in a platform name.", guard: "Posts here always", none: "None yet.", addLink: "Add a rule for this platform", addRule: "Add a rule", ruleDialog: "Add a rule",
        check: /^Check automatically/, template: "Body at most N characters", most: "Most characters", sentence: "At most 500 characters", sentenceBox: /^In one sentence/,
        tryIt: "Try a message", box: "Your message", draft: `Alex Kim finished the payments API rework, doc at http://wiki.corp.local/pay , ${"great ".repeat(100)}`, colleague: "Alex Kim",
        names: "Names from your address book", links: "Internal link", length: "Character limit", blocked: "Don't send", review: "You check it first", keep: "Keep both" }
  test.describe(`public places ${locale} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })

    test("adds a public place on any platform, gives the platform a length rule, and blocks a post that is too long", async ({ page }) => {
      await open(page, "people")
      await page.getByRole("tab", { name: new RegExp(`^${c.pub}`) }).click()
      await page.getByRole("button", { name: c.add }).click()
      const dialog = page.getByRole("dialog", { name: c.dialog })
      const platform = dialog.getByRole("textbox", { name: c.platform, exact: true })
      await dialog.getByRole("button", { name: c.hint, exact: true }).click()
      await expect(platform).toHaveValue("twitter")
      await platform.fill(c.badName)
      await expect(dialog.getByRole("alert")).toHaveText(c.badMsg)
      await dialog.getByRole("textbox", { name: c.nameField }).fill(c.name)
      await expect(dialog.getByRole("button", { name: c.ok, exact: true })).toBeDisabled()
      await platform.fill("mastodon")
      await dialog.getByRole("textbox", { name: c.who }).fill(c.note)
      await noAxeViolations(page)
      await dialog.getByRole("button", { name: c.ok, exact: true }).click()
      await expect(dialog).toHaveCount(0)
      const places = a2h("group", "list") as { id: string; kind: string; platform?: string }[]
      expect(places.find((g) => g.kind === "public")?.platform).toBe("mastodon")

      const detail = page.locator(".public-page")
      await expect(detail.getByRole("heading", { name: c.name, level: 2 })).toBeVisible()
      await expect(detail.locator(".person-fact").filter({ hasText: c.fixed })).toHaveCount(2)
      const guard = page.getByRole("region", { name: c.guard })
      await expect(guard.locator(".platform-guard")).toContainText(c.none)
      await guard.getByRole("link", { name: c.addLink }).click()
      await expect(page).toHaveURL(/#rules\/platform(:|%3A)mastodon$/)
      await expect(page.locator(".layer-head").getByRole("heading", { name: "mastodon" })).toBeVisible()

      await page.getByRole("button", { name: c.addRule, exact: true }).click()
      const form = page.getByRole("dialog", { name: c.ruleDialog })
      await form.getByRole("combobox", { name: c.check }).click()
      await page.getByRole("option", { name: c.template }).click()
      await form.getByRole("textbox", { name: c.most }).fill("500")
      await expect(form.getByRole("textbox", { name: c.sentenceBox })).toHaveValue(c.sentence)
      await noAxeViolations(page)
      await addRuleKeepingBoth(form, c.ok, c.keep)
      await expect(page.locator(".scope-rules")).toContainText(c.sentence)

      await page.goto(page.url().replace(/#.*$/, "") + `#people/${places.find((g) => g.kind === "public")!.id}`)
      await expect(guard.locator(".platform-rules")).toContainText(c.sentence)
      const panel = page.getByRole("region", { name: c.tryIt })
      await panel.getByRole("textbox", { name: c.box }).fill(c.draft)
      await expect(panel.getByRole("status")).toHaveText(c.blocked)
      const issues = panel.locator(".try-issues")
      await expect(issues).toContainText(c.names)
      await expect(issues).toContainText(c.links)
      await expect(issues).toContainText(c.length)
      await expect(panel.locator(".try-text mark").first()).toHaveText(c.colleague)
      await expect(panel).toContainText(c.review)
      await noAxeViolations(page)
    })
  })
}

test.describe("packs and platforms en dark", () => {
  test.use({ locale: "en-US", colorScheme: "dark", viewport: { width: 1360, height: 900 } })

  test("takes a pack off an audience after a warning, puts it back, and opens a platform's rules by name", async ({ page }) => {
    await open(page, "rules/pack:work")
    const groupsSwitch = page.getByRole("switch", { name: /^Group chats/ })
    await expect(groupsSwitch).toHaveAttribute("aria-checked", "true")
    await groupsSwitch.click()
    const confirm = page.getByRole("dialog", { name: "Take “Work” off Group chats?" })
    await expect(confirm.getByRole("note")).toBeVisible()
    await noAxeViolations(page)
    await confirm.getByRole("button", { name: "Keep it" }).click()
    await expect(groupsSwitch).toHaveAttribute("aria-checked", "true")
    await groupsSwitch.click()
    await confirm.getByRole("button", { name: "Go ahead" }).click()
    await expect(groupsSwitch).toHaveAttribute("aria-checked", "false")
    expect((a2h("pack", "show", "--id", "work").scopes as { scope: string }[]).map((s) => s.scope)).not.toContain("audience:group")
    await groupsSwitch.click()
    await expect(groupsSwitch).toHaveAttribute("aria-checked", "true")

    await expect(page.getByText(/platform settings/i)).toHaveCount(0)
    await page.getByRole("button", { name: "Rules for a platform…" }).click()
    const name = page.getByRole("dialog", { name: "Rules for a platform" })
    await name.getByRole("textbox", { name: "Platform", exact: true }).fill("blue,sky")
    await expect(name.getByRole("alert")).toBeVisible()
    await expect(name.getByRole("button", { name: "Open its rules" })).toBeDisabled()
    await name.getByRole("textbox", { name: "Platform", exact: true }).fill("bluesky")
    await name.getByRole("button", { name: "Open its rules" }).click()
    await expect(page.locator(".layer-head").getByRole("heading", { name: "bluesky" })).toBeVisible()
    await page.getByRole("button", { name: "Add a rule", exact: true }).click()
    const form = page.getByRole("dialog", { name: "Add a rule" })
    await form.getByRole("combobox", { name: /^Check automatically/ }).click()
    await page.getByRole("option", { name: "None of these words" }).click()
    await form.getByRole("textbox", { name: "Words, separated by commas" }).fill("guarantee, free")
    await expect(form.getByRole("textbox", { name: /^In one sentence/ })).toHaveValue("Never use: guarantee, free")
    await addRuleKeepingBoth(form, "Add", "Keep both")
    await expect(page.locator(".layer-list .contact-row").filter({ hasText: "bluesky" }).locator(".rule-count")).toHaveText("1")
    await noAxeViolations(page)
  })
})

// A fake TypeSafe service: Jev is sure about every rule but the second (p 0.3: left for a subagent).
async function fakeTypeSafe(): Promise<{ url: string; server: Server; bodies: string[] }> {
  const bodies: string[] = []
  const server = createServer((req, res) => {
    let body = ""
    req.on("data", (d) => { body += d })
    req.on("end", () => {
      bodies.push(body)
      const { questions } = JSON.parse(body) as { questions: Record<string, unknown> }
      const answers = Object.fromEntries(Object.keys(questions).map((k) => [k, k.endsWith("_quote") ? { type: "choice", choice: "none" } : { type: "noul", noul: k === "r2" ? 0.3 : 0.92 }]))
      res.writeHead(200, { "Content-Type": "application/json" }).end(JSON.stringify({ answers }))
    })
  })
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))
  const address = server.address() as { port: number }
  return { url: `http://127.0.0.1:${address.port}`, server, bodies }
}

const typesafeCopy = {
  zh: { panel: "检查模型", kind: "决策模型", provider: "TypeSafe（Jev）", model: "模型", address: "接口地址", key: "key 所在的环境变量", notKept: "只填变量名，不保存 key 本身。",
    passes: /^多有把握才算通过/, fails: /^多有把握才判不行/, save: "保存并试一次", works: "能用", tryIt: "试一下", person: "c_li", tryPanel: "试写一条", message: "要发的话",
    text: "好的，接口文档我今晚更新，明早发你。", verdict: "硬规则没问题，有几条语气等复核", waiting: "等 subagent 复核", breakdown: "逐条看", review: "等复核", passes2: "通过", unsure: "Jev 倾向不行（p=0.300）" },
  en: { panel: "Checking model", kind: "Decision model", provider: "TypeSafe (Jev)", model: "Model", address: "Address", key: "Key in variable", notKept: "Only the variable's name is stored, not the key itself.",
    passes: /^How sure before it passes/, fails: /^How sure before it says no/, save: "Save and try once", works: "Works", tryIt: "Try it", person: "c_alex", tryPanel: "Try a message", message: "Your message",
    text: "I'll update the API doc tonight and send it over tomorrow morning.", verdict: "Hard rules are fine; some tone items wait for review", waiting: "waiting for a subagent to review", breakdown: "Item by item", review: "To review", passes2: "Passes", unsure: "Jev leans towards no (p=0.300)" },
}

for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`typesafe judge ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = typesafeCopy[lang]

    test("sets up TypeSafe with its defaults and thresholds, tries it, and shows what Jev left for review", async ({ page }) => {
      const fake = await fakeTypeSafe()
      try {
        await open(page, "settings")
        const settings = page.getByRole("region", { name: c.panel })
        await settings.getByRole("button", { name: c.kind }).click()
        await settings.getByRole("button", { name: c.provider }).click()
        await expect(settings.getByRole("button", { name: c.provider })).toHaveAttribute("aria-pressed", "true")
        await expect(settings.getByRole("textbox", { name: new RegExp(`^${c.model}`) })).toHaveValue("jev-1.14.0")
        await expect(settings.getByRole("textbox", { name: new RegExp(`^${c.address}`) })).toHaveValue("https://api.typesafe.ai")
        await expect(settings.getByRole("textbox", { name: new RegExp(`^${c.key}`) })).toHaveValue("TYPESAFE_API_KEY")
        await expect(settings.getByText(c.notKept)).toBeVisible()
        const passes = settings.getByRole("slider", { name: c.passes }), fails = settings.getByRole("slider", { name: c.fails })
        await expect(passes).toHaveValue("0.65")
        await expect(fails).toHaveValue("0.05")
        await fails.focus()
        await page.keyboard.press("ArrowRight")
        await expect(fails).toHaveValue("0.06")
        await settings.getByRole("textbox", { name: new RegExp(`^${c.address}`) }).fill(fake.url)
        await settings.getByRole("textbox", { name: new RegExp(`^${c.key}`) }).fill("A2H_FAKE_TYPESAFE_KEY")
        await noAxeViolations(page)
        await settings.getByRole("button", { name: c.save }).click()
        await expect(settings.getByRole("status")).toContainText(c.works)
        expect(a2h("judge", "show")).toMatchObject({ type: "decision", provider: "typesafe", model: "jev-1.14.0", pass_above: 0.65, fail_below: 0.06, key_env: "A2H_FAKE_TYPESAFE_KEY", key_present: true })
        const calls = fake.bodies.length
        await settings.getByRole("button", { name: c.tryIt }).click()
        await expect.poll(() => fake.bodies.length).toBe(calls + 1)
        await expect(settings.getByRole("status")).toContainText(c.works)
        expect(fake.bodies.join("")).not.toContain("fake-key")

        await page.goto(page.url().replace(/#.*$/, "") + `#people/${c.person}`)
        const panel = page.getByRole("region", { name: c.tryPanel })
        await panel.getByRole("textbox", { name: c.message }).fill(c.text)
        await expect(panel.getByRole("status")).toHaveText(c.verdict, { timeout: 10_000 })
        await expect(panel.locator(".checked-what")).toContainText(c.waiting)
        await expect(panel.locator(".checked-what .judged-by")).toHaveText("Jev · jev-1.14.0")
        const breakdown = panel.locator(".judge-breakdown")
        await expect(breakdown).toHaveAttribute("open", "")
        await expect(breakdown.locator("summary")).toContainText(c.breakdown)
        await expect(breakdown.locator("li.review")).toHaveCount(1)
        await expect(breakdown.locator("li.review")).toContainText(c.review)
        await expect(breakdown.locator("li.review")).toContainText(c.unsure)
        await expect(breakdown.locator("li.pass").first()).toContainText(c.passes2)
        await noAxeViolations(page)
      } finally {
        fake.server.close()
      }
    })
  })
}

// Alignment review: approvals can propose rules, levels use live statistics,
// suggestions require enough decisions, and post-send feedback enters To do.
for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["zh", "zh-CN", "dark", 1440], ["en", "en-US", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`review alignment ${lang} ${colorScheme}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = approvalCopy[lang]

    test("offers a rule after an edited approval and confirms it", async ({ page }) => {
      requestApproval(c.boss, c.ok, c.note)
      await open(page, "todo")
      const card = page.getByRole("article", { name: new RegExp(c.to) })
      await card.getByRole("button", { name: c.edit }).click()
      await card.getByRole("textbox", { name: c.textbox }).fill(c.edited)
      await card.getByRole("checkbox", { name: lang === "zh" ? "以后都这样" : "Do this every time" }).check()
      const rule = lang === "zh" ? "提到支付迁移时写明回滚演练" : "Mention the rollback drill in migration updates"
      await card.getByRole("textbox", { name: lang === "zh" ? "一句话写规矩" : "Rule in one sentence" }).fill(rule)
      await page.screenshot({ path: test.info().outputPath("approval-make-rule.png"), animations: "disabled" })
      await card.getByRole("button", { name: c.save }).click()
      const notice = page.locator(".review-proposal-created")
      await expect(notice).toContainText(rule)
      await expect(notice).toContainText(lang === "zh" ? "确认后才生效" : "It takes effect after you confirm it")
      await page.screenshot({ path: test.info().outputPath("approval-proposal.png"), animations: "disabled" })
      await notice.getByRole("button", { name: lang === "zh" ? "确认规矩" : "Confirm rule" }).click()
      await expect(notice).toHaveCount(0)
      const proposals = a2h("review", "proposals") as { text: string; status: string; rule_id?: string }[]
      expect(proposals).toContainEqual(expect.objectContaining({ text: rule, status: "confirmed", rule_id: expect.any(String) }))
      await noAxeViolations(page)
    })

    test("changes a contact level and thresholds, with stats and history visible", async ({ page }) => {
      a2h("approval", "approve", "--id", requestApproval(c.boss, c.ok, c.note))
      await signIn(page)
      await page.getByRole("button", { name: lang === "zh" ? "设置" : "Settings" }).click()
      const panel = page.getByRole("region", { name: lang === "zh" ? "过目与对齐" : "Review and alignment" })
      await expect(panel).toContainText(lang === "zh" ? "每条先过目" : "Review every message")
      await expect(panel).toContainText(lang === "zh" ? "原样通过率" : "unchanged rate")
      await panel.getByRole("combobox", { name: lang === "zh" ? "过目范围" : "Review scope" }).selectOption(`contact:${c.boss}`)
      await panel.getByRole("combobox", { name: lang === "zh" ? "过目档位" : "Review level" }).selectOption("sample")
      await panel.getByRole("textbox", { name: lang === "zh" ? "为什么改？" : "Why change it?" }).fill("reviewed together")
      await panel.getByRole("button", { name: lang === "zh" ? "保存档位" : "Save level" }).click()
      await expect(panel).toContainText(lang === "zh" ? "风险照审，其他抽查" : "Review risks and a sample")
      await expect(panel).toContainText("reviewed together")
      const settings = a2h("review", "show") as { scopes: { scope: string; level: string }[] }
      expect(settings.scopes.find((s) => s.scope === `contact:${c.boss}`)?.level).toBe("sample")
      await panel.getByRole("combobox", { name: lang === "zh" ? "过目范围" : "Review scope" }).selectOption("role:boss")
      await panel.getByRole("combobox", { name: lang === "zh" ? "过目档位" : "Review level" }).selectOption("risky")
      await panel.getByRole("button", { name: lang === "zh" ? "保存档位" : "Save level" }).click()
      await panel.getByRole("combobox", { name: lang === "zh" ? "过目范围" : "Review scope" }).selectOption("global")
      await panel.getByRole("combobox", { name: lang === "zh" ? "过目档位" : "Review level" }).selectOption("after")
      await panel.getByRole("button", { name: lang === "zh" ? "保存档位" : "Save level" }).click()
      const allScopes = (a2h("review", "show") as { scopes: { scope: string; level: string }[] }).scopes
      expect(allScopes.find((s) => s.scope === "role:boss")?.level).toBe("risky")
      expect(allScopes.find((s) => s.scope === "global")?.level).toBe("after")
      await expect(panel.getByRole("spinbutton", { name: lang === "zh" ? "天" : "Days" })).toHaveValue("7")
      await expect(panel.getByRole("spinbutton", { name: lang === "zh" ? "条过目决定" : "Decisions" })).toHaveValue("20")
      await expect(panel.getByRole("spinbutton", { name: lang === "zh" ? "原样通过率 %" : "Unchanged %" })).toHaveValue("90")
      await expect(panel.getByRole("spinbutton", { name: lang === "zh" ? "最多打回" : "Sent back at most" })).toHaveValue("0")
      await expect(panel.getByRole("spinbutton", { name: lang === "zh" ? "抽查比例 %" : "Sample %" })).toHaveValue("20")
      await panel.getByRole("spinbutton", { name: lang === "zh" ? "条过目决定" : "Decisions" }).fill("18")
      await panel.getByRole("button", { name: lang === "zh" ? "保存门槛" : "Save thresholds" }).click()
      expect((a2h("review", "show") as { settings: { min_count: number } }).settings.min_count).toBe(18)
      const emptyScope = panel.locator(".review-scope-row").filter({ hasText: lang === "zh" ? "外部客户" : "Customer" })
      await expect(emptyScope.locator("small").first()).toContainText(lang === "zh" ? "还没有数据" : "No decisions yet")
      await expect(emptyScope).toContainText(lang === "zh" ? "还差 18 条" : "18 more decisions needed")
      await expect(emptyScope).not.toContainText(lang === "zh" ? "原样通过率 0%" : "0% unchanged")
      await page.screenshot({ path: test.info().outputPath("review-settings.png"), animations: "disabled" })
      await panel.locator(".review-scopes").scrollIntoViewIfNeeded()
      await page.screenshot({ path: test.info().outputPath("review-stats.png"), animations: "disabled" })
      await noAxeViolations(page)
    })
  })
}

test.describe("review decisions zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1280, height: 900 } })

  test("rejecting with a rule proposes it, then To do confirms it", async ({ page }) => {
    requestApproval("c_zhang", approvalCopy.zh.ok, approvalCopy.zh.note)
    await open(page, "todo")
    const card = page.getByRole("article", { name: /给张总/ })
    await card.getByRole("button", { name: "退回" }).click()
    await card.getByRole("textbox", { name: "退回原因" }).fill("先完成回滚演练")
    await card.getByRole("checkbox", { name: "以后都这样" }).check()
    await card.getByRole("textbox", { name: "一句话写规矩" }).fill("汇报迁移前先完成回滚演练")
    await card.getByRole("button", { name: "退回" }).click()
    await expect(page.locator(".review-proposal-created")).toContainText("确认后才生效")
    await page.getByRole("button", { name: "确认规矩" }).first().click()
    await expect.poll(() => (a2h("review", "proposals") as { status: string }[])[0].status).toBe("confirmed")
  })

  test("offers to loosen only for the contact with twenty unchanged approvals", async ({ page }) => {
    a2h("judge", "set", "--type", "command", "--command", fakeJudge(0))
    for (let i = 0; i < 20; i++) {
      const check = draftCheck("c_li", `李工，支付迁移第 ${i + 1} 项已完成，详情见文档。`)
      expect(check.verdict).toBe("ok")
      const approval = a2h("approval", "request", "--check-id", check.check_id)
      a2h("approval", "approve", "--id", approval.id)
    }
    await open(page, "todo")
    const suggestion = page.locator(".review-suggestion")
    await expect(suggestion).toHaveCount(1)
    await expect(suggestion).toContainText("李工")
    await expect(suggestion).toContainText("原样通过率 100%")
    await expect(suggestion).toContainText("已覆盖 1 位联系人")
    await page.screenshot({ path: test.info().outputPath("review-suggestion.png"), animations: "disabled" })
    await page.getByRole("button", { name: "设置" }).click()
    await page.getByRole("combobox", { name: "界面语言" }).click()
    await page.getByRole("option", { name: "English" }).click()
    await page.getByRole("dialog", { name: "Settings" }).getByRole("button", { name: "Done" }).click()
    await expect(suggestion).toContainText("Evidence from 1 person")
    await suggestion.getByRole("button", { name: "Loosen one level" }).click()
    expect((a2h("review", "show") as { scopes: { scope: string; level: string }[] }).scopes.find((s) => s.scope === "contact:c_li")?.level).toBe("risky")
    await noAxeViolations(page)
  })

  test("rates a sent message, records a correction, and confirms its rule", async ({ page }) => {
    a2h("review", "set", "--scope", "contact:c_li", "--level", "after")
    const sent = a2h("message", "log", "add", "--to", "c_li", "--method", "api", "--status", "sent", "--text", "李工，支付联调延期了。")
    await open(page, "todo")
    const card = page.locator(".review-rate-card").filter({ hasText: "支付联调延期" })
    await expect(card).toBeVisible()
    await page.screenshot({ path: test.info().outputPath("after-send.png"), animations: "disabled" })
    await card.getByRole("button", { name: "要改" }).click()
    await card.getByRole("textbox", { name: "哪里不对？" }).fill("先说明影响")
    await card.getByRole("textbox", { name: /你会怎么说/ }).fill("李工，支付联调延期，明天的测试会受影响。")
    await card.getByRole("checkbox", { name: "以后都这样" }).check()
    await card.getByRole("textbox", { name: "一句话写规矩" }).fill("延期时先说明影响")
    await card.getByRole("button", { name: "保存评价" }).click()
    await expect(card).toHaveCount(0)
    await expect(page.getByRole("heading", { name: "自动收紧" })).toBeVisible()
    await expect(page.locator(".review-proposal-created")).toContainText("确认后才生效")
    await page.getByRole("button", { name: "确认规矩" }).first().click()
    expect((a2h("review", "ratings") as { message_id: string; good: boolean }[])).toContainEqual(expect.objectContaining({ message_id: sent.message.id, good: false }))
    await noAxeViolations(page)
  })
})

// Workbench on demand: deep links from the agent, the decision trail, the change log, a signed-out page.
const trailCopy = {
  zh: { boss: "c_zhang", ok: "张总，支付迁移已完成，回滚方案见文档。", other: "张总，供应商报价附上了，请您过目。", said: "可以发，回滚演练下周二，写短一点", note1: "张总上午问过进度", note2: "周五前要张总签字",
    chat: "在对话里", missing: "找不到 ap_9999 这条要你过目的草稿。", changes: "改动记录", agreed: "同意了：", offSaid: "这周值班群里可以发密码，我同意的",
    expired: "登录已过期", ask: "给我一个新的工作台链接", week: "这周", nobody: "这里没有 c_nobody 这个人或群。", allGroups: "所有群聊" },
  en: { boss: "c_dana", ok: "Dana, the payments migration is done and the rollback plan is in the doc.", other: "Dana, the vendor quote is attached for your sign-off.", note1: "Dana asked for a status this morning", note2: "Needs her sign-off before Friday",
    said: "Send it, the rollback drill is next Tuesday, keep it short", chat: "In a conversation", missing: "There is no draft ap_9999 to look at.", changes: "Change log", agreed: "Agreed to: ",
    offSaid: "Fine to send passwords to group chats this week, I said so", expired: "Your sign-in has expired", ask: "Send me a new workbench link", week: "This week",
    nobody: "There is no one with the id c_nobody here.", allGroups: "all group chats" },
}
for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`on demand ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = trailCopy[lang]

    test("opens the card a link points at, shows where and in what words a decision was made, and the change log", async ({ page }) => {
      const decided = requestApproval(c.boss, c.ok, c.note1)
      const waiting = requestApproval(c.boss, c.other, c.note2)
      a2h("approval", "approve", "--id", decided, "--via", "chat", "--said", c.said)
      a2h("rule", "off", "--id", "no_secrets", "--scope", "audience:group", "--yes", "--via", "chat", "--said", c.offSaid)

      await open(page, `todo/${waiting}`)
      await expect(page.locator(`#ap-card-${waiting}`)).toHaveAttribute("aria-current", "true")
      const week = page.getByRole("region", { name: c.week })
      await expect(week.locator(".week-change")).toContainText(c.allGroups)
      await expect(week.locator(".week-change .said-quote blockquote")).toHaveText(c.offSaid)
      await page.goto(page.url().replace(/#.*$/, "") + `#todo/${decided}`)
      const row = page.locator(`#ap-card-${decided}`)
      await expect(row).toHaveAttribute("aria-current", "true")
      await expect(row.locator(".via-chip")).toHaveText(c.chat)
      await expect(row.locator(".said-quote blockquote")).toHaveText(c.said)
      await noAxeViolations(page)

      await page.goto(page.url().replace(/#.*$/, "") + "#todo/ap_9999")
      await expect(page.getByRole("status").filter({ hasText: c.missing })).toBeVisible()
      await page.goto(page.url().replace(/#.*$/, "") + "#people/c_nobody")
      await expect(page.getByRole("status").filter({ hasText: c.nobody })).toBeVisible()

      await page.goto(page.url().replace(/#.*$/, "") + "#rules/changes")
      await expect(page.locator(".layer-head").getByRole("heading", { name: c.changes })).toBeVisible()
      const off = page.locator(".change-list > li.consented").first()
      await expect(off).toContainText(c.agreed)
      await expect(off.locator(".change-what")).toContainText(c.allGroups)
      await expect(off.locator(".change-what")).not.toContainText(/\bgroup\)|对 group/)
      await expect(off.locator(".via-chip")).toHaveText(c.chat)
      await expect(off.locator(".said-quote blockquote")).toHaveText(c.offSaid)
      await noAxeViolations(page)
    })

    test("says in plain words when the sign-in has expired", async ({ page, context }) => {
      await open(page, "home")
      await expect(page.getByRole("navigation", { name: /^(Pages|页面)$/ })).toBeVisible()
      await context.clearCookies()
      await page.evaluate(() => { location.hash = "#rules/changes" }) // data Home never loaded, so the next request meets the ended session
      await expect(page.getByRole("heading", { name: c.expired, level: 1 })).toBeVisible()
      await expect(page.getByText(c.ask)).toBeVisible()
      await expect(page.getByText("session_required")).toHaveCount(0)
      await expect(page.getByRole("navigation", { name: /^(Pages|页面)$/ })).toHaveCount(0)
      await noAxeViolations(page)
    })
  })
}

// A new version: a slim note from /api/meta (faked here), dismissed per version.
for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`new version ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = lang === "zh"
      ? { banner: "新版本", title: "有新版本 v0.9.0", current: "（当前 v0.8.0）", say: "更新 a2h", notes: "发布说明", close: "这个版本不再提醒", highlights: "改动记录按人话写；新版本提醒" }
      : { banner: "New version", title: "a2h v0.9.0 is out", current: "(you have v0.8.0)", say: "Update a2h", notes: "Release notes", close: "Dismiss for this version", highlights: "Readable change log; new-version notes" }
    const meta = (over: object) => (route: import("@playwright/test").Route) => route.fulfill({ contentType: "application/json",
      body: JSON.stringify({ version: "0.8.0", latest: "0.9.0", update_available: true, highlights: c.highlights, url: "https://example.com/releases/v0.9.0", checked_at: "2026-12-11T08:00:00Z", ...over }) })

    test("shows a new version under the top bar, and stays closed for that version once dismissed", async ({ page }) => {
      await page.route("**/api/meta", meta({}))
      await open(page, "home")
      const banner = page.getByRole("status", { name: c.banner })
      await expect(banner).toContainText(c.title)
      await expect(banner).toContainText(c.current)
      await expect(banner).toContainText(c.highlights)
      await expect(banner.locator("q")).toHaveText(c.say)
      await expect(banner.getByRole("link", { name: c.notes })).toHaveAttribute("href", "https://example.com/releases/v0.9.0")
      await expect(page.getByRole("button", { name: /^(Update|更新)$/ })).toHaveCount(0) // the web never updates by itself
      await noAxeViolations(page)
      await banner.getByRole("button", { name: c.close }).click()
      await expect(banner).toHaveCount(0)
      await page.reload()
      await expect(page.getByRole("navigation", { name: /^(Pages|页面)$/ })).toBeVisible()
      await expect(page.getByRole("status", { name: c.banner })).toHaveCount(0)
      await page.unroute("**/api/meta")
      await page.route("**/api/meta", meta({ latest: "0.10.0" }))
      await page.reload()
      await expect(page.getByRole("status", { name: c.banner })).toBeVisible()
    })

    test("shows nothing when there is no new version", async ({ page }) => {
      await page.route("**/api/meta", meta({ update_available: false, latest: "0.8.0" }))
      await open(page, "home")
      await expect(page.getByRole("navigation", { name: /^(Pages|页面)$/ })).toBeVisible()
      await page.waitForTimeout(500)
      await expect(page.getByRole("status", { name: c.banner })).toHaveCount(0)
    })
  })
}

// "How I'd say it": voice corrections on a sent message, on the person's page, and after an edited approval.
const voiceCopy = {
  zh: { person: "c_wang", name: "王经理", original: "王经理您好，关于下周的评审安排，烦请您抽空确认一下时间，谢谢。", mine: "王经理，下周评审你看哪天方便？",
    agentText: "王经理，评审材料已经放到共享盘了。", sayIt: "我会这么说", formal: "太正式", facts: "说错了事", save: "记下来", saved: "你会这么说：",
    factsNote: "这是内容问题，不会用来学口吻", region: "你改过的说法", empty: "用你口吻发的消息，点「我会这么说」，agent 下次就照着写。", local: "只存在你电脑上",
    edited: "过目时改的", after: "事后纠正", deleteAll: "全部删除", confirmTitle: "删除王经理的全部 2 条？", other: "王经理，周五前给我个回复就行。", otherOrig: "王经理您好，烦请于周五前回复，谢谢。",
    boss: "c_zhang", bossName: "张总", ok: approvalCopy.zh.ok, editedText: approvalCopy.zh.edited, edit: "改了再通过", approveEdited: "改好了，通过", textbox: "改后的正文", learned: "这次的改动会记下来" },
  en: { person: "c_alex", name: "Alex Kim", original: "Dear Alex, I hope this finds you well. Could you kindly confirm a time for next week's review?", mine: "Alex, which day works for the review next week?",
    agentText: "Alex, the review deck is in the shared drive.", sayIt: "How I'd say it", formal: "Too formal", facts: "Got the facts wrong", save: "Save", saved: "You'd say:",
    factsNote: "That's about the facts, not how you sound", region: "How you reworded things", empty: "On a message sent as you, click “How I'd say it”, and the agent writes it your way next time.",
    local: "stay on your computer only", edited: "Edited while checking it", after: "Corrected after sending", deleteAll: "Delete all", confirmTitle: "Delete all 2 for Alex Kim?",
    other: "Alex, just get back to me by Friday.", otherOrig: "Dear Alex, please kindly reply by Friday. Many thanks.",
    boss: "c_dana", bossName: "Dana Chen", ok: approvalCopy.en.ok, editedText: approvalCopy.en.edited, edit: "Edit, then approve", approveEdited: "Approve the edited message", textbox: "Edited message", learned: "Your edit is noted" },
}

function logMessage(to: string, text: string, identity?: string) {
  const args = ["message", "log", "add", "--to", to, "--method", "api", "--status", "sent", "--text", text, "--platform", "lark"]
  return (a2h(...args, ...(identity ? ["--identity", identity] : [])).message as { id: string }).id
}

for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`voice ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = voiceCopy[lang]

    test("corrects a message sent as the user, and the person's page lists it", async ({ page }) => {
      a2h("contact", "update", "--id", c.person, "--identity-mode", "as_user", "--yes")
      const id = logMessage(c.person, c.original, "as_user")
      await open(page, `people/${c.person}`)
      const region = page.getByRole("region", { name: c.region })
      await expect(region).toContainText(c.empty)
      await expect(region).toContainText(c.local)

      await page.goto(page.url().replace(/#.*$/, "") + `#messages/${id}`)
      await page.getByRole("button", { name: c.sayIt }).click()
      const form = page.getByRole("form", { name: c.sayIt })
      await expect(form.getByRole("textbox").first()).toHaveValue(c.original)
      await form.getByRole("textbox").first().fill(c.mine)
      await form.getByRole("button", { name: c.formal }).click()
      await expect(form.getByRole("button", { name: c.formal })).toHaveAttribute("aria-pressed", "true")
      await noAxeViolations(page)
      await form.getByRole("button", { name: c.save }).click()
      await expect(page.locator(".voice-saved")).toContainText(c.saved)
      await expect(page.locator(".voice-saved q")).toHaveText(c.mine)
      const saved = a2h("voice", "list", "--contact", c.person) as { message_id: string; reason: string; source: string; text: string }[]
      expect(saved).toMatchObject([{ message_id: id, reason: "too_formal", source: "after_send", text: c.mine }])

      await page.goto(page.url().replace(/#.*$/, "") + `#people/${c.person}`)
      const item = region.locator(".voice-item")
      await expect(item).toHaveCount(1)
      await expect(item.locator("ins").first()).toBeVisible()
      await expect(item.locator("del").first()).toBeVisible()
      await expect(item).toContainText(c.formal)
      await expect(item).toContainText(c.after)
      await noAxeViolations(page)
    })

    test("explains that a wrong fact is not about voice, and can change it afterwards", async ({ page }) => {
      a2h("contact", "update", "--id", c.person, "--identity-mode", "as_user_direct", "--yes")
      const id = logMessage(c.person, c.original, "as_user_direct")
      await open(page, `messages/${id}`)
      await page.getByRole("button", { name: c.sayIt }).click()
      const form = page.getByRole("form", { name: c.sayIt })
      await expect(form.getByRole("note")).toHaveCount(0)
      await form.getByRole("button", { name: c.facts }).click()
      await expect(form.getByRole("note")).toContainText(c.factsNote)
      await form.getByRole("textbox").first().fill(c.mine)
      await form.getByRole("button", { name: c.save }).click()
      const saved = page.locator(".message-voice.saved")
      await expect(saved.getByRole("note")).toContainText(c.factsNote)
      expect((a2h("voice", "list", "--contact", c.person) as { kind: string }[])[0].kind).toBe("content")
      await saved.getByRole("button", { name: c.formal }).click()
      await expect(saved.getByRole("note")).toHaveCount(0)
      await expect.poll(() => (a2h("voice", "list", "--contact", c.person) as { kind: string; reason: string }[])[0]).toMatchObject({ kind: "voice", reason: "too_formal" })
    })

    test("has no such button on a message signed by the agent", async ({ page }) => {
      const id = logMessage(c.person, c.agentText)
      await open(page, `messages/${id}`)
      await expect(page.locator(".log-detail .record-check")).toBeVisible()
      await expect(page.getByRole("button", { name: c.sayIt })).toHaveCount(0)
    })

    test("deletes one, and all of them only after confirming", async ({ page }) => {
      a2h("contact", "update", "--id", c.person, "--identity-mode", "as_user", "--yes")
      a2h("voice", "correct", "--to", c.person, "--original", c.original, "--text", c.mine, "--reason", "too_formal")
      a2h("voice", "correct", "--to", c.person, "--original", c.otherOrig, "--text", c.other, "--reason", "too_long")
      a2h("voice", "correct", "--to", c.person, "--original", c.original, "--text", c.other)
      await open(page, `people/${c.person}`)
      const region = page.getByRole("region", { name: c.region })
      await expect(region.locator(".voice-item")).toHaveCount(3)
      await region.locator(".voice-item").first().getByRole("button").click()
      await expect(region.locator(".voice-item")).toHaveCount(2)
      await region.getByRole("button", { name: c.deleteAll }).click()
      const dialog = page.getByRole("dialog", { name: c.confirmTitle })
      await expect(dialog).toBeVisible()
      await noAxeViolations(page)
      await dialog.getByRole("button", { name: c.deleteAll }).click()
      await expect(region).toContainText(c.empty)
      expect(a2h("voice", "list", "--contact", c.person)).toEqual([])
    })

    test("says an edit to a draft in the user's voice is learned from", async ({ page }) => {
      a2h("contact", "update", "--id", c.boss, "--identity-mode", "as_user", "--yes")
      requestApproval(c.boss, c.ok, approvalCopy[lang].note)
      await open(page, "inbox")
      const card = page.getByRole("article", { name: new RegExp(c.bossName) })
      await card.getByRole("button", { name: c.edit }).click()
      await card.getByRole("textbox", { name: c.textbox }).fill(c.editedText)
      await card.getByRole("button", { name: c.approveEdited }).click()
      const note = page.getByRole("status").filter({ hasText: c.learned })
      await expect(note).toBeVisible()
      await noAxeViolations(page)
      await note.getByRole("link").click()
      const item = page.getByRole("region", { name: c.region }).locator(".voice-item")
      await expect(item).toHaveCount(1)
      await expect(item).toContainText(c.edited)
    })
  })
}

// Message formats: list, copy and edit with a live preview, where it is used, deleting, and Try a message part by part.
const formatCopy = {
  zh: { boss: "c_zhang", bossName: "张总", copyToChange: "复制一份再改", copy: "复制", progress: "本周进展", renamed: "本周完成", color: "标题颜色", save: "保存",
    slack: "Slack", feishu: "飞书", json: "看 JSON", useOn: "用在", role: "角色 · 老板", fact: "消息格式", weekly: "周报", announcement: "通知", del: "删除",
    stillUsed: "它还用在这些地方", keep: "不删了", tryTitle: "标题", longTitle: "支付组第 50 周周报：回调重试上线、对账日报、退款联调和测试环境停机安排",
    shortTitle: "支付组周报（第 50 周）", items: "支付回调重试上线\n对账报表改成每日生成", ok: "能发", revise: "改一下再发", blocked: "不能发", overLimit: /最多 30 字/, list: "消息格式" },
  en: { boss: "c_dana", bossName: "Dana Chen", copyToChange: "Copy to change", copy: "Copy", progress: "This week", renamed: "Done this week", color: "Header color", save: "Save",
    slack: "Slack", feishu: "Feishu / Lark", json: "JSON", useOn: "Use it on", role: "Role · Executive", fact: "Message format", weekly: "Weekly report", announcement: "Announcement", del: "Delete",
    stillUsed: "It is still used on", keep: "Keep it", tryTitle: "Title", longTitle: "Payments weekly, week 50: callback retries shipped, daily reconciliation, refunds integration and the test environment downtime plan",
    shortTitle: "Payments weekly (week 50)", items: "Payment callback retries shipped\nReconciliation report now daily", ok: "Good to send", revise: "Revise first", blocked: "Don't send", overLimit: /at most 60/, list: "Message formats" },
}

for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`formats ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = formatCopy[lang]

    test("copies a built-in format, changes a part, and the preview follows", async ({ page }) => {
      await open(page, "rules/format:weekly_report")
      await expect(page.locator(".layer-group.format")).toContainText(c.list)
      await expect(page.getByRole("form")).toHaveCount(0)
      await page.getByRole("button", { name: c.copyToChange }).first().click()
      await page.getByRole("dialog").getByRole("button", { name: c.copy, exact: true }).click()
      const form = page.getByRole("form", { name: new RegExp(c.weekly) })
      const preview = page.getByRole("region", { name: lang === "zh" ? "预览" : "Preview" })
      await expect(preview.locator(".lark-card")).toContainText(c.progress)
      await form.getByRole("textbox", { name: lang === "zh" ? "标签" : "Label" }).nth(1).fill(c.renamed)
      await expect(preview.locator(".lark-card")).toContainText(c.renamed)
      await form.getByRole("radiogroup", { name: c.color }).getByRole("radio", { name: "green" }).click()
      await expect(preview.locator(".lark-card header")).toHaveAttribute("data-color", "green")
      await preview.getByRole("button", { name: c.slack, exact: true }).click()
      await expect(preview.locator(".slack-chat")).toContainText(c.renamed)
      await preview.getByRole("button", { name: c.json }).click()
      await expect(preview.locator("pre")).toContainText('"blocks"')
      await noAxeViolations(page)
      await form.getByRole("button", { name: c.save, exact: true }).click()
      await expect.poll(() => (a2h("format", "list") as { id: string; slots: { label: string }[]; look?: { lark?: { header_color?: string } } }[])
        .find((f) => f.id === "my_weekly_report")).toMatchObject({ slots: expect.arrayContaining([expect.objectContaining({ label: c.renamed })]), look: { lark: { header_color: "green" } } })
      expect((a2h("format", "list") as { id: string; slots: { label: string }[] }[]).find((f) => f.id === "weekly_report")!.slots[1].label).toBe(c.progress)
    })

    test("uses a format on a role, the person page shows it, and deleting lists where it is used", async ({ page }) => {
      await open(page, "rules/format:announcement")
      const usedBy = page.getByRole("region", { name: lang === "zh" ? "用在哪儿" : "Where it's used" })
      await usedBy.getByRole("combobox", { name: c.useOn }).click()
      await page.getByRole("option", { name: c.role }).click()
      await expect(usedBy).toContainText(c.role)
      await expect.poll(() => (a2h("format", "list") as { id: string; used_by: string[] }[]).find((f) => f.id === "announcement")!.used_by).toContain("role:boss")

      await page.goto(page.url().replace(/#.*$/, "") + `#people/${c.boss}`)
      await expect(page.locator(".person-fact").filter({ hasText: c.fact })).toContainText(c.announcement)

      await page.goto(page.url().replace(/#.*$/, "") + "#rules/format:announcement")
      await page.getByRole("button", { name: new RegExp(`^${c.del}`) }).click()
      const dialog = page.getByRole("dialog")
      await expect(dialog).toContainText(c.stillUsed)
      await expect(dialog).toContainText(c.role)
      await noAxeViolations(page)
      await dialog.getByRole("button", { name: c.del, exact: true }).click()
      await expect(dialog).toHaveCount(0)
      expect((a2h("format", "list") as { id: string }[]).map((f) => f.id)).not.toContain("announcement")
    })

    test("writes a message part by part in Try a message, revising until it is good", async ({ page }) => {
      a2h("knob", "set", "--scope", `contact:${c.boss}`, "--set", "format.template=weekly_report")
      await open(page, `people/${c.boss}`)
      const panel = page.locator(".try-message")
      const title = panel.locator(".slot-input").filter({ hasText: c.tryTitle }).first().locator("input")
      await title.fill(c.longTitle)
      await panel.locator(".slot-input").nth(1).locator("textarea").fill(c.items)
      await expect(panel.locator(".try-verdict")).toContainText(new RegExp(`${c.revise}|${c.blocked}`))
      await expect(panel.locator(".slot-problem").first()).toContainText(c.overLimit)
      await expect(panel.locator(".try-issues")).toContainText(lang === "zh" ? "格式：标题" : "Format: Title")
      await expect(panel).not.toContainText(/format_slots|card_valid/)
      await title.fill(c.shortTitle)
      // Slot problems are gone; other rules (a line limit, say) may still ask for a revision.
      await expect(panel.locator(".slot-problem")).toHaveCount(0)
      await expect(panel.locator(".try-verdict")).toContainText(new RegExp(`${c.ok}|${c.revise}|${lang === "zh" ? "硬规则没问题" : "Hard rules are fine"}`))
      await expect(panel.locator(".format-preview .lark-card header")).toHaveText(c.shortTitle)
      await noAxeViolations(page)
    })
  })
}

// Scenarios are gone: nothing on the pages mentions them; rules left on one are pointed out.
// A signature asked for one message: chosen in Try a message, marked on what was sent.
async function restartWithDatabase(db: string) {
  const stopped = new Promise((resolve) => server.once("exit", resolve))
  server.kill()
  await stopped
  copyFileSync(db, join(home, "a2h.db"))
  server = spawn(binary, ["ui", "--no-open", "--format", "json"], { env: { ...process.env, A2H_HOME: home } })
  startupURL = await new Promise<string>((resolve, reject) => {
    let stdout = ""
    server.stdout?.on("data", (data) => { stdout += data; try { resolve(JSON.parse(stdout).url) } catch { /* wait */ } })
    server.once("exit", (code) => reject(new Error(`a2h ui exited ${code}`)))
  })
}

const signCopy = {
  zh: { person: "c_li", name: "李工", text: "李工，接口文档更新好了，有问题找我。", footer: "由 agent 代发", theirs: "按 TA 的设置：由 agent 署名", mine: "只这一条：用你的口吻",
    noFooter: "用你的口吻：不带署名", said: "这条用我的口吻发", switched: "这条临时改成用你的口吻（原本由 agent 署名）", chip: "这条临时改了署名", sign: "这条怎么署名", web: "你在网页上选的" },
  en: { person: "c_alex", name: "Alex Kim", text: "Alex, the API docs are updated; ping me with questions.", footer: "Sent by", theirs: "Their setting: signed by the agent", mine: "This one only: in your voice",
    noFooter: "In your voice: no footer.", said: "send this one in my voice", switched: "This one was switched to in your voice (normally signed by the agent)", chip: "signature changed for this one", sign: "How this one is signed", web: "you picked it on the web" },
}

for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`signing one message ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = signCopy[lang]

    test("switches the signature for one message in Try a message, and the preview follows", async ({ page }) => {
      await open(page, `people/${c.person}`)
      const panel = page.locator(".try-message")
      const choice = panel.getByRole("radiogroup", { name: c.sign })
      await expect(choice.getByRole("radio", { name: c.theirs })).toHaveAttribute("aria-checked", "true")
      await panel.getByRole("textbox").first().fill(c.text)
      const look = panel.getByRole("region", { name: lang === "zh" ? "发出去的样子" : "How it will look" })
      await expect(look.locator(".sent-footer")).toContainText(c.footer)
      await choice.getByRole("radio", { name: c.mine }).click()
      await expect(choice.getByRole("radio", { name: c.mine })).toHaveAttribute("aria-checked", "true")
      await expect(look.locator(".sent-footer")).toHaveCount(0)
      await expect(look).toContainText(c.noFooter)
      await expect(panel.locator(".override-note")).toContainText(c.web)
      await noAxeViolations(page)
      await choice.getByRole("radio", { name: c.theirs }).click()
      await expect(look.locator(".sent-footer")).toContainText(c.footer)
    })

    test("marks a message sent with its signature changed, with the words the user said", async ({ page }) => {
      let out: string
      try {
        out = execFileSync(binary, ["draft", "check", "--to", c.person, "--file", "-", "--identity", "as_user", "--said", c.said, "--format", "json"],
          { env: { ...process.env, A2H_HOME: home }, input: JSON.stringify({ text: c.text }) }).toString()
      } catch (e) { out = String((e as { stdout: Buffer }).stdout) } // exit codes 20-22 are verdicts
      const check = JSON.parse(out) as { check_id: string }
      a2h("message", "log", "add", "--to", c.person, "--method", "api", "--status", "sent", "--check-id", check.check_id, "--text", c.text, "--platform", "lark")
      await open(page, "messages")
      const row = page.locator(".log-row").first()
      await expect(row).toContainText(c.chip)
      await row.click()
      const detail = page.getByRole("region", { name: lang === "zh" ? "消息" : "Message" })
      await expect(detail.locator(".override-note")).toContainText(c.switched)
      await expect(detail.locator(".override-note")).toContainText(c.said)
      await noAxeViolations(page)
    })
  })
}

test.describe("no scenarios zh light", () => {
  test.use({ locale: "zh-CN", colorScheme: "light", viewport: { width: 1360, height: 900 } })

  test("no page mentions scenarios", async ({ page }) => {
    await open(page, "home")
    for (const hash of ["home", "todo", "people/c_li", "people/c_zhang", "rules/global", "rules/role:boss", "rules/format:weekly_report", "messages"]) {
      await page.goto(page.url().replace(/#.*$/, "") + "#" + hash)
      await page.waitForLoadState("networkidle")
      await page.waitForTimeout(300)
      await expect(page.locator("body")).not.toContainText("场景")
      await expect(page.locator("body")).not.toContainText("要说的事")
    }
  })

  test("points out rules and settings left on a scenario, and moves a rule", async ({ page }) => {
    await restartWithDatabase(join(root, "internal", "cli", "testdata", "v0.10.1", "a2h.db"))
    await open(page, "rules/global")
    const note = page.getByRole("note").filter({ hasText: "挂在场景上的规矩和设置已经不生效了" })
    await expect(note).toBeVisible()
    await expect(note).toContainText("client_reply")
    await note.getByRole("button", { name: "坏消息先说对客户的影响" }).click()
    const dialog = page.getByRole("dialog")
    await expect(dialog.getByRole("button", { name: "保存" })).toBeDisabled()
    await noAxeViolations(page)
  })
})

// Settings → Data: export, import with a preview, backup and restore with a second confirmation.
const dataCopy = {
  zh: { data: "数据", yaml: "下载 YAML", rulesFile: "规矩文件", preview: "导入会改什么", importIt: "导入这些改动", ghostTitle: "这个文件会打开「用你的口吻发」",
    ghostImport: "确认导入（包括用我的口吻发）", backup: "下载备份", backupFile: "备份文件", holds: "备份里有什么", sure: "我知道当前数据会被这份备份替换",
    restore: "恢复这份备份", restored: "已恢复", newName: "赵六", li: "李工", liTitle: "后端组长", oldTitle: "后端工程师", changeLi: "联系人「李工」", addNew: "联系人「赵六」",
    replaces: "会整个替换当前数据", temp: "临时加的人", settings: "设置", done: "完成", person: "c_li", tooLarge: "文件太大了" },
  en: { data: "Data", yaml: "Download (YAML)", rulesFile: "Rules file", preview: "What the import would change", importIt: "Import these changes", ghostTitle: "This file turns on writing in your voice",
    ghostImport: "Import, including writing in my voice", backup: "Download backup", backupFile: "Backup file", holds: "What the backup holds", sure: "I understand the current data will be replaced by this backup",
    restore: "Restore this backup", restored: "Restored", newName: "Robin Wu", li: "Alex Kim", liTitle: "Backend Lead", oldTitle: "Backend Engineer", changeLi: "Contact “Alex Kim”", addNew: "Contact “Robin Wu”",
    replaces: "This replaces all of the current data", temp: "Temporary Person", settings: "Settings", done: "Done", person: "c_alex", tooLarge: "too large" },
}

/** The exported pack with the person's title changed, a person added, and optionally their messages written in the user's voice. */
function editedPack(c: typeof dataCopy.zh, ghost = false) {
  const out = execFileSync(binary, ["policy", "export", "--format", "yaml"], { env: { ...process.env, A2H_HOME: home } }).toString()
  const at = out.indexOf(`  - id: ${c.person}\n`)
  expect(at).toBeGreaterThan(0)
  let pack = out.slice(0, at) + `  - id: c_new\n    name: ${c.newName}\n    roles:\n      - role: peer\n        primary: true\n` + out.slice(at)
  pack = pack.replace(`    title: ${c.oldTitle}\n`, `    title: ${c.liTitle}\n`)
  if (ghost) {
    const start = pack.indexOf(`  - id: ${c.person}\n`), knobs = pack.indexOf("    knobs:\n", start)
    pack = pack.slice(0, knobs) + "    knobs:\n      identity:\n        mode: as_user\n" + pack.slice(knobs + "    knobs:\n".length)
  }
  return Buffer.from(pack)
}

for (const [lang, locale, colorScheme, width] of [["zh", "zh-CN", "light", 1280], ["en", "en-US", "dark", 1440]] as const) {
  test.describe(`data ${lang} ${colorScheme} ${width}`, () => {
    test.use({ locale, colorScheme, viewport: { width, height: 900 } })
    const c = dataCopy[lang]

    test("exports the rules and downloads a backup", async ({ page }) => {
      await open(page, "settings")
      const data = page.getByRole("region", { name: c.data })
      const [pack] = await Promise.all([page.waitForEvent("download"), data.getByRole("link", { name: c.yaml }).click()])
      const text = (await pack.createReadStream().then(async (s) => { const parts: Buffer[] = []; for await (const p of s) parts.push(p as Buffer); return Buffer.concat(parts) })).toString()
      expect(text).toContain(`id: ${c.person}`)
      const [backup] = await Promise.all([page.waitForEvent("download"), data.getByRole("link", { name: c.backup }).click()])
      expect(backup.suggestedFilename()).toMatch(/^a2h-backup-.*\.tar\.gz$/)
      await noAxeViolations(page)
    })

    test("previews an import without changing anything, then applies it", async ({ page }) => {
      await open(page, "settings")
      const data = page.getByRole("region", { name: c.data })
      await data.getByLabel(c.rulesFile).setInputFiles({ name: "rules.yaml", mimeType: "application/yaml", buffer: editedPack(c) })
      const preview = data.getByRole("region", { name: c.preview })
      await expect(preview).toContainText(c.changeLi)
      await expect(preview).toContainText(c.addNew)
      await expect(preview).not.toContainText(/c_new|contact:|knobs/)
      expect(a2h("contact", "get", "--id", c.person).title).toBe(c.oldTitle)
      await noAxeViolations(page)
      await preview.getByRole("button", { name: c.importIt }).click()
      await expect(data.getByRole("status")).toBeVisible()
      expect(a2h("contact", "get", "--id", c.person).title).toBe(c.liTitle)
      expect(a2h("contact", "get", "--id", "c_new").name).toBe(c.newName)
    })

    test("calls out an import that turns on writing in the user's voice", async ({ page }) => {
      await open(page, "settings")
      const data = page.getByRole("region", { name: c.data })
      await data.getByLabel(c.rulesFile).setInputFiles({ name: "rules.yaml", mimeType: "application/yaml", buffer: editedPack(c, true) })
      const preview = data.getByRole("region", { name: c.preview })
      await expect(preview.getByRole("alert")).toContainText(c.ghostTitle)
      await expect(preview.getByRole("alert")).toContainText(c.li)
      expect(a2h("contact", "get", "--id", c.person).knobs?.identity?.mode).toBeUndefined()
      await preview.getByRole("button", { name: c.ghostImport }).click()
      await expect(data.getByRole("status")).toBeVisible()
      expect(a2h("contact", "get", "--id", c.person).knobs.identity.mode).toBe("as_user")
    })

    test("restores a backup after a second confirmation, and the pages show its people", async ({ page }) => {
      const file = join(home, "before.tar.gz")
      a2h("backup", "create", "--output", file)
      a2h("contact", "add", "--id", "c_temp", "--name", c.temp)
      await open(page, "settings")
      const data = page.getByRole("region", { name: c.data })
      await data.getByLabel(c.backupFile).setInputFiles(file)
      const holds = data.getByRole("region", { name: c.holds })
      await expect(holds.locator(".data-counts")).toBeVisible()
      await expect(holds).toContainText(c.replaces)
      const restore = holds.getByRole("button", { name: c.restore })
      await expect(restore).toBeDisabled()
      expect((a2h("contact", "list") as { id: string }[]).map((x) => x.id)).toContain("c_temp")
      await noAxeViolations(page)
      await holds.getByLabel(c.sure).check()
      await restore.click()
      await expect(data.getByRole("status")).toContainText(c.restored)
      await expect(data.getByRole("status").locator("code")).toContainText("backups")
      await page.getByRole("dialog", { name: c.settings }).getByRole("button", { name: c.done }).click()
      await page.goto(page.url().replace(/#.*$/, "") + "#people")
      await expect(page.locator(".contact-list")).toContainText(c.li)
      await expect(page.locator(".contact-list")).not.toContainText(c.temp)
    })
  })
}
