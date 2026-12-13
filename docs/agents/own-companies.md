# Own companies

An Own company (`GLOSSARY.md`) comes from Wikidata: a company with a TMDB company ID (P11806) founded by (P112) or owned by (P127) a person with a TMDB person ID (P4985). The pairs live in two files in `services/owncompany/`, embedded in the binary: `own-companies.txt`, generated from Wikidata, and `manual.txt`, kept by hand. `cmd/sync-own-companies` makes the `own_company` table match both. The app never calls Wikidata.

Pairs are keyed by TMDB IDs, not rows. A pair shows up as soon as movie intake adds its person and company, without another sync, and the file holds pairs whose person or company the diary doesn't have yet.

## Refreshing the file

1. Regenerate it from the repo root: `go run ./cmd/sync-own-companies -fetch`. Don't edit it by hand: the next fetch overwrites it.
2. Review the diff. Each line is `<person> <company> <founded|owned|founded,owned> # <person name>, <company name>`. A name that is a Q-ID has no English label on Wikidata.
3. Dry-run it against a copy of the production backup, migrated by your checkout: `make bench-db` builds one and prints its name (`make db-up` loads the backup). The backup itself lacks any table production hasn't migrated to yet.

   ```sh
   DATABASE_URL='postgres://admin:password@localhost:5432/<bench db>?sslmode=disable' go run ./cmd/sync-own-companies -dry-run
   ```

   It prints how many pairs would be added, updated and removed, and lists them by person and company, with an updated pair's relation before and after. Paste the output into the PR.

Once the PR merges and deploys, the maintainer runs the sync on production with `make prod-sync SYNC='sync-own-companies'`, on a temporary Machine beside the database (see the `Makefile`). Agents never run it, and never point `DATABASE_URL` at production.

## Adding a pair by hand

Add a pair Wikidata lacks to `manual.txt`, in the same format, grouped under a `# <company>` comment with the person's name after each line. A company is often missing because its Wikidata item has no TMDB company ID, as Syncopy's has none.

- Take both IDs from TMDB, or from `person.original_id` and `production_company.tmdb_id` in the production backup. TMDB can have two companies of the same name, such as Working Title Films 10163 and 221513: add the pair for the one the diary's movies use.
- Check that a name matches the right person: two people can share a name.
- A pair in `manual.txt` replaces the same pair from Wikidata, so it also corrects a wrong relation. It can't remove a pair: fix that on Wikidata, then refresh the file.

Dry-run the sync as above, and paste the output into the PR.
