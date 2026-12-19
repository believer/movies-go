import type { Page } from "@playwright/test"

/* The ids more than one element on the page has */
export async function duplicateIds(page: Page): Promise<string[]> {
	return page.evaluate(() => {
		const ids = [...document.querySelectorAll("[id]")].map((el) => el.id)

		return [...new Set(ids.filter((id, i) => ids.indexOf(id) !== i))]
	})
}
