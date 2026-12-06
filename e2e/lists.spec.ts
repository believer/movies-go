import { expect, test } from "@playwright/test"
import { section } from "./section"

const movieLinks = /^(Inception|Jurassic Park|Spirited Away|The Dark Knight)$/

test("an unranked list sorts its movies by year", async ({ page }) => {
	await page.goto("/list/movies-to-see-2?sort=Year")

	await expect(
		page.getByRole("heading", { name: "Movies to See" })
	).toBeVisible()
	await expect(page.getByLabel("Sort").getByRole("option")).toHaveText([
		"Seen",
		"Year",
	])
	await expect(
		page.getByRole("listitem").getByRole("link", { name: movieLinks })
	).toHaveText(["Jurassic Park", "Spirited Away", "Inception"])
})

test("a ranked list sorts its movies by rank", async ({ page }) => {
	await page.goto("/list/best-of-the-century-1?sort=Rank")

	await expect(
		page.getByRole("heading", { name: "Best of the Century" })
	).toBeVisible()
	await expect(page.getByLabel("Sort").getByRole("option")).toHaveText([
		"Seen",
		"Rank",
	])
	await expect(
		page.getByRole("listitem").getByRole("link", { name: movieLinks })
	).toHaveText(["Inception", "Spirited Away", "The Dark Knight"])
})

test("the lists show their counts under their percentages, lined up on the right", async ({
	page,
}) => {
	await page.goto("/list")

	const rows = page.getByRole("listitem")

	await expect(rows).toHaveText([
		/^Best of the Century\s*100%\s*Seed Magazine\s*3\/3$/,
		/^Movies to See\s*100%\s*Seed Books\s*3\/3$/,
		/^Seed Favorites\s*91%\s*Seed Weekly\s*10\/11$/,
	])

	// Where each row draws its percentage and its count
	const boxes = await rows.evaluateAll((items) =>
		items.map((item) => {
			const box = (pattern: RegExp) => {
				const walker = document.createTreeWalker(item, NodeFilter.SHOW_TEXT)

				for (let node = walker.nextNode(); node; node = walker.nextNode()) {
					const text = node.textContent ?? ""
					const match = pattern.exec(text)

					if (match) {
						const range = document.createRange()
						range.setStart(node, match.index)
						range.setEnd(node, match.index + match[0].length)

						const { right, top, bottom } = range.getBoundingClientRect()

						return {
							right: Math.round(right),
							top: Math.round(top),
							bottom: Math.round(bottom),
						}
					}
				}

				throw new Error(`No ${pattern} in ${item.textContent}`)
			}

			return { percent: box(/\d+%/), count: box(/\d+\/\d+/) }
		})
	)

	for (const { percent, count } of boxes) {
		expect(count.top).toBeGreaterThanOrEqual(percent.bottom)
	}

	const rights = boxes.flatMap(({ percent, count }) => [
		percent.right,
		count.right,
	])

	expect(new Set(rights).size).toBe(1)
})

test("a movie shows its rank on ranked lists only", async ({ page }) => {
	await page.goto("/movie/inception-3")

	await expect(section(page, "Lists").getByRole("listitem")).toHaveText([
		/^Best of the Century\s*#1$/,
		/^Movies to See\s*$/,
	])
})
