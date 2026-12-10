import { tmdbPort } from "../env"
import { startTmdbStub } from "../tmdb/stub"

/* The TMDB stub, as in e2e/global-setup.ts. shots.sh builds the database
 * before the server starts, from the checkout being shot. */
export default async function globalSetup() {
	const stub = await startTmdbStub(tmdbPort)

	return () => new Promise<void>((resolve) => stub.close(() => resolve()))
}
