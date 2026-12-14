import { randomUUID } from "node:crypto"
import { baseURL } from "./env"
import { acceptDialogs, createMovie, expect, mintToken, test } from "./fixtures"

/* Series are shared by every user, so tests that write make series and
 * movies of their own */

test.beforeEach(async ({ context }) => {
	// User 1's role is admin in the seed
	await context.addCookies([
		{ name: "token", value: mintToken(1), url: baseURL },
	])
})

test("a search finds a series to manage", async ({ page }) => {
	await page.goto("/admin")
	await page.getByLabel("Find a series").fill("knight")
	await page.getByRole("button", { name: "Find series" }).click()

	await page
		.locator("#admin-series-search-results")
		.getByRole("link", { name: "The Dark Knight Trilogy" })
		.click()

	await expect(page).toHaveURL("/admin/series/1")

	const movies = page.locator("#admin-series ol").last()

	await expect(movies.getByRole("link")).toHaveText([
		"Batman Begins",
		"The Dark Knight",
	])
	await expect(page.getByLabel("Number of The Dark Knight")).toHaveValue("2")
	// It has movies, so it can't be deleted
	await expect(page.getByRole("button", { name: "Delete series" })).toHaveCount(
		0
	)
})

test("an admin creates a series under a new parent, fills it and deletes it", async ({
	page,
}) => {
	acceptDialogs(page)

	const name = `E2E series ${randomUUID()}`
	const parent = `E2E parent ${randomUUID()}`
	const movie = await createMovie()

	await page.goto("/admin")
	await page.getByLabel("New series").fill(name)
	await page.getByLabel("Parent series").fill(parent)
	await page.getByRole("button", { name: "Create series" }).click()

	await expect(page).toHaveURL(/\/admin\/series\/\d+$/)
	const adminURL = page.url()
	await expect(page.getByRole("heading", { level: 1 })).toHaveText(name)
	await expect(page.getByRole("link", { name: parent })).toBeVisible()

	await page.getByLabel("Name", { exact: true }).fill(`${name} renamed`)
	await page.getByRole("button", { name: "Rename" }).click()
	await expect(page.getByRole("heading", { level: 1 })).toHaveText(
		`${name} renamed`
	)
	await expect(page).toHaveURL(adminURL)

	// A series can't be its own parent
	await page.getByLabel("Add a parent").fill(`${name} renamed`)
	await page.getByRole("button", { name: "Add parent" }).click()
	// The error describes the field it's about
	await expect(page.getByLabel("Add a parent")).toHaveAccessibleDescription(
		`A name no series has creates that series too. ${name} renamed is this series or one of its child series`
	)

	await page.getByLabel("Find movies to add").fill(movie.title)
	await page.getByRole("button", { name: "Find movies" }).click()
	await page.getByLabel(`Number of ${movie.title}`).fill("1.5")
	await page.getByRole("button", { name: "Add movies" }).click()

	// The search results show the movie too, until the series' movies
	// replace them
	await expect(page.locator("#admin-series-movie-results")).toBeEmpty()
	await expect(page.getByRole("link", { name: movie.title })).toBeVisible()
	await expect(page.getByLabel(`Number of ${movie.title}`)).toHaveValue("1.5")

	// The field holds the new number before the request, so wait for the
	// answer to be swapped in
	const swapped = page.evaluate(
		() =>
			new Promise((resolve) =>
				document.addEventListener("htmx:after:swap", resolve, { once: true })
			)
	)
	await page.getByLabel(`Number of ${movie.title}`).fill("2")
	await page.getByRole("button", { name: "Save" }).click()
	await swapped
	await expect(page.getByLabel(`Number of ${movie.title}`)).toHaveValue("2")
	// The section is morphed, not replaced, so focus stays where it was
	await expect(page.getByRole("button", { name: "Save" })).toBeFocused()

	// The public series page lists it under its new number
	await page.getByRole("link", { name: "Series page" }).click()
	await expect(page).toHaveURL(/\/series\/e2e-series-.+-renamed-\d+$/)
	await expect(page.getByRole("link", { name: movie.title })).toBeVisible()
	await page.goto(adminURL)

	await page
		.getByRole("listitem")
		.filter({ hasText: movie.title })
		.getByRole("button", { name: "Remove" })
		.click()
	await expect(page.getByText("No movies in this series")).toBeVisible()
	await expect(page.getByRole("button", { name: "Delete series" })).toHaveCount(
		0
	)

	await page
		.getByRole("listitem")
		.filter({ hasText: parent })
		.getByRole("button", { name: "Remove" })
		.click()
	await expect(page.getByRole("link", { name: parent })).toHaveCount(0)

	await page.getByRole("button", { name: "Delete series" }).click()
	await expect(page).toHaveURL("/admin")

	await page.getByLabel("Find a series").fill(name)
	await page.getByRole("button", { name: "Find series" }).click()
	await expect(page.getByText("No series found")).toBeVisible()
})

test("an admin adds the movies a search finds in one go, and the search leaves them out after", async ({
	page,
}) => {
	const name = `E2E series ${randomUUID()}`
	const franchise = `E2E franchise ${randomUUID()}`
	const first = await createMovie(`${franchise}: First`)
	const second = await createMovie(`${franchise}: Second`)
	const third = await createMovie(`${franchise}: Third`)

	await page.goto("/admin")
	await page.getByLabel("New series").fill(name)
	await page.getByRole("button", { name: "Create series" }).click()
	await expect(page.getByRole("heading", { level: 1 })).toHaveText(name)

	const results = page.locator("#admin-series-movie-results")

	await page.getByLabel("Find movies to add").fill(franchise)
	await page.getByRole("button", { name: "Find movies" }).click()
	await expect(results.getByRole("link")).toHaveCount(3)

	// The third is left blank, so it isn't added
	await page.getByLabel(`Number of ${first.title}`).fill("1")
	await page.getByLabel(`Number of ${second.title}`).fill("2")
	await page.getByRole("button", { name: "Add movies" }).click()

	await expect(results).toBeEmpty()
	await expect(
		page.locator("#admin-series ol").last().getByRole("link")
	).toHaveText([first.title, second.title])

	// The same search now finds only the movie not in the series
	await page.getByLabel("Find movies to add").fill(franchise)
	await page.getByRole("button", { name: "Find movies" }).click()
	await expect(results.getByRole("link")).toHaveText([third.title])
})
