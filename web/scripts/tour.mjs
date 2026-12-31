// A single, shareable offline artifact built from the same React components.
// Build from explicit synthetic fixtures. Never read the private state directory.
import { readFile, readdir, writeFile } from "node:fs/promises"
import { build } from "vite"
import { fileURLToPath } from "node:url"
import { createHash } from "node:crypto"
import { resolve } from "node:path"

process.chdir(fileURLToPath(new URL("..", import.meta.url)))
const alternatives = JSON.parse(await readFile("../docs/alternatives.json", "utf8"))
const cases = JSON.parse(await readFile("../docs/cases.json", "utf8"))
if (
  cases.length !== 4 ||
  cases.some(
    (x, i) =>
      x.scenario !== ["payments", "pool", "inventory", "compound"][i] ||
      !x.finding ||
      !x.finished ||
      alternatives[x.id]?.branches?.length !== 4,
  )
) {
  throw new Error("Expected four completed synthetic drills in tour order")
}
const picture = await readFile("public/sentinel.svg")
const icon = "data:image/svg+xml;base64," + picture.toString("base64")
const result = await build({
  configFile: false,
  publicDir: false,
  logLevel: "error",
  define: {
    __SENTINEL_CASES__: JSON.stringify(cases),
    __SENTINEL_ALTERNATIVES__: JSON.stringify(alternatives),
    __SENTINEL_ICON__: JSON.stringify(icon),
  },
  build: {
    write: false,
    modulePreload: false,
    cssCodeSplit: false,
    assetsInlineLimit: 1_000_000,
    rollupOptions: {
      input: resolve("src/tour.tsx"),
      output: { format: "iife", inlineDynamicImports: true },
    },
  },
})
const files = result.output
const js = files.find((f) => f.type === "chunk").code.replaceAll(/<\/script/gi, "<\\/script")
const css = files.find((f) => f.fileName.endsWith(".css")).source
if (files.length !== 2 || css.includes("url(/") || js.includes("EventSource") || js.includes("X-Sentinel"))
  throw new Error("Unexpected external tour resources")
const licenses = []
for (const name of (await readdir("public/licenses")).sort()) {
  licenses.push(name + "\n" + (await readFile("public/licenses/" + name, "utf8")))
}
const digest = createHash("sha256").update(js).digest("base64")
const html = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'sha256-${digest}'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'">
<title>Sentinel · Recorded incident lab</title>
<meta name="description" content="Investigate four checkout failures. Replay a request, choose a fix and compare the results with a recorded experiment.">
<link rel="icon" href="${icon}">
<style>${css}</style>
</head>
<body><div id="root"></div><noscript>Enable JavaScript to replay these recorded drills.</noscript>
<script>${js}</script>
<script type="text/plain" id="licenses">${licenses.join("\n\n")}</script>
</body></html>`
await writeFile("../docs/tour.html", html)
console.log("Built docs/tour.html (" + Math.ceil(Buffer.byteLength(html) / 1024) + " KiB)")
