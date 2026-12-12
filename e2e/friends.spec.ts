import { baseURL } from "./env"
import { createUser, expect, logWatch, mintToken, test } from "./fixtures"
import { interstellar } from "./seed"

test("a user adds, renames and deletes a Friend", async ({ page, user: _ }) => {
	await page.goto("/settings")
	await expect(page.getByText("No friends yet")).toBeVisible()

	await page.getByLabel("New friend").fill("Robin")
	await page.getByRole("button", { name: "Add friend" }).click()
	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")

	// The Watch form offers the Friend, and not the seed users' Friends
	await page.goto("/movie/new")
	await page.getByText("Additional fields").click()
	await expect(page.getByRole("option", { name: "Robin" })).toBeAttached()
	await expect(page.getByRole("option", { name: "Sasha" })).toHaveCount(0)

	await page.goto("/settings")
	await page.getByLabel("Name of Robin").fill("Robyn")
	await page.getByRole("button", { name: "Rename" }).click()
	await expect(page.getByLabel("Name of Robyn")).toHaveValue("Robyn")

	// Names are unique in any case
	await page.getByLabel("New friend").fill("robyn")
	await page.getByRole("button", { name: "Add friend" }).click()
	await expect(page.getByLabel("New friend")).toHaveAccessibleDescription(
		"You already have a friend called robyn"
	)

	let confirm = ""
	page.once("dialog", (dialog) => {
		confirm = dialog.message()
		dialog.accept()
	})
	await page.getByRole("button", { name: "Delete" }).click()
	await expect(page.getByText("No friends yet")).toBeVisible()
	expect(confirm).toBe("Delete Robyn?")
})

test("a Watch adds Friends by name", async ({ page, user }) => {
	await logWatch(user, interstellar, "2018-06-01 20:00")

	await page.goto(interstellar.path)
	await page.getByRole("link", { name: "Edit" }).click()
	await page.getByLabel("New friends").fill("Robin, Alex, robin")
	await page.getByRole("button", { name: "Update watch" }).click()

	await expect(page.getByText(/^(Alex, Robin|Robin, Alex)$/)).toBeVisible()

	await page.goto("/settings")
	await expect(page.getByLabel("Name of Alex")).toBeVisible()
	await expect(page.getByLabel("Name of Robin")).toBeVisible()
	await expect(page.getByRole("heading", { name: /^Friends/ })).toContainText(
		"(2)"
	)
})

test("two users link a Friend, and either side unlinks both", async ({
	page,
	user,
	browser,
}) => {
	const other = await createUser()

	await page.goto("/settings")
	await page.getByLabel("New friend").fill("Robin")
	await page.getByRole("button", { name: "Add friend" }).click()
	await page.getByLabel("Their username").fill(other.username)
	await page.getByRole("button", { name: "Ask to link" }).click()
	await expect(page.getByText(`Asked ${other.username}`)).toBeVisible()

	// The request waits in the other user's Inbox, not the asking user's
	await expect(page.getByRole("link", { name: /^Inbox/ })).toHaveCount(0)

	const otherContext = await browser.newContext()
	await otherContext.addCookies([
		{ name: "token", value: mintToken(other.id), url: baseURL },
	])
	const otherPage = await otherContext.newPage()

	await otherPage.goto("/")
	await otherPage.getByRole("link", { name: "Inbox, 1 waiting" }).click()
	await expect(
		otherPage.getByText(
			`${user.username} (${user.username}) wants to link with you`
		)
	).toBeVisible()
	await otherPage.getByRole("button", { name: "Accept" }).click()
	await expect(otherPage.getByText("Nothing waiting")).toBeVisible()

	// Accepting gives the other user a linked Friend too
	await otherPage.goto("/settings")
	await expect(otherPage.getByText(`Linked to ${user.username}`)).toBeVisible()

	await page.goto("/settings")
	await expect(page.getByText(`Linked to ${other.username}`)).toBeVisible()

	page.once("dialog", (dialog) => dialog.accept())
	await page.getByRole("button", { name: "Unlink" }).click()
	await expect(page.getByText("Linked to")).toHaveCount(0)

	await otherPage.goto("/settings")
	await expect(otherPage.getByText("Linked to")).toHaveCount(0)

	await otherContext.close()
})
