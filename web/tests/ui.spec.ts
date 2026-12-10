import { spawn, execFileSync, type ChildProcess } from "node:child_process"
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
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
  home = mkdtempSync(join(tmpdir(), "a2h-browser-"))
  const env = { ...process.env, A2H_HOME: home }
  const english = locale === "en-US"
  execFileSync(binary, ["init", "--lang", english ? "en" : "zh"], { env })
  const people = english ? "en/people.yaml" : "people.yaml"
  execFileSync(binary, ["policy", "apply", "--file", join(root, "examples", people)], { env })
  server = spawn(binary, ["ui", "--no-open", "--format", "json"], { env })
  startupURL = await new Promise<string>((resolve, reject) => {
    let stdout = "", stderr = ""
    server.stderr?.on("data", (data) => { stderr += data })
    server.stdout?.on("data", (data) => {
      stdout += data
      try { resolve(JSON.parse(stdout).url) } catch { /* wait for the full JSON document */ }
    })
    server.once("error", reject)
    server.once("exit", (code) => reject(new Error(`a2h ui exited ${code}: ${stderr}`)))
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

async function open(page: Page, draft = "blocked") {
  await page.goto(startupURL)
  await expect(page).not.toHaveURL(/token=/)
  const recipient = draft === "blocked" ? "张总" : "李工"
  await page.getByRole("button", { name: /^发给/ }).click()
  await page.getByRole("option", { name: new RegExp(recipient) }).click()
  await page.keyboard.press("Escape")
  await page.getByRole("combobox", { name: /^场景 / }).click()
  await page.getByRole("option", { name: draft === "blocked" ? "汇报坏消息" : "索取信息", exact: true }).click()
  const fixture = JSON.parse(readFileSync(join(root, "examples", "drafts", `${draft}.json`), "utf-8"))
  const template = draft === "blocked" ? ["影响", "计划"] : []
  await page.getByRole("textbox", { name: draft === "blocked" ? "结论" : "背景", exact: true }).fill(fixture.summary)
  for (const [index, point] of (fixture.points ?? []).entries()) await page.getByRole("textbox", { name: template[index], exact: true }).fill(point)
  await page.getByRole("textbox", { name: "请求", exact: true }).fill(fixture.ask.question)
  for (const [i, opt] of (fixture.ask.options ?? []).entries()) {
    await page.getByRole("button", { name: "添加选项" }).click()
    await page.getByRole("textbox", { name: `选项 ${i + 1}` }).fill(opt)
  }
  if (fixture.ask.deadline) await page.getByLabel("截止", { exact: true }).fill(fixture.ask.deadline)
  const expected = draft === "blocked" ? "已拦截" : "通过"
  await expect(page.getByRole("heading", { name: expected, exact: true })).toBeVisible()
}

test("checks the blocked example, highlights evidence, and opens both policy pages", async ({ page }) => {
  await open(page)
  await expect(page.getByText("需要本人先过目", { exact: true })).toBeVisible()
  await expect(page.locator("mark").filter({ hasText: "一定" })).toBeVisible()
  await page.locator(".check-card").filter({ hasText: "承诺用语" }).first().hover()
  await expect(page.locator("mark.hot").filter({ hasText: "一定" })).toBeVisible()
  await page.getByRole("button", { name: "查看简报" }).click()
  await expect(page.getByRole("heading", { name: "语气与篇幅" })).toBeVisible()
  await page.getByRole("button", { name: /^发给/ }).click()
  await page.getByRole("option", { name: /李工/ }).click()
  await page.keyboard.press("Escape")
  await expect(page.locator(".brief-warning").filter({ hasText: "各收件人的策略分别计算" })).toBeVisible()
  await expect(page.getByText("several recipients", { exact: false })).toHaveCount(0)
  const quietHours = page.locator(".kv").filter({ has: page.getByText("免打扰", { exact: true }) })
  await expect(quietHours).toContainText("21:00-10:00")
  await expect(quietHours).toContainText("张总")
  await expect(quietHours).toContainText("李工")
  await expect(page.getByText("已合并各收件人的免打扰时段", { exact: false })).toBeVisible()
  await page.getByRole("button", { name: /角色.*老板/ }).click()
  await expect(page.getByRole("button", { name: /角色.*老板/, pressed: true })).toBeVisible()
  await page.getByRole("link", { name: /通讯录/ }).click()
  await page.locator(".contact-list").getByRole("button", { name: /张总/ }).click()
  await expect(page.getByRole("heading", { name: "张总" })).toBeVisible()
  await expect(page.getByText("on_example_zhang", { exact: true })).toHaveCount(0)
  await page.getByRole("button", { name: "显示身份" }).click()
  await expect(page.getByText("+8613800000000", { exact: true })).toBeVisible()
  await page.getByRole("button", { name: "隐藏身份" }).click()
  await expect(page.getByText("on_example_zhang", { exact: true })).toHaveCount(0)
})

test("can select, edit, check and copy a passing draft with the keyboard", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"])
  await page.goto(startupURL)
  await page.keyboard.press("Control+k")
  await expect(page.getByRole("dialog")).toBeVisible()
  const palette = page.getByRole("dialog")
  await palette.getByRole("combobox").fill("commitment")
  await expect(palette.getByRole("option").filter({ hasText: "承诺" })).toBeVisible()
  await page.keyboard.press("Enter")
  await expect(page.getByRole("heading", { name: "简报预览" })).toBeVisible()
  await expect(page.locator(".focused-rule")).toBeVisible()
  await page.getByRole("link", { name: "草稿试检" }).click()
  const picker = page.getByRole("button", { name: /^发给/ })
  await picker.focus()
  await page.keyboard.press("Enter")
  await page.keyboard.insertText("李工")
  await expect(page.getByRole("option", { name: /李工/ })).toBeVisible()
  await page.keyboard.press("ArrowDown")
  await page.keyboard.press("Enter")
  await page.keyboard.press("Escape")
  await expect(picker).toBeFocused()
  const scenario = page.getByRole("combobox", { name: /^场景 / })
  await scenario.focus()
  await expect(scenario).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(page.getByRole("option", { name: "选择场景" })).toBeFocused()
  await page.keyboard.press("Home")
  await expect(page.getByRole("option", { name: "选择场景" })).toBeFocused()
  await page.keyboard.press("ArrowDown")
  await expect(page.getByRole("option", { name: "道歉" })).toBeFocused()
  await page.keyboard.press("ArrowDown")
  await expect(page.getByRole("option", { name: "索取信息" })).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(scenario).toHaveAccessibleName("场景 索取信息")
  await expect(scenario).toBeFocused()
  const channel = page.getByRole("combobox", { name: /^渠道 / })
  await page.keyboard.press("Tab")
  await expect(channel).toBeFocused()
  await page.keyboard.press("Space")
  await expect(page.getByRole("option", { name: "未指定" })).toBeFocused()
  await page.keyboard.press("End")
  await expect(page.getByRole("option", { name: "微信" })).toBeFocused()
  await page.keyboard.press("Escape")
  await expect(channel).toHaveAccessibleName("渠道 未指定")
  await expect(channel).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(page.getByRole("option", { name: "未指定" })).toBeFocused()
  await page.keyboard.press("ArrowDown")
  await expect(page.getByRole("option", { name: "邮件" })).toBeFocused()
  await page.keyboard.press("ArrowDown")
  await expect(page.getByRole("option", { name: "飞书" })).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(channel).toHaveAccessibleName("渠道 飞书")
  const fixture = JSON.parse(readFileSync(join(root, "examples/drafts/pass.json"), "utf-8"))
  await page.getByRole("textbox", { name: "背景", exact: true }).focus()
  await page.keyboard.insertText(fixture.summary)
  await page.getByRole("textbox", { name: "请求", exact: true }).focus()
  await page.keyboard.insertText(fixture.ask.question)
  await page.keyboard.press("Control+Enter")
  await expect(page.getByRole("heading", { name: "通过", exact: true })).toBeVisible()
  await page.getByRole("button", { name: "复制结果" }).focus()
  await page.keyboard.press("Enter")
  await expect(page.getByRole("button", { name: "已复制" })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain(fixture.summary)
})

test("shows a quiet checklist and keeps long options inside the scrollable workspace", async ({ page }, info) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" })
  await page.goto(startupURL)
  const steps = page.getByRole("complementary", { name: "草稿试检" }).getByRole("listitem")
  await expect(steps).toHaveText(["选收件人", "选场景", "写草稿"])
  await expect(page.locator(".database-path")).toBeVisible()
  await expect(page.locator(".page-content")).toHaveCSS("opacity", "1")
  await page.screenshot({ path: info.outputPath("a2h-ui11-light-1440.png") })

  await page.setViewportSize({ width: 720, height: 600 })
  expect(await page.evaluate(() => document.documentElement.scrollHeight)).toBe(600)
  await page.setViewportSize({ width: 960, height: 600 })
  const path = page.locator(".database-path")
  await expect(path).toHaveText(home.split(/[\\/]/).at(-1)!)
  await expect(path).toHaveAttribute("title", join(home, "a2h.db"))

  await page.getByRole("button", { name: "添加选项" }).click()
  const option = page.getByRole("textbox", { name: "选项 1" })
  const longChoice = "保留周五，缩小演示范围，剩余内容改到下周再安排。".repeat(6)
  await option.fill(longChoice)
  await expect(option).toHaveValue(longChoice)
  expect(await option.evaluate((field) => field.scrollHeight <= field.clientHeight + 1 && field.clientHeight > 60)).toBe(true)

  const content = page.locator(".page-content")
  expect(await content.evaluate((element) => element.scrollHeight > element.clientHeight)).toBe(true)
  await content.evaluate((element) => { element.scrollTop = element.scrollHeight })
  expect(await content.evaluate((element) => element.scrollTop)).toBeGreaterThan(0)
  expect(await page.evaluate(() => ({
    documentHeight: document.documentElement.scrollHeight,
    windowHeight: innerHeight,
    windowScroll: scrollY,
  }))).toEqual({ documentHeight: 600, windowHeight: 600, windowScroll: 0 })
})

for (const width of [1280, 1440]) {
  for (const theme of ["light", "dark"] as const) {
    test(`capture ${theme} at ${width}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 900 })
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" })
      await open(page)
      expect(await page.locator("html").getAttribute("data-theme")).toBe(theme)
      const screenshot = info.outputPath(`a2h-check-${theme}-${width}.png`)
      await page.getByRole("heading", { name: "草稿试检" }).click()
      await page.screenshot({ path: screenshot, fullPage: true })
      await info.attach("Draft check", { path: screenshot, contentType: "image/png" })
      if (width === 1440) {
        const accessibility = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze()
        expect(accessibility.violations.map(({ id, nodes }) => ({ id, targets: nodes.map((node) => node.target) }))).toEqual([])
      }
    })
  }
}

test("English browser labels preserve the policy language", async ({ browser }) => {
  const context = await browser.newContext({ locale: "en-US" })
  try {
    const page = await context.newPage()
    await page.goto(startupURL)
    await expect(page.getByRole("heading", { name: "Draft check" })).toBeVisible()
    await page.getByRole("link", { name: /Contacts/ }).click()
    await expect(page.getByRole("button", { name: /张总/ })).toBeVisible()
  } finally {
    await context.close()
  }
})

test("Chinese account cards reveal just one platform and clear the identifiers", async ({ page }, info) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" })
  await page.goto(startupURL)
  await page.getByRole("link", { name: /通讯录/ }).click()
  const contacts = page.locator(".contact-list")
  await contacts.getByRole("button", { name: /刘总/ }).click()
  const panel = page.getByRole("region", { name: "平台账号" })
  const wechat = panel.getByRole("region", { name: "微信", exact: true })
  await expect(wechat.getByText("私人", { exact: true })).toBeVisible()
  await expect(wechat.getByText("首选", { exact: true })).toBeVisible()
  await expect(wechat.getByText("刘总（私人）")).toBeVisible()
  await expect(wechat.getByText("wxid_example_liu")).toHaveCount(0)
  await expect(panel.getByRole("region", { name: "企业微信", exact: true })).toBeVisible()
  await expect(page.getByRole("heading", { name: /^身份/ })).toBeVisible()
  await expect(page.locator(".page-content")).toHaveCSS("opacity", "1")
  await page.screenshot({ path: info.outputPath("a2h-accounts-zh-light.png") })

  const response = page.waitForResponse((res) => res.url().includes("/accounts?reveal=1&platform=wechat"))
  await wechat.getByRole("button", { name: "显示微信标识" }).click()
  expect((await response).headers()["cache-control"]).toBe("no-store")
  await expect(wechat.getByText("wxid_example_liu")).toBeVisible()
  await expect(panel.getByText("wm_example_liu")).toHaveCount(0)
  await wechat.getByRole("button", { name: "隐藏微信标识" }).click()
  await expect(wechat.getByText("wxid_example_liu")).toHaveCount(0)
  await wechat.getByRole("button", { name: "显示微信标识" }).click()
  await expect(wechat.getByText("wxid_example_liu")).toBeVisible()
  await contacts.getByRole("button", { name: /李工/ }).click()
  await contacts.getByRole("button", { name: /刘总/ }).click()
  await expect(wechat.getByText("wxid_example_liu")).toHaveCount(0)

  await page.getByRole("link", { name: "记录", exact: true }).click()
  await expect(page.getByRole("heading", { name: "记录", exact: true })).toBeVisible()
  await expect(page.getByText("a2h message log add", { exact: true })).toBeVisible()
})

test.describe("English records", () => {
  test.use({ locale: "en-US", colorScheme: "dark", viewport: { width: 1440, height: 900 } })

  test("filters logged messages and opens historical check details", async ({ page }, info) => {
    const env = { ...process.env, A2H_HOME: home }
    const cli = (args: string[]) => execFileSync(binary, args, { env, encoding: "utf-8" })
    const source = join(home, "checked.json")
    writeFileSync(source, JSON.stringify({ text: "The integration test found a retry issue. The team plans another run tomorrow." }))
    const result = JSON.parse(cli(["draft", "check", "--to", "c_dana", "--scenario", "bad_news", "--file", source]))
    const sentText = "The integration test found a retry issue. The team plans another run on Friday."
    cli(["message", "log", "add", "--to", "c_dana", "--method", "api", "--status", "sent",
      "--platform", "slack", "--check-id", result.check_id, "--text", sentText])
    cli(["message", "log", "add", "--to", "c_alex", "--method", "cli", "--status", "sent",
      "--platform", "telegram", "--scenario", "ask_info", "--text", "This text is stored as a hash.", "--no-text"])
    cli(["message", "log", "add", "--to", "c_jordan", "--method", "computer_use", "--status", "scheduled",
      "--platform", "wechat", "--scenario", "status_update", "--text", "The summary is ready for review."])

    await page.goto(startupURL)
    await page.getByRole("link", { name: /Contacts/ }).click()
    await page.locator(".contact-list").getByRole("button", { name: /Dana Chen/ }).click()
    await expect(page.getByRole("region", { name: "Platform accounts" }).getByRole("heading", { name: "WeChat" })).toBeVisible()
    await page.getByRole("link", { name: "Records" }).click()
    await expect(page.getByRole("heading", { name: "Records", exact: true })).toBeVisible()
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark")
    const timeline = page.getByRole("region", { name: "Message timeline" })
    const rows = timeline.getByRole("button")
    await expect(rows).toHaveCount(3)
    await expect(rows.nth(0)).toContainText("Jordan Lee")
    await expect(rows.nth(2)).toContainText("Dana Chen")
    await timeline.getByRole("button", { name: /Dana Chen/ }).click()
    const detail = page.getByRole("complementary", { name: "Record details" })
    await expect(detail.getByText(sentText)).toBeVisible()
    await expect(detail.getByText(result.check_id, { exact: true })).toBeVisible()
    await expect(detail.getByText(result.policy_version, { exact: true })).toBeVisible()
    await expect(detail.getByText("Yes", { exact: true })).toBeVisible()
    await expect(detail.getByText("Passed", { exact: true })).toBeVisible()
    await expect(detail.getByText("Missing approval", { exact: true })).toBeVisible()
    await expect(page.locator(".page-content")).toHaveCSS("opacity", "1")
    await page.screenshot({ path: info.outputPath("a2h-records-en-dark.png") })

    await page.getByRole("combobox", { name: /^Flag / }).click()
    await page.getByRole("option", { name: "Edited after check" }).click()
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText("Dana Chen")
    await page.getByRole("combobox", { name: /^Flag / }).click()
    await page.getByRole("option", { name: "All", exact: true }).click()
    await page.getByRole("combobox", { name: /^Platform / }).click()
    await page.getByRole("option", { name: "Telegram" }).click()
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText("Alex Kim")
    await expect(detail.getByText("--no-text", { exact: true })).toBeVisible()
    await expect(detail.getByText("No draft check was linked to this entry.")).toBeVisible()
    await page.getByRole("combobox", { name: /^Recipient / }).click()
    await page.getByRole("option", { name: "Dana Chen" }).click()
    await expect(page.getByText("No records match these filters.")).toBeVisible()
  })
})
