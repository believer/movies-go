import type { Browser, Page } from "@playwright/test"
import { baseURL } from "./env"
import {
	createUser,
	expect,
	logWatch,
	mintToken,
	test,
	type User,
} from "./fixtures"
import { antMan, inception, interstellar } from "./seed"

test("a user adds, renames and deletes a Friend", async ({ page, user: _ }) => {
	await page.goto("/settings")
	await expect(page.getByText("No friends yet")).toBeVisible()

	// Without Friends the form shows, with nothing to open it
	const add = page.getByRole("button", { name: "Add", exact: true })
	await expect(add).toHaveCount(0)

	await page.getByLabel("New friend").fill("Robin")
	await page.getByRole("button", { name: "Add friend" }).click()
	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")

	// It stays open for the next Friend
	await expect(page.getByLabel("New friend")).toBeVisible()
	await expect(add).toHaveAttribute("aria-expanded", "true")

	// The Watch form offers the Friend, and not the seed users' Friends
	await page.goto("/movie/new")
	await page.getByText("Additional fields").click()
	await expect(page.getByRole("checkbox", { name: "Robin" })).toBeVisible()
	await expect(page.getByRole("checkbox", { name: "Sasha" })).toHaveCount(0)

	// Rename shows once the name is changed, and Escape changes it back
	await page.goto("/settings")
	const rename = page.getByRole("button", { name: "Rename" })
	await expect(rename).toBeHidden()
	await page.getByLabel("Name of Robin").fill("Robyn")
	await expect(rename).toBeVisible()
	await page.getByLabel("Name of Robin").press("Escape")
	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")
	await expect(rename).toBeHidden()

	await page.getByLabel("Name of Robin").fill("Robyn")
	await rename.click()
	await expect(page.getByLabel("Name of Robyn")).toHaveValue("Robyn")
	await expect(rename).toBeHidden()

	// With Friends, the form waits behind the section's Add
	await expect(page.getByLabel("New friend")).toBeHidden()
	await expect(add).toHaveAttribute("aria-expanded", "false")
	await add.click()
	await expect(add).toHaveAttribute("aria-expanded", "true")
	await expect(page.getByLabel("New friend")).toBeFocused()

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
	await page.getByRole("button", { name: "Options for Robyn" }).click()
	await page.getByRole("button", { name: "Delete" }).click()
	await expect(page.getByText("No friends yet")).toBeVisible()
	expect(confirm).toBe("Delete Robyn?")
})

test("a Watch adds Friends by name", async ({ page, user }) => {
	await logWatch(user, interstellar, "2018-06-01 20:00")

	await page.goto(interstellar.path)
	await page.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await page.getByRole("link", { name: "Edit" }).click()

	// The field waits behind a chip, and a fresh user has no Friends to pick
	const field = page.getByLabel("New friends")
	await expect(field).toBeHidden()
	await page
		.getByRole("group", { name: "Friend", exact: true })
		.getByRole("button", { name: "New friend" })
		.click()
	await expect(field).toBeFocused()
	await expect(page.getByRole("button", { name: "New friend" })).toHaveCount(0)

	await field.fill("Robin, Alex, robin")
	await page.getByRole("button", { name: "Update watch" }).click()

	await expect(page.getByText(/^(Alex, Robin|Robin, Alex)$/)).toBeVisible()

	await page.goto("/settings")
	await expect(page.getByLabel("Name of Alex")).toBeVisible()
	await expect(page.getByLabel("Name of Robin")).toBeVisible()
	await expect(page.getByRole("heading", { name: /^Friends/ })).toContainText(
		"(2)"
	)
})

/* Links the user's new Friend, called name, with the other user: asks in
 * Settings, then accepts in the other user's Inbox. Returns the other user's
 * page. */
async function linkFriend(
	page: Page,
	browser: Browser,
	user: User,
	other: User,
	name: string
): Promise<Page> {
	await page.goto("/settings")
	await page.getByLabel("New friend").fill(name)
	await page.getByRole("button", { name: "Add friend" }).click()
	await page.getByText("Link a friend to their account").click()
	await page.getByLabel("Their username").fill(other.username)
	await page.getByRole("button", { name: "Ask to link" }).click()
	await expect(page.getByText(`Asked ${other.username}`)).toBeVisible()

	// The request waits in the other user's Inbox, not the asking user's
	await expect(page.getByRole("link", { name: /^Inbox/ })).toHaveCount(0)

	const otherPage = await loggedIn(browser, other)

	await otherPage.goto("/")
	await otherPage.getByRole("link", { name: "Inbox, 1 waiting" }).click()
	const request = otherPage.getByText(
		`${user.username} (${user.username}) wants to link with you`
	)
	await expect(request).toBeVisible()
	await otherPage.getByRole("button", { name: "Accept" }).click()
	await expect(request).toHaveCount(0)
	// Nothing waits any more, so the nav's badge goes without a reload
	await expect(otherPage.getByRole("link", { name: /^Inbox/ })).toHaveCount(0)

	return otherPage
}

