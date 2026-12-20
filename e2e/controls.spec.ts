import { addWatchlistMovie, expect, logWatch, test } from "./fixtures"
import { duplicateIds } from "./ids"
import { inception, interstellar } from "./seed"

test("a list row's seen toggle says whether the movie is seen", async ({
	page,
	user,
}) => {
	await logWatch(user, inception, "2018-06-01 20:00")
	await page.goto("/list/movies-to-see-2?sort=Year")

	const row = (title: string) =>
		page.getByRole("listitem").filter({
			has: page.getByRole("link", { name: title, exact: true }),
		})

	await expect(row("Inception").getByRole("button")).toHaveAccessibleName(
		"Seen"
	)
	await expect(row("Jurassic Park").getByRole("button")).toHaveAccessibleName(
		"Unseen"
	)
})

test("stats name each select by its section, and repeat no ids", async ({
	page,
}) => {
	await page.goto("/stats")

	for (const name of [
		"Year for Ratings this year",
		"Year for Seen this year by month",
		"Year for Seen by weekday",
		"Year for Cast",
		"Year for Director",
		"Job for Highest ranked person",
	]) {
		await expect(page.getByRole("combobox", { name })).toBeVisible()
	}

	expect(await duplicateIds(page)).toEqual([])
})

test("a stats select still picks its year", async ({ page }) => {
	await page.goto("/stats")
	await page
		.getByRole("combobox", { name: "Year for Seen by weekday" })
		.selectOption("2021")

	await expect(
		page.getByRole("combobox", { name: "Year for Seen 2021 by weekday" })
	).toHaveValue("2021")
})

test("picking a stats year doesn't focus its select again (#409)", async ({
	page,
}) => {
	// Focusing a select opens its picker on a phone, but not in Chromium,
	// so count the calls instead
	await page.addInitScript(() => {
		const focus = HTMLElement.prototype.focus
		const w = window as unknown as { selectFocuses: number }

		w.selectFocuses = 0
		HTMLElement.prototype.focus = function (options) {
			if (this instanceof HTMLSelectElement) w.selectFocuses++
			focus.call(this, options)
		}
	})
	await page.goto("/stats")

	// Focused, as a select is when someone picks from it
	const select = page.getByRole("combobox", {
		name: "Year for Seen by weekday",
	})
	await select.focus()
	await page.evaluate(() => {
		;(window as unknown as { selectFocuses: number }).selectFocuses = 0
	})
	await select.selectOption("2021")

	await expect(
		page.getByRole("combobox", { name: "Year for Seen 2021 by weekday" })
	).toHaveValue("2021")
	expect(
		await page.evaluate(
			() => (window as unknown as { selectFocuses: number }).selectFocuses
		)
	).toBe(0)
})

test("the Watchlist names each sort control and gives it its own id", async ({
	page,
	user,
}) => {
	await addWatchlistMovie(user, "2024-01-01")
	await addWatchlistMovie(user, "2099-01-01")
	await page.goto("/watchlist")

	for (const name of ["Sort released movies", "Sort unreleased movies"]) {
		await expect(
			page.getByRole("combobox", { name, exact: true })
		).toBeVisible()
	}
	expect(await duplicateIds(page)).toEqual([])
})

test("Now playing's edit dialogs each label their own position", async ({
	page,
	user: _,
}) => {
	await page.goto("/now-playing/manage")

	for (const [i, imdbId] of ["tt0107290", interstellar.imdbId].entries()) {
		await page.getByLabel("IMDb ID or TMDB ID").fill(imdbId)
		await page
			.getByRole("spinbutton", { name: "Position (minutes)" })
			.fill(String(30 + i))
		await page.getByRole("button", { name: "Add movie" }).click()
		await expect(
			page.getByRole("heading", { name: `Currently watching (${i + 1})` })
		).toBeVisible()
	}

	await page
		.getByRole("listitem")
		.filter({ hasText: "Interstellar" })
		.getByRole("button", { name: "Edit" })
		.click()

	const dialog = page.getByRole("dialog", { name: "Interstellar" })

	await expect(dialog.getByLabel("Position (minutes)")).toHaveValue("31")
	expect(await duplicateIds(page)).toEqual([])

	// On a phone, its close button stays in the dialog's corner, not the
	// page's
	await page.setViewportSize({ width: 375, height: 800 })
	const close = dialog.getByRole("button", { name: "Close" })
	const box = await dialog.boundingBox()
	const closeBox = await close.boundingBox()
	expect(closeBox!.x + closeBox!.width).toBeLessThanOrEqual(box!.x + box!.width)
	expect(closeBox!.y).toBeLessThan(box!.y + 100)

	await close.click()
	await expect(dialog).toBeHidden()
})

test("logging out is a button", async ({ page, user: _ }) => {
	await page.goto("/settings")

	const logout = page.getByRole("button", { name: "Log out" })
	await expect(logout).toHaveCount(1)
	await logout.click()

	await expect(page.getByRole("link", { name: "Log in" })).toBeVisible()
})

test("Back is a button that goes back", async ({ page }) => {
	await page.goto("/")
	await page.getByRole("link", { name: "Parasite" }).click()

	const back = page.getByLabel("Back", { exact: true })
	await expect(back).toHaveCount(1)
	await expect(back).toHaveJSProperty("tagName", "BUTTON")
	await back.click()

	await expect(page).toHaveURL(/\/$/)
})

test("adding a new watch is a button", async ({ page, user }) => {
	await logWatch(user, interstellar, "2018-06-01 20:00")
	await page.goto(interstellar.path)

	const addWatch = page.getByRole("button", {
		name: "Add new watch",
		exact: true,
	})
	await expect(addWatch).toHaveCount(1)
	await expect(addWatch).toHaveJSProperty("tagName", "BUTTON")
	await addWatch.click()

	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (2)"
	)
})

test("the theme is a named group, Auto until one is picked", async ({
	page,
	user: _,
}) => {
	await page.goto("/settings")

	const theme = page.getByRole("group", { name: "Theme" })

	await expect(theme.getByRole("radio", { name: "Auto" })).toBeChecked()

	await theme.getByRole("radio", { name: "Dark" }).check()
	await page.reload()

	await expect(theme.getByRole("radio", { name: "Dark" })).toBeChecked()
	await expect(theme.getByRole("radio", { name: "Auto" })).not.toBeChecked()
	await expect
		.poll(() =>
			page.evaluate(
				() => getComputedStyle(document.documentElement).colorScheme
			)
		)
		.toBe("dark")
})

test("password managers can tell logging in from signing up", async ({
	page,
}) => {
	await page.goto("/login")
	await expect(page.getByLabel("Username")).toHaveAttribute(
		"autocomplete",
		"username"
	)
	await expect(page.getByLabel("Password")).toHaveAttribute(
		"autocomplete",
		"current-password"
	)

	await page.goto("/signup")
	await expect(page.getByLabel("Username")).toHaveAttribute(
		"autocomplete",
		"username"
	)
	await expect(page.getByLabel("Password")).toHaveAttribute(
		"autocomplete",
		"new-password"
	)
})
