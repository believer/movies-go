import { expect, test } from "./fixtures"
import { search } from "./search"

test("search finds movies by title", async ({ page }) => {
	await page.goto("/")

	// The Dark Knight was watched twice, so the feed lists it twice, and the
	// results once
	await search(page, "dark knig")
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toHaveCount(1)

	await search(page, "movie:batman beg")
	await expect(
		page.getByRole("link", { name: "Batman Begins", exact: true })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toHaveCount(0)
})

test("search results omit the feed's year indicators", async ({ page }) => {
	await page.goto("/")
	await search(page, "dark knig")

	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "2008", exact: true })
	).toHaveCount(0)
})

test("search finds movies by their latest Rating", async ({ page }) => {
	await page.goto("/")

	// The Dark Knight was rated 10, then 9
	await search(page, "rating:10")
	await expect(page.getByRole("link", { name: "Spirited Away" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toHaveCount(0)

	await search(page, "rating:9")
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toHaveCount(1)
})

test("search with an invalid Rating shows no movies", async ({ page }) => {
	await page.goto("/")

	await search(page, "rating:")
	await expect(page.getByText("No movies found")).toBeVisible()

	await search(page, "rating:abc")
	await expect(page.getByText("No movies found")).toBeVisible()
})

const people = [
	{ query: "cast:paul", name: "Paul Rudd" },
	{ query: "director:steven", name: "Steven Spielberg" },
	{ query: "producer:maTT", name: "Matthew Vaughn" },
	{ query: "composer:HaNs", name: "Hans Zimmer" },
]

for (const { query, name } of people) {
	test(`search "${query}" finds ${name}`, async ({ page }) => {
		await page.goto("/")
		await search(page, query)
		await page.getByRole("link", { name, exact: true }).click()

		await expect(page.getByRole("heading", { name, exact: true })).toBeVisible()
	})
}

test("plain search finds movies and people together", async ({ page }) => {
	await page.goto("/")
	await search(page, "ste")

	await expect(
		page.getByRole("heading", { name: "Movies (1)", level: 2 })
	).toBeVisible()
	await expect(
		page.getByRole("heading", { name: "People (1)", level: 2 })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Interstellar", exact: true })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Steven Spielberg", exact: true })
	).toBeVisible()
})

test("a filter uses the same result layout as a plain search", async ({
	page,
}) => {
	await page.goto("/")
	await search(page, "cast:paul")

	await expect(
		page.getByRole("heading", { name: "People (1)", level: 2 })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Paul Rudd", exact: true })
	).toBeVisible()

	await search(page, "movie:batman beg")

	await expect(
		page.getByRole("heading", { name: "Movies (1)", level: 2 })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Batman Begins", exact: true })
	).toBeVisible()
})

test("plain search finds a person without a prefix", async ({ page }) => {
	await page.goto("/")
	await search(page, "spielberg")
	await page
		.getByRole("link", { name: "Steven Spielberg", exact: true })
		.click()

	await expect(
		page.getByRole("heading", { name: "Steven Spielberg", exact: true })
	).toBeVisible()
})

test("a colon in a title is part of the plain search", async ({ page }) => {
	await page.goto("/")
	await search(page, "Kingsman: The Secret Service")

	await expect(
		page.getByRole("link", {
			name: "Kingsman: The Secret Service",
			exact: true,
		})
	).toBeVisible()
})

test("signed out search with no matches says so", async ({ page }) => {
	await page.goto("/")
	await search(page, "xyzzy")

	await expect(page.getByText("No results found")).toBeVisible()
	await expect(page.getByText("No movies seen")).toHaveCount(0)
})

test("signed in search offers to add a movie from TMDB", async ({
	page,
	user: _,
}) => {
	await page.goto("/")
	await search(page, "xyzzy")

	await expect(
		page.getByRole("heading", { name: "Add from TMDB" })
	).toBeVisible()

	await page.getByRole("link", { name: "The Fixture Garden (1962)" }).click()

	await expect(page).toHaveURL(/\/movie\/new\?imdbId=9000002$/)
	await expect(page.getByLabel("IMDb ID or TMDB ID")).toHaveValue("9000002")
})
