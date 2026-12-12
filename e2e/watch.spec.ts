import { acceptDialogs, expect, test } from "./fixtures"
import { batmanBegins, interstellar } from "./seed"

test("a user logs a Watch of a movie in the diary", async ({
	page,
	user: _,
}) => {
	await page.goto(batmanBegins.path)
	await expect(page.getByText("No watches")).toBeVisible()
	await page.getByRole("link", { name: "Add watch" }).click()

	await expect(page.getByText("Batman Begins", { exact: true })).toBeVisible()
	await expect(page.getByLabel("IMDb ID")).toHaveValue(batmanBegins.imdbId)

	await page.getByLabel("Rating").fill("7")
	await page.getByText("Additional fields").click()
	await page.getByLabel("Watched at").fill("2018-06-01T20:00")
	await page.getByRole("button", { name: "Add" }).click()

	await expect(
		page.getByRole("heading", { name: "Batman Begins", level: 1 })
	).toBeVisible()
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
	await expect(page.getByText("June 01, 2018")).toBeVisible()
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("7")

	// The Watch leads the user's own feed
	await page.goto("/")
	// biome-ignore lint/plugin/no-markup-locator: a feed card is an unlabelled <li>
	const firstCard = page.locator(".feed-list__card").first()
	await expect(firstCard.getByRole("heading")).toHaveText("Batman Begins")
	// biome-ignore lint/plugin/no-markup-locator: a feed card is an unlabelled <li>
	await expect(page.locator(".feed-list__card")).toHaveCount(1)
})

test("a user adds and deletes a rewatch", async ({ page, user: _ }) => {
	acceptDialogs(page)

	await page.goto(
		`/movie/new?imdbId=${interstellar.imdbId}&id=${interstellar.id}`
	)
	await page.getByLabel("Rating").fill("8")
	await page.getByText("Additional fields").click()
	await page.getByLabel("Watched at").fill("2017-02-03T19:00")
	await page.getByRole("button", { name: "Add" }).click()

	const watched = page.getByRole("heading", { name: /^Watched/ })

	await expect(watched).toHaveText("Watched (1)")
	await page.getByRole("link", { name: "Add new watch" }).click()
	await expect(watched).toHaveText("Watched (2)")

	// The rewatch is logged now, so delete the 2017 Watch and check it's gone
	const first = page
		.getByRole("listitem")
		.filter({ hasText: "February 03, 2017" })
	await first.getByRole("button", { name: "Delete" }).click()

	await expect(watched).toHaveText("Watched (1)")
	await expect(page.getByText("February 03, 2017")).toHaveCount(0)
})

test("the Series field names the series picked until it's cleared", async ({
	page,
	user: _,
}) => {
	await page.goto("/movie/new")
	await page.getByText("Additional fields").click()

	const series = page.getByLabel("Series", { exact: true })
	const name = page.locator("#series_name")

	// The series' names come from a list that loads after the page
	await expect(page.locator('#series_list option[value="1"]')).toBeAttached()
	// Without a name it isn't displayed, so it adds no gap under the field.
	// toBeHidden can't tell: an empty div is hidden to it either way.
	await expect(name).toHaveCSS("display", "none")

	await series.fill("1")
	await series.blur()
	await expect(name).toBeVisible()
	await expect(name).toHaveText("The Dark Knight Trilogy")

	// A name no series has makes a new series, so there's no name to show
	await series.fill("A new series")
	await series.blur()
	await expect(name).toHaveCSS("display", "none")

	await series.fill("1")
	await series.blur()
	await expect(name).toBeVisible()

	await series.fill("")
	await series.blur()
	await expect(name).toHaveCSS("display", "none")
})
