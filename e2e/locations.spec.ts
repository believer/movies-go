import { baseURL } from "./env"
import { expect, logWatch, mintToken, test } from "./fixtures"
import { section } from "./section"
import { batmanBegins, interstellar } from "./seed"

test("Watch locations and Locations stats stay private when logged out", async ({
	page,
	request,
}) => {
	// Logged out on a movie page: user 1's seeded Locations stay hidden
	await page.goto("/movie/the-dark-knight-2")
	await expect(
		section(page, /^Watched/, true).getByText("Filmstaden")
	).toHaveCount(0)
	await expect(section(page, /^Watched/, true).getByText("Home")).toHaveCount(0)

	// Logged out on /stats: Locations section is not rendered
	await page.goto("/stats")
	await expect(section(page, "Locations", true)).toHaveCount(0)

	// Direct requests to location endpoints reject anonymous requests
	for (const path of ["/location", "/location/stats", "/location/home-1"]) {
		const resp = await request.get(path)
		expect(resp.status()).toBe(401)
	}
})

test("a logged-in user sees their Watch locations, Locations stats, and detail pages", async ({
	context,
	page,
}) => {
	// Read-only test using seeded user 1
	await context.addCookies([
		{ name: "token", value: mintToken(1), url: baseURL },
	])

	await page.goto("/movie/the-dark-knight-2")
	const watched = section(page, /^Watched/, true)
	await expect(watched.getByText("Robin • Filmstaden")).toBeVisible()
	await expect(watched.getByRole("link", { name: "Filmstaden" })).toBeVisible()
	await expect(watched.getByRole("link", { name: "Home" })).toBeVisible()

	// Locations stats rank by Watch count and filter by year
	await page.goto("/stats")
	const locations = section(page, "Locations", true)
	await expect(locations.getByRole("listitem")).toHaveText([
		/^Home\s*4$/,
		/^Filmstaden\s*2$/,
	])

	// 2021 excludes user 1's approximate rewatch of The Dark Knight at Home
	await locations.getByLabel("Year for Locations").selectOption("2021")
	await expect(locations.getByRole("listitem")).toHaveText([/^Filmstaden\s*1$/])

	await locations.getByRole("link", { name: "Filmstaden" }).click()
	await expect(
		page.getByRole("heading", { name: "Filmstaden", level: 1 })
	).toBeVisible()
	await expect(page.getByRole("link", { name: "Dune" })).toBeVisible()
	await expect(
		page.getByRole("link", { name: "The Dark Knight" })
	).toBeVisible()

	// Another user's Location returns Not found
	const otherResp = await page.goto("/location/bio-rio-3")
	expect(otherResp?.status()).toBe(404)
	await expect(page.getByRole("heading", { name: "Not found" })).toBeVisible()
})

test("a user adds, picks, changes, and clears a Watch location", async ({
	page,
	user,
}) => {
	// Log a movie with a new Location
	await page.goto(
		`/movie/new?imdbId=${batmanBegins.imdbId}&id=${batmanBegins.id}`
	)
	await page.getByLabel("Rating").fill("8")
	await page.getByText("Additional fields").click()
	await page.getByLabel("Watched at").fill("2022-05-10T20:00")
	await page.getByLabel("Location").fill("Filmstaden")
	await page.getByRole("button", { name: "Add", exact: true }).click()

	await expect(
		section(page, /^Watched/, true).getByRole("link", { name: "Filmstaden" })
	).toBeVisible()

	// The previous Location is offered in the datalist when editing another Watch
	await logWatch(user, interstellar, "2022-06-15 20:00")
	await page.goto(interstellar.path)
	await page.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await page.getByRole("link", { name: "Edit" }).click()

	await expect(
		page.locator('#location_list option[value="Filmstaden"]')
	).toBeAttached()
	await page.getByLabel("Location").fill("Filmstaden")
	await page.getByRole("button", { name: "Update watch" }).click()

	await expect(
		section(page, /^Watched/, true).getByRole("link", { name: "Filmstaden" })
	).toBeVisible()

	// Stats now count both Watches at Filmstaden
	await page.goto("/stats")
	await expect(
		section(page, "Locations", true).getByRole("listitem")
	).toHaveText([/^Filmstaden\s*2$/])

	// Clearing the Location on edit removes it from the Watch
	await page.goto(interstellar.path)
	await page.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await page.getByRole("link", { name: "Edit" }).click()
	await expect(page.getByLabel("Location")).toHaveValue("Filmstaden")
	await page.getByLabel("Location").fill("")
	await page.getByRole("button", { name: "Update watch" }).click()

	await expect(
		section(page, /^Watched/, true).getByRole("link", { name: "Filmstaden" })
	).toHaveCount(0)
})

test("a user adds, renames, and deletes a Location in Settings", async ({
	page,
	user: _,
}) => {
	await page.goto("/settings")
	const locations = section(page, /^Locations/, true)
	await expect(locations.getByText("No locations yet")).toBeVisible()

	const add = locations.getByRole("button", { name: "Add", exact: true })
	await expect(add).toHaveCount(0)

	await locations.getByLabel("New location").fill("Home")
	await locations.getByRole("button", { name: "Add location" }).click()
	await expect(locations.getByLabel("Name of Home")).toHaveValue("Home")

	// The form stays open for adding another
	await expect(locations.getByLabel("New location")).toBeVisible()
	await expect(add).toHaveAttribute("aria-expanded", "true")

	// Rename shows once changed, Escape reverts it
	await page.goto("/settings")
	const rename = locations.getByRole("button", { name: "Rename" })
	await expect(rename).toBeHidden()
	await locations.getByLabel("Name of Home").fill("Living room")
	await expect(rename).toBeVisible()
	await locations.getByLabel("Name of Home").press("Escape")
	await expect(locations.getByLabel("Name of Home")).toHaveValue("Home")
	await expect(rename).toBeHidden()

	await locations.getByLabel("Name of Home").fill("Living room")
	await rename.click()
	await expect(locations.getByLabel("Name of Living room")).toHaveValue(
		"Living room"
	)
	await expect(rename).toBeHidden()

	// Duplicate names in any case are rejected
	await add.click()
	await expect(locations.getByLabel("New location")).toBeFocused()
	await locations.getByLabel("New location").fill("living room")
	await locations.getByRole("button", { name: "Add location" }).click()
	await expect(
		locations.getByLabel("New location")
	).toHaveAccessibleDescription(
		"You already have a location called living room"
	)

	let confirm = ""
	page.once("dialog", (dialog) => {
		confirm = dialog.message()
		dialog.accept()
	})
	await locations
		.getByRole("button", { name: "Options for Living room" })
		.click()
	await locations.getByRole("button", { name: "Delete" }).click()
	await expect(locations.getByText("No locations yet")).toBeVisible()
	expect(confirm).toBe("Delete Living room?")
})
