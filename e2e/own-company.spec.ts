import { expect, test } from "@playwright/test"
import { section } from "./section"

test("a person page lists their own companies", async ({ page }) => {
	await page.goto("/person/steven-spielberg-10")

	// User 1 watched Jurassic Park, Amblin's one movie in the seed
	await expect(section(page, "Own companies").getByRole("listitem")).toHaveText(
		[/^Amblin Entertainment\s*1 of 1 seen\s*Founder$/]
	)

	await section(page, "Own companies")
		.getByRole("link", { name: "Amblin Entertainment" })
		.click()

	await expect(
		page.getByRole("heading", { name: "Amblin Entertainment", level: 1 })
	).toBeVisible()
})

test("a person page without own companies has no such section", async ({
	page,
}) => {
	await page.goto("/person/hans-zimmer-5")

	await expect(
		page.getByRole("heading", { name: "Hans Zimmer", level: 1 })
	).toBeVisible()
	await expect(section(page, "Own companies")).toHaveCount(0)
})

test("a production company page names its founders", async ({ page }) => {
	await page.goto("/production-company/amblin-entertainment-4")

	await expect(
		page.getByText("Founded by Kathleen Kennedy and Steven Spielberg")
	).toBeVisible()

	await page.getByRole("link", { name: "Kathleen Kennedy" }).click()

	await expect(
		page.getByRole("heading", { name: "Kathleen Kennedy", level: 1 })
	).toBeVisible()
})

test("a production company page without founders names none", async ({
	page,
}) => {
	await page.goto("/production-company/syncopy-3")

	await expect(page.getByRole("link", { name: "Inception" })).toBeVisible()
	await expect(page.getByText(/Founded by|Owned by/)).toHaveCount(0)
})

test("the cast marks an actor in a movie of their own company", async ({
	page,
}) => {
	await page.goto("/movie/inception-3")

	await expect(
		section(page, "Cast", true)
			.getByRole("listitem")
			.filter({ hasText: "Leonardo DiCaprio" })
	).toHaveText(/^Leonardo DiCaprio\s*Own company\s*Cobb$/)
})

test("the cast marks no one whose company didn't produce the movie", async ({
	page,
}) => {
	await page.goto("/movie/the-dark-knight-2")

	await expect(
		section(page, "Cast", true)
			.getByRole("listitem")
			.filter({ hasText: "Christian Bale" })
	).toBeVisible()
	await expect(
		section(page, "Cast", true).getByText("Own company")
	).toHaveCount(0)
})

test("stats rank actors by their own productions", async ({ page }) => {
	await page.goto("/stats")

	await expect(
		section(page, "Own productions", true).getByRole("listitem")
	).toHaveText([/^Leonardo DiCaprio\s*1$/])
})
