import { defineConfig, devices } from "@playwright/test"
import { adminSecret, baseURL, databaseURL, port, tmdbBaseURL } from "./e2e/env"

// PR screenshots, taken by make shots (e2e/shots/shots.sh). It runs this once
// against the checkout in SHOTS_CHECKOUT, a worktree of the base, for the
// before shots and once against this checkout for the after shots. The server
// builds from that checkout; the spec always comes from this one.
// playwright.config.ts ignores e2e/shots/, so a normal E2E run never selects it.
const checkout = process.env.SHOTS_CHECKOUT || "."

const viewport = {
	deviceScaleFactor: 2,
	isMobile: false,
	hasTouch: false,
	colorScheme: process.env.SHOTS_SCHEME === "light" ? "light" : "dark",
} as const

export default defineConfig({
	testDir: "./e2e/shots",
	globalSetup: "./e2e/shots/global-setup.ts",
	reporter: "list",
	use: { baseURL },
	projects: [
		{
			name: "desktop",
			use: {
				...devices["Desktop Chrome"],
				...viewport,
				viewport: { width: 1280, height: 800 },
			},
		},
		// Under the 400px container queries that stack list rows
		{
			name: "narrow",
			use: {
				...devices["Desktop Chrome"],
				...viewport,
				viewport: { width: 375, height: 800 },
			},
		},
	],
	webServer: {
		command: "go build -o tmp/e2e-server . && exec ./tmp/e2e-server",
		cwd: checkout,
		url: `${baseURL}/health`,
		env: {
			PORT: String(port),
			DATABASE_URL: databaseURL,
			ADMIN_SECRET: adminSecret,
			APP_ENV: "development",
			TMDB_BASE_URL: tmdbBaseURL,
			TMDB_API_KEY: "e2e",
		},
		timeout: 120_000,
	},
})
