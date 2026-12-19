import type { Page } from "@playwright/test"

type Searchbox = HTMLInputElement & { swapped?: Promise<void> }

/* Searches the feed and waits for the results to replace it. Until then the
 * page shows the feed, whose movies can match what a test expects of the
 * results, and the feed's next page loads as it scrolls into view. The box
 * also searches 500ms after a keyup, so it waits for the swap of a request
 * for this query, whichever trigger sent it. */
export async function search(page: Page, query: string) {
	const searchbox = page.getByRole("searchbox", {
		name: "Find a movie, actor, director",
	})

	// Unlike admin-series.spec.ts, which takes the first swap on the page,
	// this listens on the box, so the next page's swap doesn't count, and
	// matches the query, since an earlier search's keyup request can still
	// land. The listener is in place before searching, so a fast swap isn't
	// missed.
	await searchbox.evaluate((input: Searchbox, query) => {
		input.swapped = new Promise((resolve, reject) => {
			const done = (event: Event) => {
				// htmx 4's request context, which its docs don't describe
				const url = (event as CustomEvent).detail?.ctx?.response?.raw?.url

				if (typeof url !== "string") {
					input.removeEventListener("htmx:after:swap", done)
					reject(
						new Error(
							"htmx:after:swap has no detail.ctx.response.raw.url: update e2e/search.ts for this htmx"
						)
					)
				} else if (new URL(url).searchParams.get("search") === query) {
					input.removeEventListener("htmx:after:swap", done)
					resolve()
				}
			}

			input.addEventListener("htmx:after:swap", done)
		})
	}, query)

	await searchbox.fill(query)
	await searchbox.press("Enter")
	await searchbox.evaluate((input: Searchbox) => input.swapped)
}
