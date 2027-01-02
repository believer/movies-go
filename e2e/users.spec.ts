import { baseURL } from "./env"
import { expect, mintToken, test } from "./fixtures"

// User 2 watched and rated The Lion King, and user 1 never did. The app
// falls back to user 1 without a token.
test("another user's Watches don't show", async ({ page }) => {
	await page.goto("/")
	// biome-ignore lint/plugin/no-markup-locator: a feed card is an unlabelled <li>
	await expect(page.locator(".feed-list__card").first()).toBeVisible()
	await expect(page.getByRole("link", { name: "The Lion King" })).toHaveCount(0)

	await page.goto("/stats/ratings/2021")
	await expect(
		page.getByRole("heading", { name: "Ratings in 2021" })
	).toBeVisible()
	await expect(page.getByRole("link", { name: "The Lion King" })).toHaveCount(0)

	// User 2's own Watch of The Dark Knight isn't listed, only user 1's two
	await page.goto("/movie/the-dark-knight-2")
	await expect(page.getByRole("heading", { name: /^Watched/ })).toHaveText(
		"Watched (2)"
	)
})

// User 1 watched The Dark Knight with their Friend Robin. User 2 has a Friend
// of their own, Sasha.
test("a Watch hides Friends when logged out and lists the user's own when logged in", async ({
	context,
	page,
}) => {
	await page.goto("/movie/the-dark-knight-2")

	const watch = page.getByRole("listitem").filter({ hasText: "March 9, 2019" })
	await expect(watch).toBeVisible()
	await expect(page.getByText("Robin")).toHaveCount(0)
	await expect(page.getByText("Sasha")).toHaveCount(0)

	await context.addCookies([
		{ name: "token", value: mintToken(1), url: baseURL },
	])
	await page.reload()

	await expect(watch.getByRole("link", { name: "Robin" })).toHaveAttribute(
		"href",
		"/friend/robin-1"
	)
	await expect(page.getByText("Sasha")).toHaveCount(0)
})
