import { expect, test } from "./fixtures"
import { inception } from "./seed"

// Each test brings in its own made-up movie from the TMDB stub's fixtures,
// so parallel runs never write the same movie

test("logging a Watch of a new movie brings it in from TMDB", async ({
	page,
	user: _,
}) => {
	await page.goto("/movie/new")
	await page.getByLabel("IMDb ID or TMDB ID").fill("tt9000001")
	await page.getByLabel("Rating").fill("8")
	await page.getByRole("button", { name: "Add", exact: true }).click()

	await expect(
		page.getByRole("heading", { name: "The Stub Lighthouse", level: 1 })
	).toBeVisible()
	await expect(page.getByLabel("Release date")).toHaveText("1961-03-14")
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("8")
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
	await expect(
		page.getByRole("link", { name: "Documentary", exact: true })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Greta Lindqvist" })
	).toBeVisible()
	await expect(page.getByRole("link", { name: "Bo Fixtur" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Stub Pictures", exact: true })
	).toBeVisible()
	// Sweden isn't in the seed, so intake adds it
	await expect(page.getByRole("link", { name: "Sweden" })).toBeVisible()

	// Watch providers come from TMDB too, and this user has picked none
	await expect(page.getByText("Select your providers in")).toBeVisible()
	await page.getByText("Other providers").click()
	await expect(page.getByText("Stubflix")).toBeVisible()
})

test("a movie found with TMDB search is brought in by its TMDB ID", async ({
	page,
	user: _,
}) => {
	await page.goto("/movie/new")
	await page.getByLabel("Search").pressSequentially("fixture garden")
	await page.getByRole("button", { name: "The Fixture Garden (1962)" }).click()

	await expect(page.getByLabel("IMDb ID or TMDB ID")).toHaveValue("9000002")

	await page.getByLabel("Rating").fill("6")
	await page.getByRole("button", { name: "Add", exact: true }).click()

	await expect(
		page.getByRole("heading", { name: "The Fixture Garden", level: 1 })
	).toBeVisible()
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("6")
	await expect(page.getByRole("link", { name: "Sigrid Holm" })).toBeVisible()
})

test("pasting the ID of a movie in the library offers to log a new Watch", async ({
	page,
	user: _,
}) => {
	await page.goto("/movie/new")
	await page.getByLabel("IMDb ID or TMDB ID").fill(inception.imdbId)

	const addWatch = page.getByRole("button", { name: "add a new watch" })
	await expect(addWatch).toBeVisible()
	await expect(page.getByText(/exists in your library/)).toContainText(
		"Inception"
	)

	await addWatch.click()

	await expect(page).toHaveURL(`/movie/${inception.id}`)
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
})

test("picking the search result of a movie in the library offers to log a new Watch", async ({
	page,
	user: _,
}) => {
	await page.goto("/movie/new")
	await page.getByLabel("Search").pressSequentially("inception")
	await page.getByRole("button", { name: "Inception (2010)" }).click()

	await expect(page.getByLabel("IMDb ID or TMDB ID")).toHaveValue("27205")
	await expect(
		page.getByRole("button", { name: "add a new watch" })
	).toBeVisible()
	await expect(page.getByText(/exists in your library/)).toContainText(
		"Inception"
	)
})

test("Now playing doesn't offer to log a Watch of a movie in the library", async ({
	page,
	user: _,
}) => {
	await page.goto("/now-playing/manage")
	await page.getByLabel("IMDb ID or TMDB ID").fill(inception.imdbId)
	await page.waitForLoadState("networkidle")

	await expect(page.getByText(/exists in your library/)).toHaveCount(0)
	await expect(
		page.getByRole("button", { name: "add a new watch" })
	).toHaveCount(0)
})

test("a movie TMDB doesn't know isn't added", async ({ page, user: _ }) => {
	await page.goto("/movie/new")
	await page.getByLabel("IMDb ID or TMDB ID").fill("tt9999999")
	await page.getByLabel("Rating").fill("5")
	await page.getByRole("button", { name: "Add", exact: true }).click()

	await expect(page.getByText("We couldn't find that movie")).toBeVisible()
	await expect(page).toHaveURL(/\/movie\/new$/)
})
