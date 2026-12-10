import type { Locator } from "@playwright/test"
import { expect, logWatch, test } from "./fixtures"
import { firstBaseline } from "./layout"
import { section } from "./section"
import { inception, longCharacter } from "./seed"

/* A list row's text rests on its separator: plain text with its baseline,
 * a link with its underline. Each case names the text on either side of the
 * separator, and whether it is a link. */
type Side = { text: string; link: boolean }

async function expectRestsOnSeparator(row: Locator, sides: Side[]) {
	/* The separator's line: its top border, or else its bottom one */
	const line = await row.getByRole("separator").evaluate((separator) => {
		const { top, bottom } = separator.getBoundingClientRect()
		const style = getComputedStyle(separator)

		return Number.parseFloat(style.borderTopWidth) > 0
			? top
			: bottom - Number.parseFloat(style.borderBottomWidth)
	})

	for (const { text, link } of sides) {
		const { baseline, underline } = await firstBaseline(
			row.getByText(text, { exact: true })
		)

		expect(
			link ? underline : baseline,
			`${text} ${link ? "underline" : "baseline"}`
		).toBeCloseTo(line, 0)
	}
}

test.use({ viewport: { width: 1280, height: 720 } })

test("a cast row: a name and a character", async ({ page }) => {
	await page.goto("/movie/the-dark-knight-2")

	await expectRestsOnSeparator(
		section(page, "Cast").getByRole("listitem").filter({ hasText: "Joker" }),
		[
			{ text: "Heath Ledger", link: true },
			{ text: "Joker", link: false },
		]
	)
})

test("a cast row: a name and a long character's first line", async ({
	page,
}) => {
	await page.goto("/movie/spirited-away-10")

	await expectRestsOnSeparator(section(page, "Cast").getByRole("listitem"), [
		{ text: "Bob Bergen", link: true },
		{ text: longCharacter, link: false },
	])
})

test("a credit: a title and a year", async ({ page }) => {
	await page.goto("/person/hans-zimmer-5")

	await expectRestsOnSeparator(
		page.getByRole("listitem").filter({ hasText: "Inception" }).first(),
		[
			{ text: "Inception", link: true },
			{ text: "2010", link: true },
		]
	)
})

test("an award: a title and a result", async ({ page }) => {
	await page.goto("/person/hans-zimmer-5")

	await expectRestsOnSeparator(
		section(page, "Academy Awards")
			.getByRole("listitem")
			.filter({ hasText: "Dune" }),
		[
			{ text: "Dune", link: true },
			{ text: "Won", link: false },
		]
	)
})

test("an actor and director pair: names and a count", async ({ page }) => {
	await page.goto("/stats")

	await expectRestsOnSeparator(
		section(page, "Actor & director pairs", true).getByRole("listitem"),
		[
			{ text: "Christopher Nolan", link: true },
			{ text: "2", link: false },
		]
	)
})

for (const { title, row } of [
	{ title: "Hot takes", row: "Spirited Away" },
	{ title: "Actor & director pairs", row: "Christian Bale" },
]) {
	test(`a numbered row in ${title}: its number moves with its title`, async ({
		page,
	}) => {
		await page.goto("/stats")

		const translates = await section(page, title, true)
			.getByRole("listitem")
			.filter({ hasText: row })
			.evaluate((li) => ({
				number: getComputedStyle(li, "::before").translate,
				title: getComputedStyle(li.firstElementChild ?? li).translate,
			}))

		expect(translates.title).not.toBe("none")
		expect(translates.number).toBe(translates.title)
	})
}

test("a Watch: a date and its buttons", async ({ page, user }) => {
	await logWatch(user, inception, "2024-03-01")
	await page.goto(inception.path)

	await expectRestsOnSeparator(section(page, "Watched").getByRole("listitem"), [
		{ text: "March 01, 2024", link: false },
		{ text: "Edit", link: false },
		{ text: "Delete", link: false },
	])
})
