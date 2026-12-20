import { baseURL } from "./env"
import { acceptDialogs, expect, logWatch, mintToken, test } from "./fixtures"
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
	await page.getByRole("button", { name: "Add", exact: true }).click()

	await expect(
		page.getByRole("heading", { name: "Batman Begins", level: 1 })
	).toBeVisible()
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
	await expect(page.getByText("June 1, 2018")).toBeVisible()
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("7")

	// The Watch leads the user's own feed
	await page.goto("/")
	// biome-ignore lint/plugin/no-markup-locator: a feed card is an unlabelled <li>
	const firstCard = page.locator(".feed-list__card").first()
	await expect(firstCard.getByRole("heading")).toHaveText("Batman Begins")
	// biome-ignore lint/plugin/no-markup-locator: a feed card is an unlabelled <li>
	await expect(page.locator(".feed-list__card")).toHaveCount(1)
})

test.describe("in New York", () => {
	test.use({ timezoneId: "America/New_York" })

	test("a user logs a Watch at the time they type", async ({
		page,
		user: _,
	}) => {
		// The first page names the browser's time zone for the form
		await page.goto(batmanBegins.path)
		await page.getByRole("link", { name: "Add watch" }).click()

		await page.getByLabel("Rating").fill("7")
		await page.getByText("Additional fields").click()
		await expect(page.getByText("Time zone is America/New_York.")).toBeVisible()
		await page.getByLabel("Watched at").fill("2018-06-01T20:00")
		await page.getByRole("button", { name: "Add", exact: true }).click()

		await expect(
			page.getByRole("heading", { name: "Batman Begins", level: 1 })
		).toBeVisible()
		await expect(page.getByTitle("2018-06-01 20:00 (Friday)")).toBeVisible()
	})
})

/* The edit form shows a Watch in the browser's time zone, Stockholm here, and
 * reads it back in the same one (#276). June is in summer time, UTC+2, and
 * January in winter time, UTC+1. */
for (const { season, loggedAt, shown } of [
	{
		season: "summer",
		loggedAt: "2018-06-01 20:00",
		shown: "2018-06-01 22:00 (Friday)",
	},
	{
		season: "winter",
		loggedAt: "2019-01-11 20:00",
		shown: "2019-01-11 21:00 (Friday)",
	},
]) {
	test(`saving a Watch unchanged keeps its time in ${season} time`, async ({
		page,
		user,
	}) => {
		await logWatch(user, interstellar, loggedAt)

		await page.goto(interstellar.path)
		await expect(page.getByTitle(shown)).toBeVisible()
		await page
			.getByRole("button", { name: /^Options for the Watch on/ })
			.click()
		await page.getByRole("link", { name: "Edit" }).click()

		await expect(page.getByLabel("Watched at")).toHaveValue(
			shown.slice(0, 16).replace(" ", "T")
		)
		await expect(page.getByText("Time zone is Europe/Stockholm.")).toBeVisible()
		await page.getByRole("button", { name: "Update watch" }).click()

		await expect(
			page.getByRole("heading", { name: "Interstellar", level: 1 })
		).toBeVisible()
		await expect(page.getByTitle(shown)).toBeVisible()
	})
}

test("a user adds and deletes a rewatch", async ({ page, user: _ }) => {
	acceptDialogs(page)

	await page.goto(
		`/movie/new?imdbId=${interstellar.imdbId}&id=${interstellar.id}`
	)
	await page.getByLabel("Rating").fill("8")
	await page.getByText("Additional fields").click()
	await page.getByLabel("Watched at").fill("2017-02-03T19:00")
	await page.getByRole("button", { name: "Add", exact: true }).click()

	const watched = page.getByRole("heading", { name: /^Watched/ })

	await expect(watched).toHaveText("Watched (1)")
	await page.getByRole("button", { name: "Add new watch" }).click()
	await expect(watched).toHaveText("Watched (2)")

	// The rewatch is logged now, so delete the 2017 Watch and check it's gone
	const first = page
		.getByRole("listitem")
		.filter({ hasText: "February 3, 2017" })
	await first.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await first.getByRole("button", { name: "Delete" }).click()

	await expect(watched).toHaveText("Watched (1)")
	await expect(page.getByText("February 3, 2017")).toHaveCount(0)
})

test("a user who isn't an admin gets no Series or Wilhelm scream fields", async ({
	page,
	user: _,
}) => {
	await page.goto("/movie/new")
	await page.getByText("Additional fields").click()

	await expect(page.getByLabel("Watched at")).toBeVisible()
	await expect(page.getByLabel("Series", { exact: true })).toHaveCount(0)
	await expect(page.getByLabel("Wilhelm scream")).toHaveCount(0)
})

test("the Series field names the series picked until it's cleared", async ({
	context,
	page,
}) => {
	// User 1's role is admin in the seed. The test only reads, so it can share
	// them with other tests
	await context.addCookies([
		{ name: "token", value: mintToken(1), url: baseURL },
	])
	await page.goto("/movie/new")
	await page.getByText("Additional fields").click()

	await expect(page.getByLabel("Wilhelm scream")).toBeVisible()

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
