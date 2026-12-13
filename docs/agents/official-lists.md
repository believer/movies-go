# Official lists

Each official list (`GLOSSARY.md`) is a file in `services/lists/`, embedded in the binary. `cmd/sync-lists` makes the database match the files. Lists are data, not schema, so they don't go through migrations.

## The file

`services/lists/<slug>.txt`. The filename is the list's slug, which identifies it in the database and in its URL, so renaming a file creates a new list.

```
name: The 100 Best Movies of the 21st Century
description: More than 500 influential directors, actors and other notable names voted.
source: New York Times

tt6751668 # Parasite (2019)
238 # The Godfather (1972)
```

- The header has `name`, `source` and an optional `description`, then a blank line.
- A list that isn't a ranking, such as a book's checklist, adds `ranked: no`. Its movies are stored without a rank, the list page shows them in year order without numbers, and it has no `=` or `-` lines: leave a movie intake can't add as a comment instead.
- Then one movie per line, in rank order: an IMDb ID (`tt…`) or a TMDB ID (digits). The two can be mixed. A movie's rank is its place in the file.
- A line starting with `=` ties with the line above and gets its rank, as polls publish ties: two movies tied at 21 are followed by 23.
- A `-` in place of an ID keeps a place in the ranking for an entry movie intake can't add, such as a TV series, so the ranks below it stay as published. Say why in its comment.
- `#` starts a comment. Put the title and year after each ID, so a reviewer can check the list against its source.
- Take IDs from a primary source: the publisher's list, or a Letterboxd export of it. Spot-check the count, the first and last ten entries and a sample in between against the source.

## Adding or updating a list

1. Add or edit the file. For a list that's republished, such as TSPDT's yearly ranking, replace its IDs in the same file and update the edition in the description. Keeping the file, and so the slug, updates the list in place: its URL stays, and the sync reports the movies that entered, left or moved.
2. Dry-run it against a copy of the production backup, migrated by your checkout: `make bench-db` builds one and prints its name (`make db-up` loads the backup). The backup itself lacks any table production hasn't migrated to yet. Use the TMDB key from `.env`:

   ```sh
   DATABASE_URL='postgres://admin:password@localhost:5432/<bench db>?sslmode=disable' TMDB_API_KEY=… go run ./cmd/sync-lists -dry-run -list <slug>
   ```

   It writes nothing, and checks every movie missing from the database on TMDB. It prints the database it runs against, then per list the result: `unchanged (250 movies, all in the database)`, or how the list's movies change: the movies added, removed and reranked by title and rank, and what changed in its name, description or source. In a terminal, a progress bar shows each movie it would add while it checks. A last line totals the lists. IDs TMDB doesn't know are printed and make it exit 1. Paste the output into the PR.
3. To see a real sync, run it again on the copy without `-dry-run`.

Once the PR merges and deploys, the maintainer runs the sync on production with `make prod-sync SYNC='sync-lists -list <slug>'`, on a temporary Machine beside the database (see the `Makefile`). Agents never run it, and never point `DATABASE_URL` at production.

## What a sync does

- Looks up the list's movies in the database in one query, and adds each missing one with movie intake, which fetches it from TMDB.
- Creates the list, or updates its name, description and source, keeping its ID.
- Adds, removes and reranks the list's movies in one transaction, touching only the movies that changed. Running it again changes nothing.
- Leaves out IDs TMDB doesn't know, and exits 1 at the end. The other movies keep the ranks from their place in the file.
- Fails on two IDs for the same movie, such as its IMDb and TMDB ID, before writing the list.

Without `-list` it syncs every file. It never deletes a list whose file was removed: delete that row by hand.
