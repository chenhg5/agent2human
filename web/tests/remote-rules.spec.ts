import { execFileSync, spawn, type ChildProcess } from "node:child_process"
import { existsSync, mkdtempSync, rmSync } from "node:fs"
import { createServer } from "node:net"
import { tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { expect, test } from "@playwright/test"

test.use({ locale: "en-US" })

test("a paired browser edits rules on the hub", async ({ page }) => {
  const binary = resolve("..", "bin", "a2h")
  const home = mkdtempSync(join(tmpdir(), "a2h-remote-rules-"))
  const hub = join(home, "hub"), client = join(home, "client")
  const env = (dir: string) => ({ ...process.env, A2H_HOME: dir, A2H_NO_UPDATE_CHECK: "1" })
  const cli = (dir: string, ...args: string[]) =>
    JSON.parse(execFileSync(binary, [...args, "--format", "json"], { env: env(dir) }).toString())
  const reservation = createServer()
  await new Promise<void>((ok) => reservation.listen(0, "127.0.0.1", ok))
  const addr = reservation.address()
  if (!addr || typeof addr === "string") throw new Error("Expected a TCP port")
  await new Promise<void>((ok, fail) => reservation.close((err) => err ? fail(err) : ok()))
  const host = `127.0.0.1:${addr.port}`
  const url = `http://${host}`
  let hubProcess: ChildProcess | undefined
  let ui: ChildProcess | undefined
  async function stop(process?: ChildProcess) {
    if (!process || process.exitCode !== null || process.signalCode !== null) return
    const exited = new Promise((done) => process.once("exit", done))
    process.kill()
    await exited
  }
  try {
    cli(hub, "init", "--lang", "en")
    hubProcess = spawn(binary, ["serve", "--listen", host], { env: env(hub) })
    await expect.poll(async () => (await fetch(url + "/healthz").catch(() => undefined))?.status).toBe(200)
    const token = cli(hub, "remote", "token", "create", "--name", "browser-test", "--url", url)
    cli(client, "remote", "connect", "--pair", token.pairing_code)
    ui = spawn(binary, ["ui", "--no-open", "--format", "json"], { env: env(client) })
    const entry = await new Promise<string>((ok, fail) => {
      let stdout = ""
      ui?.stdout?.on("data", (data) => { stdout += data; try { ok(JSON.parse(stdout).url) } catch { /* wait */ } })
      ui?.once("exit", (code) => fail(new Error(`client workbench exited ${code}`)))
    })
    await page.goto(entry)
    await page.getByRole("button", { name: "Open workbench" }).click()
    await expect(page.getByRole("heading", { name: "Remote rules" })).toBeVisible()
    await expect(page.getByText(url, { exact: true })).toBeVisible()
    await page.getByRole("button", { name: "Add a rule", exact: true }).click()
    const dialog = page.getByRole("dialog")
    const original = "Keep the weekly summary concise."
    const changed = "Keep the weekly summary to one paragraph."
    await dialog.getByLabel("In one sentence").fill(original)
    await dialog.getByRole("button", { name: "Better to" }).click()
    await dialog.getByRole("button", { name: "Add", exact: true }).click()
    await expect(page.getByText(original, { exact: true })).toBeVisible()
    await page.getByRole("button", { name: `Edit: ${original}` }).click()
    await dialog.getByLabel("In one sentence").fill(changed)
    await dialog.getByRole("button", { name: "Save", exact: true }).click()
    await expect(page.getByText(changed, { exact: true })).toBeVisible()
    expect(cli(hub, "rule", "list").some((rule: {statement: string}) => rule.statement === changed)).toBe(true)
    expect(existsSync(join(client, "a2h.db"))).toBe(false)
  } finally {
    await stop(ui)
    await stop(hubProcess)
    rmSync(home, { recursive: true, force: true })
  }
})
