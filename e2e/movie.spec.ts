import { expect, test } from "@playwright/test"
import { lineEdges } from "./layout"
import { section } from "./section"
import { longCharacter } from "./seed"

test("the release date links to the year page", async ({ page }) => {
	await page.goto("/movie/the-dark-knight-2")

	const releaseDate = page.getByLabel("Release date")

	await expect(releaseDate).toHaveText("2008-07-16")
	await releaseDate.getByRole("link").click()

	await expect(page).toHaveURL(/\/year\/2008$/)
	await expect(page.getByRole("heading", { name: "2008" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toBeVisible()
})

test("a page below 1 on the year page shows the first page", async ({
	page,
}) => {
	await page.goto("/year/2008?page=0")

	await expect(page.getByRole("heading", { name: "2008" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toBeVisible()
})

test("the Series links to the Series page", async ({ page }) => {
	await page.goto("/movie/the-dark-knight-2")

	const series = page.getByLabel("Series")

	await expect(series).toHaveText("The Dark Knight Trilogy #2")
	await series.getByRole("link").click()

	await expect(
		page.getByRole("heading", { name: "The Dark Knight Trilogy" })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Batman Begins", exact: true })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toBeVisible()
})

test("a genre links to the genre page", async ({ page }) => {
	await page.goto("/movie/batman-begins-1")
	await page.getByRole("link", { name: "Crime", exact: true }).click()

	await expect(page.getByRole("heading", { name: "Crime" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Kingsman: The Secret Service" })
	).toBeVisible()
	await expect(
		page.getByRole("link", { name: "Batman Begins", exact: true })
	).toBeVisible()
})

test("a language links to the language page", async ({ page }) => {
	await page.goto("/movie/amelie-9")

	const language = page.locator("#languages").getByRole("link").first()
	const name = (await language.textContent())?.trim() ?? ""

	expect(name).toBe("French")
	await page.getByRole("link", { name, exact: true }).click()

	// The language page is titled with the language's own name
	await expect(page.getByRole("heading", { name: "Français" })).toBeVisible()
	await expect(page.getByRole("link", { name: "Amélie" })).toBeVisible()
	await expect(page.getByRole("link", { name: "Inception" })).toBeVisible()
	await expect(page.getByRole("link", { name: "Parasite" })).toHaveCount(0)
})

test("a re-rated movie shows the latest Rating", async ({ page }) => {
	// Rated 10, then 9. User 2's Rating of 6 is someone else's.
	await page.goto("/movie/the-dark-knight-2")

	const rating = page.getByLabel("My rating")

	await expect(rating).toHaveText("9")
	// biome-ignore lint/plugin/no-markup-locator: the <time> title attribute is what the test checks
	await expect(rating.locator("time")).toHaveAttribute(
		"title",
		"2021-12-30 23:40 (Thursday)"
	)
})

test("a re-rated movie is listed only under its latest Rating", async ({
	page,
}) => {
	await page.goto("/rating/10")
	await expect(page.getByRole("link", { name: "Spirited Away" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toHaveCount(0)

	await page.goto("/rating/9")
	await expect(
		page.getByRole("link", { name: "The Dark Knight", exact: true })
	).toHaveCount(1)
})

test("the Rating links to movies with the same Rating", async ({ page }) => {
	await page.goto("/movie/inception-3")

	const rating = page.getByLabel("My rating")

	await expect(rating).toHaveText("9")
	await rating.getByRole("link").click()

	await expect(
		page.getByRole("heading", { name: "Movies rated 9" })
	).toBeVisible()

	for (const title of ["Inception", "Interstellar", "Parasite"]) {
		await expect(page.getByRole("link", { name: title })).toBeVisible()
	}

	await expect(page.getByRole("link", { name: "Amélie" })).toHaveCount(0)
})

test("a movie with no tagline shows none", async ({ page }) => {
	const response = await page.goto("/movie/spirited-away-10")

	expect(response?.status()).toBe(200)
	await expect(
		page.getByRole("heading", { name: "Spirited Away", level: 1 })
	).toBeVisible()
	await expect(page.getByLabel("Tagline")).toHaveCount(0)
})

test("a movie with no overview shows none", async ({ page }) => {
	const response = await page.goto("/movie/jurassic-park-6")

	expect(response?.status()).toBe(200)
	await expect(
		page.getByText("An adventure 65 million years in the making.")
	).toBeVisible()
	// biome-ignore lint/plugin/no-markup-locator: the overview is an unlabelled <p>
	await expect(page.locator(".movie__overview")).toHaveCount(0)
})

test("a movie with a tagline and an overview shows both", async ({ page }) => {
	await page.goto("/movie/parasite-11")

	// biome-ignore lint/plugin/no-markup-locator: the overview is an unlabelled <p>
	await expect(page.locator(".movie__overview")).toContainText(
		"Ki-taek's family"
	)
	await expect(page.getByLabel("Tagline")).toHaveText(
		"Act like you own the place."
	)
})

test("each metadata row is labelled by its detail", async ({ page }) => {
	await page.goto("/movie/parasite-11")

	await expect(page.getByLabel("Original title")).toHaveText("기생충")
	await expect(page.getByLabel("Release date")).toHaveText("2019-05-30")
	await expect(page.getByLabel("Runtime")).toHaveText("2h 13m")
	await expect(page.getByLabel("IMDb")).toHaveText("tt6751668")
})

test.describe("a long character", () => {
	test("wraps beside a name on one line on wide screens", async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 720 })
		await page.goto("/movie/spirited-away-10")

		const cast = section(page, "Cast")
		const name = cast.getByRole("link", { name: "Bob Bergen" })
		const character = cast.getByText(longCharacter)
		const castBox = await cast.boundingBox()

		const nameLines = await lineEdges(name)
		const characterLines = await lineEdges(character)

		expect(nameLines).toHaveLength(1)
		expect(characterLines.length).toBeGreaterThan(1)

		for (const line of characterLines) {
			expect(line.right).toBeLessThanOrEqual(
				(castBox?.x ?? 0) + (castBox?.width ?? 0)
			)
		}
	})

	test("lines up under the name on narrow screens", async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 800 })
		await page.goto("/movie/spirited-away-10")

		const cast = section(page, "Cast")
		const [name] = await lineEdges(
			cast.getByRole("link", { name: "Bob Bergen" })
		)
		const lines = await lineEdges(cast.getByText(longCharacter))

		expect(lines.length).toBeGreaterThan(1)

		for (const line of lines) {
			expect(line.left).toBeCloseTo(name.left, 0)
		}
	})
})

test("a movie's awards show in one section, a group per ceremony", async ({
	page,
}) => {
	await page.goto("/movie/dune-5")

	await expect(
		page.getByRole("heading", { name: /^Awards/, level: 2 })
	).toHaveText("Awards (3 nominations / 2 wins)")

	const awards = section(page, /^Awards/)

	await expect(awards.getByRole("heading", { level: 3 })).toHaveText([
		/^Academy Awards 2021\s*\(2 nominations \/ 1 win\)$/,
		/^BAFTA 2022\s*\(1 nomination \/ 1 win\)$/,
	])

	const academyAwards = section(page, "Academy Awards 2021")

	await expect(academyAwards.getByRole("listitem")).toHaveText([
		/^Music \(Original Score\)\s*Won\s*Hans Zimmer/,
		/^Best Picture\s*Nominated/,
	])
	await expect(
		academyAwards.getByRole("link", { name: "Academy Awards 2021" })
	).toHaveAttribute("href", "/awards/year/2021?type=academy-award")
	await expect(
		section(page, "BAFTA 2022").getByRole("link", { name: "1 win" })
	).toHaveAttribute("href", "/awards/1?type=bafta")
})

test("a movie's Guldbagge Awards link to the ceremony's year", async ({
	page,
}) => {
	await page.goto("/movie/amelie-9")

	const guldbagge = section(page, "Guldbagge Awards 2002")

	await expect(guldbagge.getByRole("listitem")).toHaveText([
		/^Best Foreign Film\s*Won\s*$/,
	])

	await guldbagge.getByRole("link", { name: "Guldbagge Awards 2002" }).click()

	await expect(page).toHaveURL("/awards/year/2002?type=guldbagge")
	await expect(section(page, "Amélie").getByRole("listitem")).toHaveText([
		/^Best Foreign Film\s*Won\s*$/,
	])
})

test("a movie's Cannes awards come after the other ceremonies", async ({
	page,
}) => {
	await page.goto("/movie/parasite-11")

	await expect(
		section(page, /^Awards/).getByRole("heading", { level: 3 })
	).toHaveText([
		/^Academy Awards 2019\s*\(2 nominations \/ 2 wins\)$/,
		/^Cannes Film Festival 2019\s*\(1 nomination \/ 1 win\)$/,
	])
	await expect(
		section(page, "Cannes Film Festival 2019").getByRole("listitem")
	).toHaveText([/^Palme d'Or\s*Won\s*$/])
})

test("a movie's Golden Bear links to the festival's year", async ({ page }) => {
	await page.goto("/movie/spirited-away-10")

	const berlin = section(page, "Berlin Film Festival 2002")

	await expect(berlin.getByRole("listitem")).toHaveText([
		/^Golden Bear\s*Won\s*$/,
	])

	await berlin.getByRole("link", { name: "Berlin Film Festival 2002" }).click()

	await expect(page).toHaveURL("/awards/year/2002?type=berlin")
	await expect(section(page, "Spirited Away").getByRole("listitem")).toHaveText(
		[/^Golden Bear\s*Won\s*$/]
	)
})

test("an awards year page names its ceremony", async ({ page }) => {
	for (const sort of ["Movie", "Category"]) {
		await page.goto(`/awards/year/2002?type=berlin&sort=${sort}`)

		await expect(page).toHaveTitle("Berlin Film Festival 2002")
		await expect(
			page.getByRole("heading", { level: 1, name: "Berlin Film Festival 2002" })
		).toBeVisible()
		await expect(page.getByText("No awards in 2002")).toHaveCount(0)
	}
})

test("an awards year page without awards says so", async ({ page }) => {
	for (const sort of ["Movie", "Category"]) {
		// The seed has no Berlin awards for 1970, the year the festival was
		// called off before its awards
		await page.goto(`/awards/year/1970?type=berlin&sort=${sort}`)

		await expect(page).toHaveTitle("Berlin Film Festival 1970")
		await expect(page.getByText("No awards in 1970")).toBeVisible()
	}
})

test("a movie's Golden Globe for a song shows the song", async ({ page }) => {
	await page.goto("/movie/the-lion-king-12")

	const globes = section(page, "Golden Globes 1995")

	await expect(globes.getByRole("listitem")).toHaveText([
		/^Best Original Song\s*Won\s*\(Can You Feel the Love Tonight\)\s*$/,
	])

	await globes.getByRole("link", { name: "Golden Globes 1995" }).click()

	await expect(page).toHaveURL("/awards/year/1995?type=golden-globe")
	await expect(section(page, "The Lion King").getByRole("listitem")).toHaveText(
		[/^Best Original Song\s*Won\s*Can You Feel the Love Tonight\s*$/]
	)
})

test("an awards year page sorted by category marks movie-level winners", async ({
	page,
}) => {
	await page.goto("/awards/year/2019?type=academy-award&sort=Category")

	await expect(section(page, "Best Picture").getByRole("listitem")).toHaveText([
		/^Parasite\s*Won\s*$/,
	])

	await page.goto("/awards/year/2021?type=academy-award&sort=Category")

	await expect(section(page, "Best Picture").getByRole("listitem")).toHaveText([
		/^Dune\s*Nominated\s*$/,
	])
})
