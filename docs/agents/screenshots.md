# PR screenshots

A PR whose change shows on a page carries screenshots in a table, so the sides line up: before and after when it changes what a page shows, after alone when it adds something new.

1. Shoot each changed section: `make shots SHOTS='/movie/the-dark-knight-2#Cast, /stats' E2E_PORT=<free port>`. A page is `<path>#<section title>`, or `<path>` alone for the whole page. Each is shot at desktop and narrow widths in the dark color scheme, before on `origin/main` and after on this checkout.
   - `BASE=` shoots after alone. `SCHEME=light` shoots the light scheme, for a change to colors. `LOGIN=1` shoots logged in as the seed's admin, for what only a user sees, such as Watched rows and their buttons.
   - Before uses this checkout's seed while the schema matches `origin/main`'s, so rows the change adds to `db/seed.sql` to show itself off appear on both sides.
2. Put the table it prints in the PR body file, and attach every PNG it names: `gh pr create|edit --body-file <file> --attach <png> --attach <png>...`. gh uploads them and rewrites the local paths in place.
   - To refresh one screenshot on an existing PR without re-uploading the rest, read the live body (`gh pr view <n> --json body --jq .body`), replace only the changed rows' image paths, and pass only those PNGs to `--attach`.
