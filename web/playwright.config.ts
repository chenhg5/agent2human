import { defineConfig } from "@playwright/test"

export default defineConfig({
  testDir: "./tests",
  workers: 1,
  use: {
    browserName: "chromium",
    locale: "zh-CN",
    reducedMotion: "reduce",
    launchOptions: process.env.A2H_BROWSER ? { executablePath: process.env.A2H_BROWSER } : {},
  },
})
