import type { Locator } from "@playwright/test"

/* Where each line of an element's text starts and ends */
export function lineEdges(locator: Locator) {
	return locator.evaluate((element) => {
		const range = document.createRange()
		range.selectNodeContents(element)

		return [...range.getClientRects()].map(({ left, right, bottom }) => ({
			left,
			right,
			bottom,
		}))
	})
}

/* Where the first line of an element's text sits, and where an underline on
 * it is drawn: text-underline-offset below the baseline, in every browser.
 *
 * An empty inline without a font size collapses onto the baseline. It goes in
 * a span wrapped around the first text, so it adds no place to wrap the line
 * and, in a flex container such as a link, no flex item of its own: the span
 * takes the place of the text's anonymous one. */
export function firstBaseline(locator: Locator) {
	return locator.evaluate((element) => {
		const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT, {
			acceptNode: (node) =>
				node.textContent?.trim()
					? NodeFilter.FILTER_ACCEPT
					: NodeFilter.FILTER_REJECT,
		})
		const text = walker.nextNode()
		if (!text?.parentElement) throw new Error("No text to measure")

		const wrapper = document.createElement("span")
		const probe = document.createElement("span")
		probe.style.fontSize = "0"
		text.replaceWith(wrapper)
		wrapper.append(probe, text)

		const baseline = probe.getBoundingClientRect().bottom
		const offset = Number.parseFloat(
			getComputedStyle(text.parentElement).textUnderlineOffset
		)

		wrapper.replaceWith(text)

		return { baseline, underline: baseline + (offset || 0) }
	})
}
