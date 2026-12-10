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

/* Where an element's first line of text sits. An empty inline without a font
 * size collapses onto the baseline, and unlike an inline-block it adds no
 * place to wrap the line. In a flex container the probe would be a flex item
 * of its own, so measure a block. */
export function firstBaseline(locator: Locator) {
	return locator.evaluate((element) => {
		const probe = document.createElement("span")
		probe.style.fontSize = "0"
		element.prepend(probe)
		const { bottom } = probe.getBoundingClientRect()
		probe.remove()

		return bottom
	})
}
