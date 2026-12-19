# Awards

The Academy Awards, Golden Globes, BAFTAs, Guldbagge Awards and the top prizes of the Cannes, Venice and Berlin film festivals live in CSV files in `services/awards/`, embedded in the binary: `oscars.csv`, `golden-globes.csv`, `baftas.csv`, `guldbagge.csv`, `cannes.csv`, `venice.csv` and `berlin.csv`. Movie intake adds a movie's awards from them. `cmd/sync-awards` adds them to the movies already in the diary, after a ceremony's nominations or wins go into a file.

## The files

```
Year,CanonicalCategory,Category,Film,FilmId,Nominees,Winner,Detail
2023,MUSIC (Original Song),Music (Original Song),Barbie,tt1517268,"Billie Eilish, Finneas O'Connell",TRUE,What Was I Made For?
```

- A row per movie and category, and per song for Original Song. `golden-globes.csv` has `Year,Category,Film,FilmId,Nominees,Winner,Detail`, and the other files `Year,Category,Film,FilmId,Nominees,Winner`.
- `FilmId` is the movie's IMDb ID. A row without one is never added. Pre-2022 BAFTA rows got theirs from Wikidata's IMDb IDs and the diary; the rows still without one are films that Wikidata doesn't match and the diary doesn't have, so they can't show up until one is filled in.
- `Year` is the movies' year for the Academy Awards (2025 for the ceremony in March 2026) and the ceremony's year for the Golden Globes (2026 for the ceremony in January 2026), the BAFTAs (2026 for the ceremony in February 2026) and the Guldbagge Awards (2026 for the ceremony in January 2026, Guldbaggegalan 2026).
- `Category` is the award's name. Copy it from the ceremony's earlier rows, since the Academy Award categories that name people are matched by name.
- `Nominees` separates names with a comma and a space. An award that names people goes to each nominee among the movie's people: a person whose name is the nominee's, ignoring case, or else one whose name contains it, the earliest added of several. A nominee who isn't among them gets no award, but a row without nominees goes to the movie, with no person.
- `Winner` is `TRUE` for a win, and `FALSE` or empty otherwise. The Golden Globes file uses `FALSE` for nominations.
- Academy Awards for acting, directing, cinematography, film editing, original score and writing name people. The rest go to the movie, and Original Song keeps the song from `Detail`. BAFTAs name people, so Best Film goes to the producers among the movie's people; a BAFTA row without nominees goes to the movie.
- Golden Globes for acting, directing, screenplay and original score name people. Best Motion Picture (Drama, Musical or Comedy, Animated and Non-English Language) goes to the movie, and Original Song keeps the song in `Detail`. The file keeps only the film categories: the television ones and honorary awards such as the Cecil B. DeMille Award are left out. Its rows come from English Wikipedia's ceremony pages, with IMDb IDs from Wikidata, and the categories keep today's names: Foreign Language Film is Non-English Language, and the Actor and Actress categories are "Best Actor – Drama" and the like. The early ceremonies list only their winners, and several films could share an award: two Musical or Comedy winners in 1959–1963, one per genre, and several Foreign Film winners in most years until 1973. The English-language foreign film award is left out.
- Guldbagge Awards for acting, directing, cinematography, editing, original score and screenplay name people, and Best Film, Best Foreign Film, Best Documentary Feature and the Audience Award go to the movie. The file keeps only these categories: the others, such as costume or sound, go to people the diary doesn't credit. Its rows come from Swedish Wikipedia's Guldbaggegalan pages, with the Swedish categories in English and the films' IMDb IDs from Wikidata. 1971 and 1984 had no ceremony.
- A festival's rows are the films in its main competition, with its top prize's winners. `Category` names the prize as it was called that year. It goes to the movie, and pages show a nomination as "In competition". `Year` is the festival's year. The rows come from English Wikipedia's yearly festival pages, with IMDb IDs from Wikidata.
  - Cannes: the Palme d'Or, and the Grand Prix du Festival in 1946–1954 and 1964–1974. 1948 and 1950 had no festival, 1947 no top prize, 1968 was called off before its awards, and 2020 had no competition.
  - Venice: the Golden Lion, and the International Grand Prize in 1947–1948. The file starts in 1947, leaving out the prewar Mussolini Cup. No Golden Lion was given in 1953 and 1956, and 1969–1979 had no competition.
  - Berlin: the Golden Bear, from 1951. 1951 gave one per genre, and only the feature films' are kept. 1970 was called off before its awards.

## Updating a file

1. Add the ceremony's rows when the nominations are announced, and set `Winner` to `TRUE` on the winning rows after the ceremony. Check each new `FilmId` against its film, on Wikidata or IMDb.
2. `go test ./services/awards -run TestFiles -short` checks every file without a database: its header, `FilmId` and `Winner`, nominees split on something other than `, ` or cut at a name's `, Jr.`, a `FilmId` that names two films, and repeated rows.
3. Dry-run the sync against a copy of the production backup, migrated by your checkout: `make bench-db` builds one and prints its name (`make db-up` loads the backup). The backup itself lacks any table production hasn't migrated to yet.

   ```sh
   DATABASE_URL='postgres://admin:password@localhost:5432/<bench db>?sslmode=disable' go run ./cmd/sync-awards -dry-run
   ```

   It adds the awards in a transaction it rolls back, so it writes nothing. It prints the database it runs against, then per ceremony how many of the file's rows have their movie in the database, and how many awards would be added and updated: `would change 0 added, 18 updated`, or `unchanged`. Under a change it lists the awards per movie, and for an update what changed (the winner, or the person the award now names). A last line says the transaction rolled back, or committed without `-dry-run`. In a terminal, a progress bar shows the rows checked so far. Paste the output into the PR.
4. To see a real sync, run it again on the copy without `-dry-run`. A second run prints `unchanged` for every ceremony.
5. When only one file changed, add `-only oscars`, `-only golden-globes`, `-only baftas`, `-only guldbagge`, `-only cannes`, `-only venice` or `-only berlin` (comma separated for several) to sync just that ceremony. The others print `skipped` and aren't read. An unknown name is an error, and nothing is written.

Once the PR merges and deploys, the maintainer runs the sync on production with `make prod-sync SYNC='sync-awards'`, on a temporary Machine beside the database (see the `Makefile`). Agents never run it, and never point `DATABASE_URL` at production.

## What a sync does

- Reads the IMDb IDs of the movies in the database once, then adds the awards of every row whose `FilmId` is one of them, as movie intake does for one movie, in one transaction.
- Updates an award's winner and person when they change, and leaves the rest untouched. Running it again changes nothing.
- Never removes an award. Delete an award whose row left a file by hand.
