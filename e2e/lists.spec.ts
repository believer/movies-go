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

test("a movie shows its rank on ranked lists only", async ({ page }) => {
	await page.goto("/movie/inception-3")

	await expect(section(page, "Lists").getByRole("listitem")).toHaveText([
		/^Best of the Century\s*#1$/,
		/^Movies to See\s*$/,
	])
})