/* A page in a browser context of its own, logged in as the user */
async function loggedIn(browser: Browser, user: User): Promise<Page> {
	const context = await browser.newContext()

	await context.addCookies([
		{ name: "token", value: mintToken(user.id), url: baseURL },
	])

	return context.newPage()
}

test("two users link a Friend, and either side unlinks both", async ({
	page,
	user,
	browser,
}) => {
	const other = await createUser()
	const otherPage = await linkFriend(page, browser, user, other, "Robin")

	// Accepting gives the other user a linked Friend too
	await otherPage.goto("/settings")
	await expect(otherPage.getByText(`Linked to ${user.username}`)).toBeVisible()

	await page.goto("/settings")
	await expect(page.getByText(`Linked to ${other.username}`)).toBeVisible()

	page.once("dialog", (dialog) => dialog.accept())
	await page.getByRole("button", { name: "Options for Robin" }).click()
	await page.getByRole("button", { name: "Unlink" }).click()
	await expect(page.getByText("Linked to")).toHaveCount(0)

	await otherPage.goto("/settings")
	await expect(otherPage.getByText("Linked to")).toHaveCount(0)

	await otherPage.context().close()
})

test("a Watch links a linked Friend to their Profile, which only the user sees", async ({
	page,
	user,
	browser,
}) => {
	const other = await createUser()
	const otherPage = await linkFriend(page, browser, user, other, "Robin")
	await otherPage.context().close()

	await logWatch(other, inception, "2018-05-04 20:00")
	await logWatch(user, interstellar, "2018-06-01 20:00")

	await page.goto(interstellar.path)
	await page.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await page.getByRole("link", { name: "Edit" }).click()
	await page
		.getByRole("group", { name: "Friend", exact: true })
		.getByRole("checkbox", { name: "Robin" })
		.check()
	await page.getByRole("button", { name: "Update watch" }).click()

	await page.getByRole("link", { name: "Robin" }).click()
	await expect(page.getByRole("heading", { level: 1 })).toContainText("Robin")
	await expect(page.getByLabel("Watches together")).toHaveText("1")
	await expect(page.getByLabel("Movies", { exact: true })).toHaveText("1")
	await expect(page.getByRole("link", { name: "Inception" })).toBeVisible()

	const stranger = await loggedIn(browser, await createUser())
	await stranger.goto(page.url())
	await expect(stranger.getByRole("heading", { level: 1 })).toHaveText(
		"Not found"
	)
	await expect(stranger.getByRole("link", { name: "Inception" })).toHaveCount(0)
	await stranger.context().close()
})

test("a Watch with a linked Friend waits in their Inbox, to add to their own diary", async ({
	page,
	user,
	browser,
}) => {
	const other = await createUser()
	const otherPage = await linkFriend(page, browser, user, other, "Robin")

	await logWatch(user, antMan, "2018-08-10 20:00")
	await page.goto(antMan.path)
	await page.getByRole("button", { name: /^Options for the Watch on/ }).click()
	await page.getByRole("link", { name: "Edit" }).click()
	await page
		.getByRole("group", { name: "Friend", exact: true })
		.getByRole("checkbox", { name: "Robin" })
		.check()
	await page.getByRole("button", { name: "Update watch" }).click()
	await expect(page.getByRole("link", { name: "Robin" })).toBeVisible()

	await otherPage.goto("/")
	await otherPage.getByRole("link", { name: "Inbox, 1 waiting" }).click()
	const suggestion = otherPage
		.getByRole("listitem")
		.filter({ hasText: "Ant-Man" })
	await expect(suggestion).toContainText(
		`${user.username} watched it with you on`
	)

	// On a phone, its actions go under the movie, so who watched it and
	// when keeps the row's width
	await otherPage.setViewportSize({ width: 375, height: 800 })
	const movie = await suggestion
		.getByRole("link", { name: "Ant-Man" })
		.boundingBox()
	const dismiss = await suggestion
		.getByRole("button", { name: "Dismiss" })
		.boundingBox()
	expect(dismiss!.y).toBeGreaterThan(movie!.y + movie!.height)

	await suggestion.getByRole("link", { name: "Add to my diary" }).click()

	// The form has the movie, date and Friend filled in
	await expect(otherPage.getByLabel("IMDb ID")).toHaveValue(antMan.imdbId)
	await expect(
		otherPage
			.getByRole("group", { name: "Friend", exact: true })
			.getByRole("checkbox", { checked: true })
	).toHaveCount(1)
	await otherPage.getByLabel("Rating").fill("8")
	await otherPage.getByRole("button", { name: "Add", exact: true }).click()

	await expect(otherPage.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (1)"
	)
	// The Friend on the new Watch is the user, linked to their Profile
	await expect(
		otherPage.getByRole("link", { name: user.username })
	).toBeVisible()

	await otherPage.goto("/inbox")
	await expect(otherPage.getByText("Nothing waiting")).toHaveCount(2)
	await expect(otherPage.getByRole("link", { name: /^Inbox/ })).toHaveCount(0)

	await otherPage.context().close()
})
