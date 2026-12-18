import { expect, test } from "@playwright/test"
import { section } from "./section"

test("a person page lists credits and awards", async ({ page }) => {
	await page.goto("/person/hans-zimmer-5")

	await expect(
		page.getByRole("heading", { name: "Hans Zimmer", level: 1 })
	).toBeVisible()
	await expect(page.getByText("6 credits")).toBeVisible()

	await expect(
		page.getByRole("heading", { name: /^Awards/, level: 2 })
	).toHaveText("Awards (4 nominations / 2 wins)")

	const academyAwards = section(page, "Academy Awards")

	await expect(academyAwards.getByRole("heading", { level: 3 })).toHaveText(
		"Academy Awards (3 nominations / 1 win)"
	)
	await expect(academyAwards.getByRole("heading", { level: 4 })).toHaveText([
		"Music (Original Score)",
	])
	await expect(
		academyAwards.getByRole("listitem").filter({ hasText: "Dune" })
	).toHaveText(/Won\s*2021/)
	await expect(
		academyAwards.getByRole("listitem").filter({ hasText: "Interstellar" })
	).toHaveText(/Nominated\s*2014/)

	const bafta = section(page, "BAFTA")

	await expect(
		bafta.getByRole("listitem").filter({ hasText: "Dune" })
	).toHaveText(/Won\s*2022/)
})
