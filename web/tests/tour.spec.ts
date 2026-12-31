import { test, expect } from "@playwright/test"
import { pathToFileURL } from "node:url"
import { resolve } from "node:path"
import AxeBuilder from "@axe-core/playwright"

test("offline tour makes zero HTTP requests and replays all four captured cases", async ({
  page,
  context,
}) => {
  const attempted: string[] = []
  page.on("request", (r) => {
    if (/^https?:/.test(r.url())) attempted.push(r.url())
  })
  const errors: string[] = []
  page.on("pageerror", (err) => errors.push(err.message))
  await context.setOffline(true)
  await page.goto(pathToFileURL(resolve("../docs/tour.html")).href)
  const click = async (name: string) => page.getByRole("button", { name, exact: true }).click()
  await expect(page.getByRole("heading", { name: "Would you roll back checkout?" })).toBeVisible()
  await click("About this tour")
  await page.keyboard.press("Escape")
  for (const width of [320, 375, 390, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 925 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(
      0,
    )
  }
  const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze()
  expect(results.violations.map((v) => [v.id, v.nodes[0].target])).toEqual([])
  const cases = [
    "Switch payment providers",
    "Roll back checkout",
    "Drain inventory replica B",
    "Escalate without making a change",
  ]
  for (const [i, choice] of cases.entries()) {
    await click("Replay")
    await click("Pause")
    await click("Inspect evidence")
    await expect(page.locator(".sample")).toHaveCount(2)
    await page.keyboard.press("Escape")
    await page.getByRole("radio", { name: choice }).check()
    await click("Compare answers")
    await expect(page.getByRole("heading", { name: "Your call matched" })).toBeVisible()
    await click("Compare fixes")
    const rows = page.locator(".outcome-row")
    await expect(rows).toHaveCount(4)
    await expect(rows.nth([2, 1, 3, 2][i])).toContainText(i === 3 ? "12/24 passed" : "24/24 passed")
    await rows.nth(1).click()
    await page.locator(".outcome-grid summary").first().click()
    await expect(page.locator(".outcome-grid .trace-view").first()).toBeVisible()
    await page.keyboard.press("Escape")
    await click("View timeline")
    await expect(page.getByRole("dialog")).toContainText(
      i === 3 ? "Manual investigation required" : "Recovery verified",
    )
    await page.keyboard.press("Escape")
    if (i < 3) await click("Next drill")
  }
  await click("Restart tour")
  await expect(page.getByText("0 of 4 revealed")).toBeVisible()
  expect(attempted).toEqual([])
  expect(errors).toEqual([])
})
