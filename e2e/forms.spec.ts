import { expect, test } from "./fixtures"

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
