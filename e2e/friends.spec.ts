import { expect, test } from "./fixtures"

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
