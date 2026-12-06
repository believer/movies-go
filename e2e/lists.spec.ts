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

test("the lists line up their percentages and counts", async ({ page }) => {
	await page.goto("/list")

	const rows = page.getByRole("listitem")

	await expect(rows).toHaveText([
		/^Best of the Century\s*100%\s*3\/3\s*Seed Magazine$/,
		/^Movies to See\s*100%\s*3\/3\s*Seed Books$/,
		/^Seed Favorites\s*91%\s*10\/11\s*Seed Weekly$/,
	])

	// Where each row draws its "%" and "/", which line up when the same
	// across rows
	const positions = await rows.evaluateAll((items) =>
		items.map((item) => {
			const right = (char: string) => {
				const walker = document.createTreeWalker(item, NodeFilter.SHOW_TEXT)

				for (let node = walker.nextNode(); node; node = walker.nextNode()) {
					const index = node.textContent?.indexOf(char) ?? -1

					if (index !== -1) {
						const range = document.createRange()
						range.setStart(node, index)
						range.setEnd(node, index + 1)

						return Math.round(range.getBoundingClientRect().right)
					}
				}

				return null
			}

			return { percent: right("%"), slash: right("/") }
		})
	)

	expect(new Set(positions.map((p) => p.percent)).size).toBe(1)
	expect(new Set(positions.map((p) => p.slash)).size).toBe(1)
})

test("a movie shows its rank on ranked lists only", async ({ page }) => {
	await page.goto("/movie/inception-3")

	await expect(section(page, "Lists").getByRole("listitem")).toHaveText([
		/^Best of the Century\s*#1$/,
		/^Movies to See\s*$/,
	])
})
