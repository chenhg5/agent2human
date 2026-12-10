import { readdirSync, readFileSync } from "node:fs"
import { gzipSync } from "node:zlib"

// The budget covers the first screen: the entry chunk named in index.html and
// every chunk it imports statically. Pages loaded with import() are counted only
// in the total, which has a wider budget.
const dist = new URL("../../internal/web/dist/", import.meta.url)
const assets = new URL("assets/", dist)
const html = readFileSync(new URL("index.html", dist), "utf-8")
const size = (file) => gzipSync(readFileSync(new URL(file, assets))).length
const name = (path) => path.split("/").pop()

const initial = new Set()
const pending = [...html.matchAll(/<script[^>]+type="module"[^>]+src="([^"]+\.js)"|<link[^>]+rel="modulepreload"[^>]+href="([^"]+\.js)"/g)]
  .map((match) => name(match[1] ?? match[2]))
while (pending.length) {
  const file = pending.pop()
  if (initial.has(file)) continue
  initial.add(file)
  const code = readFileSync(new URL(file, assets), "utf-8")
  // Static imports only: `import ... from "./x.js"` and bare `import "./x.js"`, never `import("./x.js")`.
  for (const match of code.matchAll(/\bimport\s*(?:[\w$*{}\s,]+?\s*from\s*)?["']\.\/([^"']+\.js)["']/g)) pending.push(match[1])
}

const scripts = readdirSync(assets).filter((path) => path.endsWith(".js"))
const first = [...initial].reduce((total, file) => total + size(file), 0)
const all = scripts.reduce((total, file) => total + size(file), 0)
console.log(`Frontend JS, first screen: ${first.toLocaleString("en")} bytes gzip in ${initial.size} file(s) (limit 200,000)`)
console.log(`Frontend JS, all pages: ${all.toLocaleString("en")} bytes gzip in ${scripts.length} files (limit 300,000)`)
if (!initial.size || first > 200_000 || all > 300_000) process.exitCode = 1
