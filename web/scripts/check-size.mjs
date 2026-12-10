import { readdirSync, readFileSync } from "node:fs"
import { gzipSync } from "node:zlib"

const assets = new URL("../../internal/web/dist/assets/", import.meta.url)
const scripts = readdirSync(assets).filter((path) => path.endsWith(".js"))
const bytes = scripts.reduce((total, path) => total + gzipSync(readFileSync(new URL(path, assets))).length, 0)
console.log(`Frontend JS: ${bytes.toLocaleString("en")} bytes gzip (limit 200,000)`)
if (!scripts.length || bytes > 200_000) process.exitCode = 1
