import { test, expect, type Page } from "@playwright/test"
import AxeBuilder from "@axe-core/playwright"
import type { Run } from "../src/domain"

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true })
const status = async (page: Page): Promise<Run | null> =>
  (await (await page.request.get("/api/status")).json()).run
async function audit(page: Page) {
  const result = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze()
  const issues = result.violations.map((v) => [
    v.id,
    v.nodes.slice(0, 3).map((n) => [n.target, n.failureSummary]),
  ])
  expect(issues).toEqual([])
}
async function begin(page: Page, label: string) {
  const select = page.getByRole("combobox", { name: "Choose a fault" })
  if (await select.isVisible()) await select.selectOption({ label })
  else await page.locator(".presets").getByText(label, { exact: true }).click()
  await button(page, "Trigger incident").click()
  await expect(page.getByText("Degraded", { exact: true })).toBeVisible()
}
async function approve(page: Page) {
  await button(page, "Review change").click()
  await button(page, "Approve change").click()
  await expect(page.getByRole("heading", { name: "Recovery verified" })).toBeVisible({ timeout: 17000 })
  const r = await status(page)
  expect(r?.approved).toBeTruthy()
  expect(r?.verification?.total).toBe(24)
  expect(r?.verification?.failed).toBe(0)
}

test.beforeEach(async ({ page }) => {
  const r = await status(page)
  if (r) {
    const reset = await page.request.post("/api/runs/" + r.id + "/reset", {
      data: { revision: r.revision },
      headers: { "X-Sentinel": "console" },
    })
    expect(reset.ok()).toBeTruthy()
  }
  await page.goto("/")
  await expect(button(page, "Trigger incident")).toBeVisible()
})
test("network, trace, keyboard and responsive layouts", async ({ page }) => {
  const errors: string[] = []
  page.on("pageerror", (e) => errors.push(e.message))
  for (const width of [320, 375, 390, 700, 768, 971, 1024, 1280, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
    expect(overflow, "horizontal overflow at " + width).toBeLessThanOrEqual(0)
  }
  await page.setViewportSize({ width: 1360, height: 900 })
  await expect(page.getByText("Healthy", { exact: true }).first()).toBeVisible()
  await button(page, "Pause packet motion").click()
  await expect(button(page, "Play packet motion")).toBeVisible()
  await button(page, "Expand map").click()
  await expect(page.getByRole("dialog")).toBeVisible()
  await page.keyboard.press("Escape")
  await page.getByRole("button", { name: /Inspect Checkout/ }).click()
  await button(page, "Inspect recent trace").click()
  await expect(page.locator(".span-row")).toHaveCount(6)
  await button(page, "Replay").click()
  await button(page, "Pause").click()
  await expect(page.getByRole("slider", { name: "Time within request" })).toBeVisible()
  await button(page, "Close").click()
  await button(page, "Last 60s").click()
  await expect(page.getByRole("slider", { name: "Selected second" })).toBeVisible()
  await page.keyboard.press("Escape")
  expect(errors).toEqual([])
})

test("accessible console, guide and evaluation detail", async ({ page }) => {
  await audit(page)
  await button(page, "Guide").click()
  await audit(page)
  await page.keyboard.press("Escape")
  await page.getByRole("link", { name: "Evaluations" }).click()
  await expect(page.locator(".score")).toHaveCount(2)
  await page.locator(".score summary").first().click()
  await expect(page.locator(".trial-list").first()).toBeVisible()
  await audit(page)
})

test("rollback from measured evidence, report exports and trace playback", async ({ page }) => {
  await begin(page, "Worker leak")
  await expect(page.getByText(/Roll back checkout to/)).toBeVisible()
  await page.reload()
  await expect(button(page, "Review change")).toBeVisible()
  const r = await status(page)
  expect(r?.stage).toBe("awaiting")
  expect(r?.case.control.failed).toBe(0)
  await button(page, "Inspect evidence").click()
  await page.locator(".sample summary").first().click()
  await expect(page.getByText("workers_exhausted", { exact: true })).toBeVisible()
  await page.keyboard.press("Escape")
  await approve(page)
  await button(page, "View incident report").click()
  const download = page.waitForEvent("download")
  await page.getByRole("link", { name: "Markdown" }).click()
  expect((await download).suggestedFilename()).toBe(r?.id + ".md")
  await button(page, "Trace replay").click()
  await expect(button(page, "After fix · 204")).toBeVisible()
  await button(page, "After fix · 204").click()
  await expect(page.getByText("HTTP 204", { exact: false }).first()).toBeVisible()
  await button(page, "Replay").click()
  await button(page, "Pause").click()
  await page.keyboard.press("Escape")
  await button(page, "New drill").click()
  await expect(button(page, "Trigger incident")).toBeVisible()
  await page.getByRole("link", { name: "History" }).click()
  await page.getByText("Checkout workers exhausted").first().click()
  await expect(page.getByRole("dialog")).toContainText(r!.id)
  const res = await page.request.get("/api/reports/" + r!.id + "?format=json")
  expect((await res.json()).applied).toBe("rollback")
})

test("decline a provider failover and reject stale approval", async ({ page }) => {
  await begin(page, "Payment outage")
  await expect(page.getByText("Switch payments to standby")).toBeVisible()
  const r = await status(page)
  expect(r?.case.control.failed).toBe(8)
  expect(await page.locator(".routes .link.quiet").count()).toBe(1)
  await button(page, "Review change").click()
  await audit(page)
  await button(page, "Decline").click()
  await expect(page.getByRole("heading", { name: "Change declined" })).toBeVisible()
  expect((await status(page))?.applied).toBeUndefined()
  const stale = await page.request.post("/api/runs/" + r!.id + "/decision", {
    headers: { "X-Sentinel": "console" },
    data: { revision: r!.revision, decision: "approve", action: "failover" },
  })
  expect(stale.status()).toBe(409)
  await expect(page.getByText("Degraded", { exact: true })).toBeVisible()
})

test("mobile replica drain keeps the new release", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await begin(page, "Slow inventory")
  await expect(page.getByText("Drain inventory replica B")).toBeVisible()
  await approve(page)
  const r = await status(page)
  expect(r?.applied).toEqual("drain")
  expect(r?.verification?.version).toEqual(r?.case.live.version)
  await button(page, "View incident report").click()
  await button(page, "Trace replay").click()
  const overflowing = await page.locator("dialog").evaluate((el) => el.scrollWidth > el.clientWidth)
  expect(overflowing).toBeFalsy()
  await audit(page)
})

