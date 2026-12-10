import { spawn, execFileSync, type ChildProcess } from "node:child_process"
import { mkdtempSync, readFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { test, expect, type Page } from "@playwright/test"
import AxeBuilder from "@axe-core/playwright"

const root = resolve(process.cwd(), "..")
const binary = join(root, "bin", "a2h")
let home: string
let server: ChildProcess
let startupURL: string

test.beforeEach(async () => {
  home = mkdtempSync(join(tmpdir(), "a2h-browser-"))
  const env = { ...process.env, A2H_HOME: home }
  execFileSync(binary, ["init"], { env })
  execFileSync(binary, ["policy", "apply", "--file", join(root, "examples", "people.yaml")], { env })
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
  await page.getByLabel("场景", { exact: true }).selectOption(draft === "blocked" ? "bad_news" : "ask_info")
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
  await page.getByRole("button", { name: "查看 Brief" }).click()
  await expect(page.getByRole("heading", { name: "语气与篇幅" })).toBeVisible()
  await page.getByRole("button", { name: /角色.*老板/ }).click()
  await expect(page.getByRole("button", { name: /角色.*老板/, pressed: true })).toBeVisible()
  await page.getByRole("link", { name: /通讯录/ }).click()
  await page.locator(".contact-list").getByRole("button", { name: /张总/ }).click()
  await expect(page.getByRole("heading", { name: "张总" })).toBeVisible()
  await expect(page.getByText("on_example_zhang", { exact: true })).toHaveCount(0)
  await page.getByRole("button", { name: "显示身份" }).click()
  await expect(page.getByText("on_example_zhang", { exact: true })).toBeVisible()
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
  await expect(page.getByRole("heading", { name: "Brief 预览" })).toBeVisible()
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
  const scenario = page.getByLabel("场景", { exact: true })
  await scenario.focus()
  await page.keyboard.press("Home")
  await page.keyboard.press("ArrowDown")
  await page.keyboard.press("ArrowDown")
  await page.keyboard.press("Enter")
  await expect(scenario).toHaveValue("ask_info")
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
