import type { Locator } from "@playwright/test"
import { expect, logWatch, test } from "./fixtures"
import { inception } from "./seed"

test("a form's submit button shows that it's sending", async ({
	page,
	user: _,
}) => {
	// Hold the request until the button has been checked
	let release = () => {}
	const held = new Promise<void>((resolve) => {
		release = resolve
	})

	await page.route("**/settings/watch-providers", async (route) => {
		await held
		await route.continue()
	})

	await page.goto("/settings")

	// While sending, the button's name is "Sending...", so find it by
	// either name
	const save = page.getByRole("button", { name: /^(Save|Sending\.\.\.)$/ })

	await expect(save).toHaveAccessibleName("Save")
	await save.click()
	await expect(save).toHaveAccessibleName("Sending...")

	release()
	await expect(save).toHaveAccessibleName("Save")
})

test.describe("on a touch screen", () => {
	test.use({ hasTouch: true })

	const fontSize = (field: Locator) =>
		field.evaluate((el) => parseFloat(getComputedStyle(el).fontSize))

	// iOS Safari zooms in on a field with text under 16px, and stays zoomed
	// after leaving it (#311)
	test("fields have text large enough not to zoom in", async ({
		page,
		user,
	}) => {
		await logWatch(user, inception, "2018-05-04 20:00")
		await page.goto(inception.path)

		await page.getByRole("button", { name: "Add rating" }).click()
		expect(await fontSize(page.getByRole("spinbutton"))).toBeGreaterThanOrEqual(
			16
		)

		await page.getByRole("button", { name: "Add review" }).click()
		expect(await fontSize(page.getByLabel("Content"))).toBeGreaterThanOrEqual(
			16
		)

		await page.goto("/movie/new")
		expect(
			await fontSize(page.getByLabel("Friend", { exact: true }))
		).toBeGreaterThanOrEqual(16)
	})

	test("a sort dropdown has text large enough not to zoom in", async ({
		page,
	}) => {
		await page.goto("/watchlist")
		expect(await fontSize(page.getByRole("combobox"))).toBeGreaterThanOrEqual(
			16
		)
	})
})
