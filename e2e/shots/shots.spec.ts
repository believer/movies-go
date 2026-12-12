import { expect, test } from "@playwright/test"
import { baseURL } from "../env"
import { mintToken } from "../fixtures"
import { section } from "../section"

/* One screenshot per page and project, named so shots.sh pairs before with
 * after. SHOTS lists pages as "/path#Section title", comma-separated; without
 * a section the whole page is shot. */
const dir = process.env.SHOTS_DIR
const label = process.env.SHOTS_LABEL
const shots = (process.env.SHOTS ?? "")
	.split(",")
	.map((shot) => shot.trim())
	.filter(Boolean)

const slug = (text: string) =>
	text
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, "-")
		.replace(/^-|-$/g, "")

/* SHOTS_LOGIN shoots pages as the seed's admin, with its Watches, Ratings and
 * the buttons only a logged-in user sees */
if (process.env.SHOTS_LOGIN) {
	test.beforeEach(async ({ context }) => {
		await context.addCookies([
			{ name: "token", value: mintToken(1), url: baseURL },
		])
	})
}

for (const shot of shots) {
	const [path, title] = shot.split("#")

	test(shot, async ({ page }, { project }) => {
		const file = `${dir}/${label}-${slug(path)}${title ? `-${slug(title)}` : ""}-${project.name}.png`

		await page.goto(path)
		// Sections that load after the page (section.Lazy) replace their
		// placeholder, even with an empty 404 like watch providers'
		await expect(page.locator('[hx-trigger="load"]')).toHaveCount(0)

		if (!title) {
			await page.screenshot({ path: file, fullPage: true })
			return
		}

		/* An area, like DevTools' Capture area screenshot: the section and
		 * whatever overflows it, as wide as the page allows. A node screenshot
		 * crops to the section's box and hides text that overflows it. */
		const clip = await section(page, title).evaluate((element) => {
			const range = document.createRange()
			range.selectNodeContents(element)
			const rects = [
				element.getBoundingClientRect(),
				range.getBoundingClientRect(),
				...[...element.querySelectorAll("*")].map((child) =>
					child.getBoundingClientRect()
				),
			].filter(({ width, height }) => width > 0 && height > 0)

			const margin = 16
			const left = Math.max(0, Math.min(...rects.map((r) => r.left)) - margin)
			const top = Math.min(...rects.map((r) => r.top)) - margin
			const right = Math.min(
				document.documentElement.scrollWidth,
				Math.max(...rects.map((r) => r.right)) + margin
			)
			const bottom = Math.max(...rects.map((r) => r.bottom)) + margin

			return {
				x: left + scrollX,
				y: Math.max(0, top + scrollY),
				width: right - left,
				height: bottom - top,
			}
		})

		await page.screenshot({ path: file, clip, fullPage: true })
	})
}