test("compound failures never offer one-click remediation", async ({ page }) => {
  await begin(page, "Combined failure")
  await expect(page.getByRole("heading", { name: "Manual review" })).toBeVisible()
  expect((await status(page))?.case.live.signals?.length).toBe(2)
  await expect(button(page, "Review change")).toHaveCount(0)
  await button(page, "View incident report").click()
  await page.getByRole("dialog").getByRole("button", { name: "Timeline" }).click()
  await expect(page.getByText("Manual investigation required", { exact: true })).toBeVisible()
})

test("end a mystery drill without claiming recovery", async ({ page }) => {
  await begin(page, "Mystery incident")
  await expect(page.getByRole("heading", { name: "What would you do?" })).toBeVisible()
  await button(page, "Inspect evidence").click()
  await expect(page.locator(".sample")).toHaveCount(2)
  await expect(page.locator(".explanation")).toHaveCount(0)
  await page.keyboard.press("Escape")
  await page.getByText("Roll back checkout", { exact: true }).click()
  await button(page, "Compare answers").click()
  await expect(page.locator(".prediction")).toBeVisible()
  expect((await status(page))?.approved).toBe(false)
  if ((await status(page))?.stage === "escalated") {
    await button(page, "New drill").click()
    return
  }
  await expect(button(page, "Review change")).toBeVisible()
  const r = await status(page)
  await button(page, "End drill").click()
  await button(page, "End and reset").click()
  await expect(button(page, "Trigger incident")).toBeVisible()
  const report = await (await page.request.get("/api/reports/" + r!.id)).json()
  expect(report.stage).toBe("canceled")
  expect(report.approved).toBeFalsy()
})

test("compare four independent copies before deciding, then replay from history", async ({ page }) => {
  await begin(page, "Payment outage")
  await button(page, "Review change").click()
  const original = await status(page)
  const toggle = page.getByRole("button", { name: /Compare fixes/ })
  await toggle.click()
  const rows = page.locator(".outcome-row")
  await expect(rows).toHaveCount(4)
  await expect(rows.nth(1)).toContainText("0/24 passed")
  await expect(rows.nth(2)).toContainText("24/24 passed")
  expect(await status(page)).toEqual(original)
  await rows.nth(1).click()
  await page.locator(".outcome-grid summary").first().click()
  await expect(page.locator(".outcome-grid")).toContainText("acquirer_unavailable")
  await expect(page.locator(".outcome-grid")).toContainText("v2.4.0")
  await audit(page)
  await page.setViewportSize({ width: 320, height: 750 })
  expect(await page.locator("dialog").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(
    0,
  )
  await toggle.click()
  await button(page, "Decline").click()
  await button(page, "New drill").click()
  await expect(button(page, "Trigger incident")).toBeVisible()
  await page.getByRole("link", { name: "History" }).click()
  await page.getByText(original!.id, { exact: false }).first().click()
  await toggle.click()
  await expect(rows.nth(2)).toContainText("24/24 passed")
  expect(await status(page)).toBeNull()
  await audit(page)
})
