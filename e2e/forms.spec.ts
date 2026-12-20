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

	await page.route("**/settings/friends", async (route) => {
		await held
		await route.continue()
	})

	await page.goto("/settings")
	await page.getByLabel("New friend").fill("Robin")

	// While sending, the button's name is "Sending…", so find it by
	// either name
	const add = page.getByRole("button", {
		name: /^(Add friend|Sending…)$/,
	})

	await expect(add).toHaveAccessibleName("Add friend")
	await add.click()
	await expect(add).toHaveAccessibleName("Sending…")

	release()
	await expect(add).toHaveAccessibleName("Add friend")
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

// iOS Safari colors a select's text with the system accent unless the page
// sets a color, and the section around it is a quieter gray (#408)
test("a select's text is the page's text color", async ({ page, user: _ }) => {
	await page.goto("/settings")
	const select = page.getByRole("combobox", { name: "Import from" })

	const [color, pageColor] = await select.evaluate((el) => [
		getComputedStyle(el).color,
		getComputedStyle(document.body).color,
	])
	expect(color).toBe(pageColor)
})

test("picking a Friend doesn't move the ones after it", async ({
	page,
	user: _,
}) => {
	await page.goto("/settings")
	for (const name of ["Robin", "Alex"]) {
		await page.getByLabel("New friend").fill(name)
		await page.getByRole("button", { name: "Add friend" }).click()
		await expect(page.getByLabel(`Name of ${name}`)).toBeVisible()
	}

	await page.goto("/movie/new")
	await page.getByText("Additional fields").click()

	const friends = page.getByRole("group", { name: "Friend", exact: true })
	// Friends are in name order, so Alex comes first
	const alex = friends.getByRole("checkbox", { name: "Alex" })
	// The checkbox covers its chip
	const robin = friends.getByRole("checkbox", { name: "Robin" })
	// Relative to the group, as checking scrolls the page
	const place = () =>
		robin.evaluate((checkbox) => {
			const box = checkbox.getBoundingClientRect()
			const group = checkbox.closest("fieldset")!.getBoundingClientRect()

			return {
				left: box.left - group.left,
				top: box.top - group.top,
				width: box.width,
			}
		})
	const before = await place()

	await alex.check()

	await expect(alex).toBeChecked()
	// Once the chips have settled
	await friends.evaluate((group) =>
		Promise.all(group.getAnimations({ subtree: true }).map((a) => a.finished))
	)
	expect(await place()).toEqual(before)
})
