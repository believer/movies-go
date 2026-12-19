import { expect, logWatch, test } from "./fixtures"
import { antMan } from "./seed"

test("a user reviews a watched movie and edits the Review", async ({
	page,
	user,
}) => {
	await logWatch(user, antMan, "2018-08-10 20:00")

	await page.goto(antMan.path)
	await page.getByRole("button", { name: "Add review" }).click()
	await page.getByLabel("Content").fill("Small hero, big heist.")
	await page.getByRole("button", { name: "Add review" }).click()

	await expect(page.getByText("Small hero, big heist.")).toBeVisible()
	await expect(page.getByLabel("Content")).toHaveCount(0)

	await page.reload()
	await expect(page.getByText("Small hero, big heist.")).toBeVisible()

	await page.getByRole("button", { name: "Edit review" }).click()
	await page.getByLabel("Content").fill("Smaller hero, bigger heist.")
	await page.getByRole("button", { name: "Update review" }).click()

	await expect(page.getByText("Smaller hero, bigger heist.")).toBeVisible()
	await page.reload()
	await expect(page.getByText("Smaller hero, bigger heist.")).toBeVisible()
})

test("an empty Review isn't added", async ({ page, user }) => {
	await logWatch(user, antMan, "2018-08-10 20:00")

	await page.goto(antMan.path)
	await page.getByRole("button", { name: "Add review" }).click()
	await page.getByLabel("Content").fill("   ")
	await page.getByRole("button", { name: "Add review" }).click()

	await expect(page.getByRole("alert")).toHaveText("The review is empty")
	await expect(page.getByLabel("Content")).toBeVisible()
})

test("editing a Review down to empty deletes it", async ({ page, user }) => {
	await logWatch(user, antMan, "2018-08-10 20:00")

	await page.goto(antMan.path)
	await page.getByRole("button", { name: "Add review" }).click()
	await page.getByLabel("Content").fill("Small hero, big heist.")
	await page.getByRole("button", { name: "Add review" }).click()
	await expect(page.getByText("Small hero, big heist.")).toBeVisible()

	const heading = page.getByRole("heading", { name: "Review", exact: true })
	await expect(heading).toBeVisible()

	await page.getByRole("button", { name: "Edit review" }).click()
	await page.getByLabel("Content").fill("")
	await page.getByRole("button", { name: "Update review" }).click()

	// The whole section goes, not just the form inside it
	await expect(page.getByRole("button", { name: "Add review" })).toBeVisible()
	await expect(heading).toHaveCount(0)
	await expect(page.getByText("Small hero, big heist.")).toHaveCount(0)
	await page.reload()
	await expect(page.getByRole("button", { name: "Add review" })).toBeVisible()
	await expect(page.getByText("Small hero, big heist.")).toHaveCount(0)
})
