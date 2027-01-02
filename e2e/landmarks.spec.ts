import type { Page } from "@playwright/test"
import { expect, logWatch, test } from "./fixtures"
import { duplicateIds } from "./ids"
import { section } from "./section"
import { interstellar } from "./seed"

/* An element visually hidden takes a single pixel */
async function width(page: Page, name: string) {
	const box = await page.getByRole("heading", { name, level: 1 }).boundingBox()

	return box?.width ?? 0
}

for (const { path, heading } of [
	{ path: "/", heading: "Movies" },
	{ path: "/stats", heading: "Stats" },
	{ path: "/login", heading: "Log in" },
	{ path: "/signup", heading: "Sign up" },
	{ path: "/movie/parasite-11", heading: "Parasite" },
]) {
	test(`${path} has one main landmark, one h1, and unique ids`, async ({
		page,
	}) => {
		await page.goto(path)
		await expect(page.locator('[hx-trigger="load"]')).toHaveCount(0)

		await expect(page.getByRole("main")).toHaveCount(1)
		await expect(
			page.getByRole("main").getByRole("heading", { level: 1 })
		).toHaveText(heading)
		await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1)
		expect(await duplicateIds(page)).toEqual([])
	})
}

test("a logged-in user's pages have one main landmark, one h1, and unique ids", async ({
	page,
	user,
}) => {
	await logWatch(user, interstellar, "2018-06-01 20:00")

	await page.goto(interstellar.path)
	await page.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await page.getByRole("link", { name: "Edit" }).click()
	await expect(page.getByLabel("Watched at")).toBeVisible()
	const editWatch = page.url()

	for (const { path, heading } of [
		{ path: "/stats", heading: "Stats" },
		{ path: "/settings", heading: "Settings" },
		{ path: "/movie/new", heading: "Add movie" },
		{ path: editWatch, heading: "Update watch" },
	]) {
		await page.goto(path)
		await expect(page.locator('[hx-trigger="load"]')).toHaveCount(0)

		await expect(page.getByRole("main")).toHaveCount(1)
		await expect(
			page.getByRole("main").getByRole("heading", { level: 1 })
		).toHaveText(heading)
		await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1)
		expect(await duplicateIds(page)).toEqual([])
	}
})

test("a page whose design has no title names it to screen readers only", async ({
	page,
}) => {
	await page.goto("/stats")

	expect(await width(page, "Stats")).toBeLessThanOrEqual(1)
})

test("a page's visible title shows", async ({ page }) => {
	await page.goto("/movie/parasite-11")

	expect(await width(page, "Parasite")).toBeGreaterThan(1)
})

test("the navigation is a landmark", async ({ page }) => {
	await page.goto("/")

	await expect(
		page.getByRole("navigation").getByRole("link", { name: "Stats" })
	).toBeVisible()
})

test("the skip link shows on focus and skips the navigation", async ({
	page,
}) => {
	await page.goto("/")

	const skip = page.getByRole("link", { name: "Skip to content" })

	expect((await skip.boundingBox())?.width).toBeLessThanOrEqual(1)

	await page.keyboard.press("Tab")
	await expect(skip).toBeFocused()
	expect((await skip.boundingBox())?.width).toBeGreaterThan(1)

	await page.keyboard.press("Enter")
	await expect(page).toHaveURL(/\/#main$/)
	await page.keyboard.press("Tab")
	await expect(page.getByRole("searchbox")).toBeFocused()
})

test("the feed lists Now playing as one of its items, without repeating ids", async ({
	page,
	user: _,
}) => {
	await page.goto("/now-playing/manage")

	const add = section(page, "Add a movie")

	for (const [i, imdbId] of ["tt0107290", interstellar.imdbId].entries()) {
		await add.getByLabel("IMDb ID or TMDB ID").fill(imdbId)
		await add.getByRole("spinbutton").fill("30")
		await add.getByRole("button", { name: "Add movie" }).click()
		await expect(
			page.getByRole("heading", { name: `Currently watching (${i + 1})` })
		).toBeVisible()
	}

	await page.goto("/")

	// The feed's own items, not the ones nested in Now playing
	const items = page.locator("#feed > li")

	await expect(
		items.filter({ has: page.getByRole("link", { name: "Now playing" }) })
	).toHaveCount(1)
	// A list may hold only list items
	await expect(page.locator("#feed > li").first()).toBeVisible()
	await expect(page.locator("#feed > :not(li)")).toHaveCount(0)
	expect(await duplicateIds(page)).toEqual([])
})

test("duplicateIds finds an id two elements have", async ({ page }) => {
	await page.goto("/")
	await page.evaluate(() => {
		const copy = document.createElement("div")

		copy.id = "feed"
		document.body.append(copy)
	})

	expect(await duplicateIds(page)).toEqual(["feed"])
})
