import { baseURL } from "./env"
import { expect, mintToken, test } from "./fixtures"

/* Refreshing writes movies every spec reads, so these tests only look */

test.describe("as an admin", () => {
	test.beforeEach(async ({ context }) => {
		// User 1's role is admin in the seed
		await context.addCookies([
			{ name: "token", value: mintToken(1), url: baseURL },
		])
	})

	test("Settings links to the admin area", async ({ page }) => {
		await page.goto("/settings")
		await page.getByRole("link", { name: "Admin area" }).click()

		await expect(page).toHaveURL("/admin")
		await expect(
			page.getByRole("heading", { name: "Refresh a movie" })
		).toBeVisible()
	})

	test("the admin area lists stale watchlist movies", async ({ page }) => {
		await page.goto("/admin")

		const stale = page.locator("#admin-stale")

		await expect(
			stale.getByRole("heading", { name: /Stale watchlist movies/ })
		).toBeVisible()
		await expect(stale.getByRole("listitem")).toHaveCount(1)
		await expect(stale.getByRole("link", { name: "Dune" })).toBeVisible()
		await expect(
			stale.getByRole("button", { name: "Refresh all" })
		).toBeVisible()
	})

	test("a search finds movies to refresh", async ({ page }) => {
		await page.goto("/admin")
		await page.getByLabel("Title").fill("knight")
		await page.getByRole("button", { name: "Search" }).click()

		const results = page.locator("#admin-search-results")

		await expect(results.getByRole("link")).toHaveText(["The Dark Knight"])
		await expect(results.getByRole("button", { name: "Refresh" })).toBeVisible()
	})
})

test("a user who isn't an admin is turned away", async ({ page, user: _ }) => {
	const response = await page.goto("/admin")
	expect(response?.status()).toBe(401)

	await page.goto("/settings")
	await expect(page.getByRole("heading", { name: "Profile" })).toBeVisible()
	await expect(page.getByRole("link", { name: "Admin area" })).toHaveCount(0)
})
