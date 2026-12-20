import { expect, test } from "./fixtures"

test("picking a watch provider saves it and leaves the rest of Settings alone", async ({
	page,
	user: _,
}) => {
	await page.goto("/settings")
	await page.getByLabel("New friend").fill("Robin")
	await page.getByRole("button", { name: "Add friend" }).click()
	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")

	const saved = page.waitForResponse("**/settings/watch-providers")
	await page.getByLabel("SVT Play").check()
	await saved
	await expect(page.getByLabel("SVT Play")).toBeChecked()
	await expect(page.getByLabel("SVT Play")).toBeFocused()
	await expect(page.getByLabel("Netflix")).not.toBeChecked()

	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")
	await expect(
		page.getByRole("button", { name: "Options for Robin" })
	).toBeVisible()
	await expect(page.getByRole("button", { name: "Add friend" })).toBeVisible()
	await expect(page.getByRole("button", { name: "Import" })).toBeVisible()

	await page.reload()
	await expect(page.getByLabel("SVT Play")).toBeChecked()
	await expect(page.getByLabel("Netflix")).not.toBeChecked()
})

/* A row form's button lines up with its field, as tall as it */
test("a short form puts its button beside its field", async ({
	page,
	user: _,
}) => {
	await page.goto("/settings")

	const field = await page.getByLabel("New friend").boundingBox()
	const button = await page
		.getByRole("button", { name: "Add friend" })
		.boundingBox()

	expect(button?.y).toBe(field?.y)
	expect(button?.height).toBe(field?.height)
	expect(button!.x).toBeGreaterThan(field!.x + field!.width)
})

/* Black over the dark grey of a quiet button barely shows, so its hover
 * lightens it in dark mode (#395) */
test("a short form's button shows its hover in dark mode", async ({
	page,
	user: _,
}) => {
	await page.emulateMedia({ colorScheme: "dark" })
	await page.goto("/settings")

	const button = page.getByRole("button", { name: "Add friend" })
	await button.hover()

	/* The state layer is the button's one child. A canvas resolves any CSS
	 * color to sRGB channels. Polled, as the color transitions in. */
	await expect
		.poll(() =>
			button.evaluate((el) => {
				const context = document.createElement("canvas").getContext("2d")!
				context.fillStyle = getComputedStyle(
					el.firstElementChild!
				).backgroundColor
				context.fillRect(0, 0, 1, 1)
				const [red, green, blue, alpha] = context.getImageData(0, 0, 1, 1).data
				return alpha > 0 && Math.min(red, green, blue) > 128
			})
		)
		.toBe(true)

	/* Stretched as tall as the field, the button's state layer fills it */
	const layer = await button.evaluate((el) => {
		const outer = el.getBoundingClientRect()
		const inner = el.firstElementChild!.getBoundingClientRect()
		return { outer: outer.height, inner: inner.height }
	})
	expect(layer.inner).toBe(layer.outer)
})

/* A secondary button is text alone: its hover brightens the text, without
 * a tint boxed tight around it */
test("a secondary button's hover tints nothing", async ({ page, user: _ }) => {
	await page.emulateMedia({ colorScheme: "dark" })
	await page.goto("/settings")

	const button = page.getByRole("button", { name: "Log out" })
	await button.hover()

	// --color-content-primary, once the hover's transitions finish
	await expect(button).toHaveCSS("color", "oklch(0.87 0 0)")
	expect(
		await button.evaluate(
			(el) => getComputedStyle(el.firstElementChild!).backgroundColor
		)
	).toBe("rgba(0, 0, 0, 0)")
})

/* Each pick sends every picked provider, so a quick second pick replaces the
 * first's request instead of waiting behind it or being dropped */
test("picking providers quickly saves them all", async ({ page, user: _ }) => {
	// Hold the first save, so the later picks come while it's running
	let release = () => {}
	const held = new Promise<void>((resolve) => {
		release = resolve
	})
	let first = true

	await page.route("**/settings/watch-providers", async (route) => {
		if (first) {
			first = false
			await held
		}

		await route.continue().catch(() => {})
	})

	await page.goto("/settings")

	const saved = page.waitForResponse(
		async (response) =>
			response.url().endsWith("/settings/watch-providers") &&
			(await response.text()).includes('value="Viaplay" checked')
	)
	await page.getByLabel("Netflix").check()
	await page.getByLabel("SVT Play").check()
	await page.getByLabel("Viaplay").check()
	await saved
	release()

	await page.reload()
	await expect(page.getByLabel("Netflix")).toBeChecked()
	await expect(page.getByLabel("SVT Play")).toBeChecked()
	await expect(page.getByLabel("Viaplay")).toBeChecked()
})
