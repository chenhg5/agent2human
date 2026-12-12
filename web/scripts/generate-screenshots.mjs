// Capture the checked-in workbench screenshots from isolated, synthetic data.
// Run from the repository root: node web/scripts/generate-screenshots.mjs
import { execFileSync, spawn } from "node:child_process"
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join, resolve } from "node:path"
import { fileURLToPath } from "node:url"
import { chromium } from "@playwright/test"

const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..")
const binary = join(root, "bin", "a2h")
const images = join(root, "docs", "images")
const windowSize = { width: 1360, height: 900 }
const cases = [
  {
    lang: "en", locale: "en-US", contact: "c_dana",
    draft: "Dana, the payments migration is done and the rollback plan is in the doc.",
    note: "Dana asked this morning",
    blocked: "Alex is an idiot. The payments migration can wait.",
    input: "Your message", mark: "idiot", approval: "To Dana Chen",
    card: "Weekly report", preview: "Preview",
  },
  {
    lang: "zh", locale: "zh-CN", contact: "c_zhang",
    draft: "张总，支付迁移已完成，回滚方案见文档。",
    note: "张总今天上午问过",
    blocked: "李工那个蠢货，支付迁移明天再说。",
    input: "要发的话", mark: "蠢货", approval: "给张总",
    card: "周报", preview: "预览",
  },
]

function run(env, ...args) {
  return JSON.parse(execFileSync(binary, [...args, "--format", "json"], { env }).toString())
}

function checkedDraft(env, to, text) {
  const args = ["draft", "check", "--to", to, "--file", "-", "--format", "json"]
  try {
    return JSON.parse(execFileSync(binary, args, { env, input: JSON.stringify({ text }) }).toString())
  } catch (error) {
    // Nonzero exits are normal for draft verdicts; the JSON remains on stdout.
    if (!error.stdout?.length) throw error
    return JSON.parse(error.stdout.toString())
  }
}

function fakeJudge(home) {
  const file = join(home, "judge.mjs")
  writeFileSync(file, `#!/usr/bin/env node
let input = ""
process.stdin.on("data", chunk => { input += chunk })
process.stdin.on("end", () => {
  const { questions } = JSON.parse(input)
  process.stdout.write(JSON.stringify({ answers: questions.map(q => ({ rule_id: q.id, ok: true, quote: "", reason: "Fine." })) }))
})
`)
  chmodSync(file, 0o700)
  return file
}

async function startUI(env) {
  const server = spawn(binary, ["ui", "--no-open", "--format", "json"], { env })
  const url = await new Promise((resolveURL, reject) => {
    let output = ""
    server.stdout.on("data", chunk => {
      output += chunk
      try { resolveURL(JSON.parse(output).url) } catch { /* wait for a complete line */ }
    })
    server.once("exit", code => reject(new Error(`a2h ui exited ${code}`)))
  })
  return { server, url }
}

async function capture(page, name) {
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(images, name), animations: "disabled" })
}

async function open(page, base, hash) {
  await page.goto(`${base}#${hash}`)
  await page.locator(".app-shell").waitFor()
}

async function generate(browser, c) {
  const home = mkdtempSync(join(tmpdir(), `a2h-screenshots-${c.lang}-`))
  const env = { ...process.env, A2H_HOME: home, A2H_NO_UPDATE_CHECK: "1" }
  let server
  let context
  try {
    run(env, "init", "--lang", c.lang)
    run(env, "policy", "apply", "--file", join(root, "examples", c.lang === "en" ? "en/people.yaml" : "people.yaml"))
    run(env, "judge", "set", "--type", "command", "--command", fakeJudge(home))
    const check = checkedDraft(env, c.contact, c.draft)
    if (check.verdict !== "ok") throw new Error(`Expected an ok draft for ${c.lang}: ${check.verdict}`)
    run(env, "approval", "request", "--check-id", check.check_id, "--note", c.note)

    const ui = await startUI(env)
    server = ui.server
    context = await browser.newContext({
      locale: c.locale, colorScheme: "light", reducedMotion: "reduce",
      viewport: windowSize, deviceScaleFactor: 1,
    })
    const page = await context.newPage()
    await page.goto(ui.url)
    await page.getByRole("button", { name: /^(Open workbench|进入工作台)$/ }).click()
    const base = page.url().replace(/#.*$/, "")

    await open(page, base, `people/${c.contact}`)
    await page.locator(".person-page .rule-source-group").first().waitFor()
    await capture(page, `ui-person-${c.lang}.png`)

    await page.locator(".person-page .rule-source-group").nth(1)
      .evaluate(el => el.scrollIntoView({ block: "start" }))
    await capture(page, `ui-rules-${c.lang}.png`)

    const tryPanel = page.locator(".try-message")
    await tryPanel.getByRole("textbox", { name: c.input }).fill(c.blocked)
    await tryPanel.locator("mark").filter({ hasText: c.mark }).waitFor()
    await tryPanel.evaluate(el => el.scrollIntoView({ block: "center" }))
    await capture(page, `ui-try-${c.lang}.png`)

    await open(page, base, "todo")
    await page.getByRole("article", { name: new RegExp(c.approval) }).waitFor()
    await capture(page, `ui-approval-${c.lang}.png`)

    await open(page, base, "rules/format:weekly_report")
    await page.getByRole("region", { name: c.preview }).locator(".lark-card").waitFor()
    await capture(page, `ui-format-${c.lang}.png`)
  } finally {
    await context?.close()
    if (server?.exitCode === null) {
      await new Promise(resolveExit => { server.once("exit", resolveExit); server.kill() })
    }
    rmSync(home, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 })
  }
}

const browser = await chromium.launch({
  executablePath: process.env.A2H_BROWSER || undefined,
})
try {
  for (const c of cases) await generate(browser, c)
} finally {
  await browser.close()
}
