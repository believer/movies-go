# Coding standards

Judgement calls for review. Anything a tool can check belongs in `make check` instead.

## SQL

- **Deterministic order.** A query that feeds a user-visible list ends its `ORDER BY` with a unique key, usually the row id. Ties then resolve the same way on every load and at any `LIMIT` cutoff. A `UNION` orders its own result: its branches' order doesn't survive it. `TestQueryRules` (`db/query_rules_test.go`) checks queries with a `LIMIT` or `OFFSET` and unions of ordered branches, so review the rest.
- **Latest rating.** A user can rate a movie again, and the latest rating counts (`GLOSSARY.md`). Read ratings from `latest_rating`, a view with one row per user and movie, and filter it on `user_id`. A plain join on `rating` returns one row per rating, so only writes use the table. `TestQueryRules` catches reads of the table, so review the `user_id` filter.
- **Watched movies.** A user can watch a movie many times, and it counts once. Read whether a user watched a movie from `watched_movie`, a view with one row per user and movie, and filter it on `user_id`. A plain join on `seen` returns one row per Watch, so use the table when the Watches themselves matter (their dates, their count). `TestQueryRules` catches a hand-written distinct over `seen` filtered only on `user_id`, so review plain joins.
- **Scoped to the user.** A query that reads, updates or deletes a user's row by its id (a Watch, Rating, Review, Watchlist entry) also filters on `user_id`, or joins through a row that does. No matching row is a not-found.

## CSS

The stylesheet is built from `styles/`, `components/` and `views/`, and a file's directory decides its cascade layer (`docs/adr/0001-go-builds-the-stylesheet.md`).

- **Beside its one user.** A rule used by one component or view lives in a CSS file beside that component or view.
- **Shared view classes.** A views-layer class used by several views gets its own file in `views/`, named after the class (`views/overview.css`).
- **Shared component classes.** A components-layer class with no component of its own goes in `styles/components.css`.
- **Moves change layers.** Moving a rule between `styles/`, `components/` and `views/` moves it to another layer, so it can win or lose against different rules. The PR says why the new layer is right.
- **Derived offsets.** An offset that lines things up comes from the font (`lh`, `cap`, `text-box`) or a spacing token, so it holds at any font size. A pixel value tuned until it looks right, like `translate: 0 3px`, is a guess that breaks when the font changes. `components/list/list.css`'s `.wrapped` rows are an example.

## Tests

- **Real database for queries.** Test repository queries against the test database with `db/dbtest`, so the SQL itself runs. Mocks stand in for repositories only in handler tests.
- **E2E tests assert on the seed.** Every value an E2E test expects comes from `db/seed.sql`, never from whatever data a database happens to hold. A test that needs more data adds rows to the seed. Assert on fixed past years; check views of the current year for structure only.
- **E2E writes run as a fresh user.** A test that writes uses the `user` fixture from `e2e/fixtures.ts`, so it only changes data of its own and runs in parallel with the rest. Expected values then come from the seed or the test's own setup. Movie intake uses a made-up movie from `e2e/tmdb/fixtures/`, a different one per test.
- **Absence has a presence twin.** A test asserting a locator matches nothing is paired with one where the same locator matches, so a renamed class or a wrong locator fails a test instead of passing silently.
- **Rule out the near miss.** A test of a selection, ordering or merge rule includes data where the plausible wrong rule gives a different answer. For "latest rating wins", make the later rating lower than the earlier one, so "highest rating wins" fails. For an upsert that keeps an existing value, start from a stored value the incoming one would overwrite. For a tiebreak, tie the rows on every other sort key, insert them in reverse id order, and tie more than twice the `LIMIT`: Postgres sorts fewer rows in a way that keeps their input order, which a `GROUP BY` or a view's `DISTINCT ON` has often already put in id order. Remove the tiebreak to see the test fail.
