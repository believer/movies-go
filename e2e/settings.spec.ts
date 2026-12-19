import { expect, test } from "./fixtures"

test("saving watch providers leaves the rest of Settings alone", async ({
	page,
	user: _,
}) => {
	await page.goto("/settings")
	await page.getByLabel("New friend").fill("Robin")
	await page.getByRole("button", { name: "Add friend" }).click()
	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")

	const saved = page.waitForResponse("**/settings/watch-providers")
	await page.getByLabel("SVT Play").check()
	await page.getByRole("button", { name: "Save" }).click()
	await saved
	await expect(page.getByRole("button", { name: "Save" })).toBeVisible()
	await expect(page.getByLabel("SVT Play")).toBeChecked()

	await expect(page.getByLabel("Name of Robin")).toHaveValue("Robin")
	await expect(page.getByRole("button", { name: "Rename" })).toBeVisible()
	await expect(page.getByRole("button", { name: "Delete" })).toBeVisible()
	await expect(page.getByRole("button", { name: "Add friend" })).toBeVisible()
	await expect(page.getByRole("button", { name: "Import" })).toBeVisible()
})
