import { expect, test } from "./fixtures"
import { section } from "./section"
import { interstellar } from "./seed"

test("a person page lists credits and awards", async ({ page }) => {
	await page.goto("/person/hans-zimmer-5")

	await expect(
		page.getByRole("heading", { name: "Hans Zimmer", level: 1 })
	).toBeVisible()
	await expect(page.getByText("6 credits")).toBeVisible()

	await expect(
		page.getByRole("heading", { name: /^Awards/, level: 2 })
	).toHaveText("Awards (4 nominations / 2 wins)")

	const academyAwards = section(page, "Academy Awards")

	await expect(academyAwards.getByRole("heading", { level: 3 })).toHaveText(
		"Academy Awards (3 nominations / 1 win)"
	)
	await expect(academyAwards.getByRole("heading", { level: 4 })).toHaveText([
		"Music (Original Score)",
	])
	await expect(
		academyAwards.getByRole("listitem").filter({ hasText: "Dune" })
	).toHaveText(/Won\s*2021/)
	await expect(
		academyAwards.getByRole("listitem").filter({ hasText: "Interstellar" })
	).toHaveText(/Nominated\s*2014/)

	const bafta = section(page, "BAFTA")

	await expect(
		bafta.getByRole("listitem").filter({ hasText: "Dune" })
	).toHaveText(/Won\s*2022/)
})

test("adding a watch from a person page prefills the movie ID (#437)", async ({
	page,
	user: _,
}) => {
	await page.goto("/person/hans-zimmer-5")

	const composer = section(page, "Composer")
	const row = composer.getByRole("listitem").filter({
		has: page.getByRole("link", { name: "Interstellar", exact: true }),
	})

	await row.getByRole("button", { name: "Unseen" }).click()

	const addWatch = row.getByRole("link", { name: "Add watch" })
	await expect(addWatch).toHaveAttribute(
		"href",
		`/movie/new?imdbId=${interstellar.imdbId}&id=${interstellar.id}`
	)
	await addWatch.click()

	await expect(page.getByText("Interstellar", { exact: true })).toBeVisible()
	await expect(page.getByLabel("IMDb ID or TMDB ID")).toHaveValue(
		interstellar.imdbId
	)
	await expect(page.getByLabel("IMDb ID or TMDB ID")).toHaveAttribute(
		"readonly",
		""
	)
})
