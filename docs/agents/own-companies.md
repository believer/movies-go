# Own companies

An Own company (`GLOSSARY.md`) comes from Wikidata: a company with a TMDB company ID (P11806) founded by (P112) or owned by (P127) a person with a TMDB person ID (P4985). The pairs live in `services/owncompany/own-companies.txt`, embedded in the binary, and `cmd/sync-own-companies` makes the `own_company` table match the file. The app never calls Wikidata.

Pairs are keyed by TMDB IDs, not rows. A pair shows up as soon as movie intake adds its person and company, without another sync, and the file holds pairs whose person or company the diary doesn't have yet.

## Refreshing the file

1. Regenerate it from the repo root: `go run ./cmd/sync-own-companies -fetch`. Don't edit it by hand: the next fetch overwrites it.
2. Review the diff. Each line is `<person> <company> <founded|owned|founded,owned> # <person name>, <company name>`. A name that is a Q-ID has no English label on Wikidata.
3. Dry-run it against the production backup in `postgres_local` (`make db-up` loads it):

   ```sh
   DATABASE_URL='postgres://admin:password@localhost:5432/movies?sslmode=disable' go run ./cmd/sync-own-companies -dry-run
   ```

   It prints how many pairs would be added, updated and removed. Paste the output into the PR.

The maintainer runs the sync against production after the PR merges. Agents never point `DATABASE_URL` at production.

## Fixing a wrong pair

Fix it on Wikidata, then refresh the file. A pair Wikidata has wrong stays wrong in the file until Wikidata changes.
