import { acceptDialogs, expect, logWatch, test } from "./fixtures"
import { inception } from "./seed"

test("a user rates a watched movie and changes the Rating", async ({
	page,
	user,
}) => {
	await logWatch(user, inception, "2018-05-04 20:00")

	await page.goto(inception.path)
	await page.getByRole("button", { name: "Add rating" }).click()
	await page.getByRole("spinbutton").fill("4")
	await page.getByRole("button", { name: "Save rating" }).click()

	const rating = page.getByLabel("My rating").getByRole("link")

	await expect(rating).toHaveText("4")

	await page.getByRole("button", { name: "Options for this rating" }).click()
	await page.getByRole("button", { name: "Edit", exact: true }).click()
	await expect(page.getByRole("spinbutton")).toHaveValue("4")
	await page.getByRole("spinbutton").fill("2")
	await page.getByRole("button", { name: "Update rating" }).click()
	await expect(rating).toHaveText("2")

	await page.reload()
	await expect(rating).toHaveText("2")

	// The Rating links to the user's own movies with that Rating
	await rating.click()
	await expect(
		page.getByRole("heading", { name: "Movies rated 2" })
	).toBeVisible()
	await expect(page.getByRole("link", { name: "Inception" })).toBeVisible()
})

test("a Rating outside 1 to 10 shows the form's error", async ({
	page,
	user,
}) => {
	await logWatch(user, inception, "2018-05-04 20:00")

	await page.goto(inception.path)
	await page.getByRole("button", { name: "Add rating" }).click()

	// The field's min and max stop the browser sending it, so skip them
	await page.getByRole("spinbutton").evaluate((input: HTMLInputElement) => {
		if (input.form) {
			input.form.noValidate = true
		}
	})
	await page.getByRole("spinbutton").fill("11")
	await page.getByRole("button", { name: "Save rating" }).click()

	await expect(page.getByRole("alert")).toHaveText(
		"Enter a rating from 1 to 10"
	)
	await expect(page.getByRole("spinbutton")).toBeVisible()
})

test("deleting a Rating refreshes Global rating", async ({ page, user }) => {
	await logWatch(user, inception, "2018-05-04 20:00")
	acceptDialogs(page)

	// Other tests rate Inception too, so the average isn't fixed. Check that
	// it's fetched again after the delete instead: saving fetches it as well,
	// so only a request started after the delete's counts.
	const requests: string[] = []
	page.on("request", (r) =>
		requests.push(`${r.method()} ${new URL(r.url()).pathname}`)
	)

	await page.goto(inception.path)
	await page.getByRole("button", { name: "Add rating" }).click()
	await page.getByRole("spinbutton").fill("4")
	await page.getByRole("button", { name: "Save rating" }).click()
	await expect(page.getByLabel("My rating").getByRole("link")).toHaveText("4")

	await page.getByRole("button", { name: "Options for this rating" }).click()
	await page
		.getByLabel("My rating")
		.getByRole("button", { name: "Delete" })
		.click()
	await expect(page.getByRole("button", { name: "Add rating" })).toBeVisible()

	await expect
		.poll(() =>
			requests.slice(requests.indexOf(`DELETE /movie/${inception.id}/rating`))
		)
		.toContain(`GET /movie/${inception.id}/seen/others`)
})

test("a movie without a Watch can't be rated", async ({ page, user: _ }) => {
	await page.goto(inception.path)

	await expect(page.getByText("No watches")).toBeVisible()
	await expect(page.getByRole("button", { name: "Add rating" })).toHaveCount(0)
})
