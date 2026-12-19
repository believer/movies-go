import path from "node:path"
import type { Page } from "@playwright/test"
import { expect, test } from "./fixtures"
import { inception } from "./seed"

const imdbCsv = `Const,Your Rating,Date Rated,Title,Title Type,Year
tt1375666,9,2020-05-01,Inception,Movie,2010
tt0816692,8,2021-06-02,Interstellar,Movie,2014
tt9999999,5,2022-07-03,Missing Movie,Movie,2022
tt0000001,7,2022-07-04,Some Show,TV Series,2020
`

const imdbFile = {
	name: "ratings.csv",
	mimeType: "text/csv",
	buffer: Buffer.from(imdbCsv),
}

const letterboxdZip = path.join(__dirname, "fixtures", "letterboxd.zip")

async function importFile(
	page: Page,
	source: "imdb" | "letterboxd",
	file: string | typeof imdbFile
) {
	await page.goto("/settings")
	await page.getByLabel("Import from").selectOption(source)
	await page.getByLabel("CSV file").setInputFiles(file)
	await page.getByRole("button", { name: "Import", exact: true }).click()
}

test("a user imports an IMDb ratings CSV, and re-importing doesn't duplicate it", async ({
	page,
	user: _,
}) => {
	await importFile(page, "imdb", imdbFile)

	await expect(
		page.getByText(
			"2 watches imported, 0 already existed, 1 not found, 1 skipped."
		)
	).toBeVisible()

	await page.goto(inception.path)
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
	await expect(page.getByText("May 1, 2020")).toBeVisible()
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("9")

	await importFile(page, "imdb", imdbFile)

	await expect(
		page.getByText(
			"0 watches imported, 2 already existed, 1 not found, 1 skipped."
		)
	).toBeVisible()

	await page.goto(inception.path)
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("9")
})

test("a user imports a Letterboxd export zip with a rewatch, rating and review", async ({
	page,
	user: _,
}) => {
	await importFile(page, "letterboxd", letterboxdZip)

	// The export's deleted/ folder holds a watch removed from the diary,
	// which isn't imported or counted
	await expect(
		page.getByText("2 watches imported, 0 already existed, 0 not found.")
	).toBeVisible()

	await page.goto(inception.path)
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (2)"
	)
	await expect(page.getByText("January 15, 2022")).toBeVisible()
	await expect(page.getByText("February 20, 2023")).toBeVisible()
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("9")
	await expect(page.getByText("Still dreaming, years later.")).toBeVisible()

	await importFile(page, "letterboxd", letterboxdZip)

	await expect(
		page.getByText("0 watches imported, 2 already existed, 0 not found.")
	).toBeVisible()
})
