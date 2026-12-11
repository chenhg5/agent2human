// v0.5 prototype: People and Rules on the real API (docs/api.md). What to keep in
// mind and try a message are still mock data, so they are not asserted here.
import { spawn, execFileSync, type ChildProcess } from "node:child_process"
import { mkdtempSync, rmSync } from "node:fs"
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
