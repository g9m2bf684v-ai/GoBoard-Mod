#!/usr/bin/env node
// Collect UI message keys (the Chinese source text) and check every locale file.
// The source language is zh-CN and is not shipped as a JSON file, so source keys
// are used directly when a translation is missing.
import { readFile, writeFile, readdir } from "node:fs/promises"
import { join } from "node:path"

const APPS = ["user", "admin", "staff"]
const SOURCE = "zh-CN"
const command = process.argv[2] ?? "check"

async function walk(dir) {
  const out = []
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name === "dist") continue
    const path = join(dir, entry.name)
    if (entry.isDirectory()) out.push(...(await walk(path)))
    else if (/\.(ts|tsx)$/.test(entry.name)) out.push(path)
  }
  return out
}

// Matches t("key"), t('key'), msg("key") and msg('key'). Dynamic t(label) keys
// are declared as msg() constants and are therefore still collected.
const call = /\b(?:t|msg)\(\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')/g

function unescape(value) {
  return value.replace(/\\(["'\\])/g, "$1").replace(/\\n/g, "\n")
}

async function keysOf(app) {
  const keys = new Set()
  for (const file of await walk(join("apps", app, "src"))) {
    const text = await readFile(file, "utf8")
    for (const match of text.matchAll(call)) {
      keys.add(unescape(match[1] ?? match[2]))
    }
  }
  return [...keys].sort()
}

async function main() {
  let failed = false
  for (const app of APPS) {
    const localeDir = join("apps", app, "src", "locales")
    const files = (await readdir(localeDir)).filter((name) => name.endsWith(".json")).sort()
    const keys = await keysOf(app)
    for (const file of files) {
      const locale = file.replace(/\.json$/, "")
      if (locale === SOURCE) continue
      const path = join(localeDir, file)
      const messages = JSON.parse(await readFile(path, "utf8"))
      const missing = keys.filter((key) => !(key in messages))
      if (command === "fix" && missing.length > 0) {
        for (const key of missing) messages[key] = key
        const sorted = Object.fromEntries(Object.keys(messages).sort().map((key) => [key, messages[key]]))
        await writeFile(path, `${JSON.stringify(sorted, null, 2)}\n`)
        console.log(`${app}/${locale}: added ${missing.length} fallback keys`)
      } else if (missing.length > 0) {
        failed = true
        console.error(`${app}/${locale}: ${missing.length} missing keys`)
        if (command === "missing") for (const key of missing) console.error(`  ${key}`)
      }
    }
  }
  if (failed && command !== "fix") process.exitCode = 1
}

await main()
