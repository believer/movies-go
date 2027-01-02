package awards

import (
	"bytes"
	"database/sql"
	"embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"
)

// files holds the ceremonies' CSVs, so the binary needs no files beside it to
// add awards.
//
//go:embed oscars.csv golden-globes.csv baftas.csv guldbagge.csv cannes.csv venice.csv berlin.csv
var files embed.FS

// Add adds every ceremony's awards for the movie with the IMDb ID id.
func Add(tx *sqlx.Tx, id string) error {
	if id == "" {
		return nil
	}

	var title string

	if err := tx.Get(&title, `SELECT title FROM movie WHERE imdb_id = $1`, id); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}

	titles := map[string]string{id: title}

	for _, c := range ceremonies {
		if _, err := c.add(tx, titles, nil); err != nil {
			return fmt.Errorf("add %s: %w", c.name, err)
		}
	}

	return nil
}

// A ceremony's nominations are in a CSV file with a row per movie and
// category, and its awards are stored with its award type.
type ceremony struct {
	// key names the ceremony when picking which to sync
	key       string
	name      string
	file      string
	awardType string
	// personCategories names the categories whose awards go to the nominees
	// among the movie's people, rather than to the movie. allPeople applies
	// that rule to every category.
	personCategories map[string]bool
	allPeople        bool
	// songCategory names the category whose award goes to the movie with the
	// song in the CSV's Detail
	songCategory string
	// matchTitle also finds the movie by its title, released the year
	// before the award's year
	matchTitle bool
}

func (c ceremony) namesPeople(category string) bool {
	return c.allPeople || c.personCategories[category]
}

// film is a movie as the CSV rows name it. A film's rows find the same
// movie, so it is looked up once.
type film struct{ id, title, year string }

// add adds the ceremony's awards for the movies with the IMDb IDs in titles,
// which holds their titles. progress may be nil.
func (c ceremony) add(tx *sqlx.Tx, titles map[string]string, progress Progress) (Report, error) {
	report := Report{Ceremony: c.name}
	data, err := files.ReadFile(c.file)

	if err != nil {
		return report, err
	}

	csvReader := csv.NewReader(bytes.NewReader(data))
	headers, err := csvReader.Read()

	if err != nil {
		return report, fmt.Errorf("read %s: %w", c.file, err)
	}

	// Gather indexes to headers for easier mapping
	fields := make(map[string]int)
	for i, name := range headers {
		fields[name] = i
	}

	var knownTitles map[string]bool
	if c.matchTitle {
		knownTitles = make(map[string]bool, len(titles))
		for _, title := range titles {
			if title != "" {
				knownTitles[strings.ToLower(title)] = true
			}
		}
	}

	// The rows are read up front, so progress knows how many there are
	var rows [][]string

	for {
		r, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return report, fmt.Errorf("read %s: %w", c.file, err)
		}

		_, byID := titles[r[fields["FilmId"]]]
		byTitle := c.matchTitle && knownTitles[strings.ToLower(r[fields["Film"]])]
		if byID || byTitle {
			rows = append(rows, r)
		}
	}

	if progress == nil {
		progress = func(Report, int) {}
	}

	progress(report, len(rows))
	movies := map[film]string{}

	for _, r := range rows {
		row := func(field string) string { return r[fields[field]] }

		if err := c.addRow(tx, &report, titles, row, movies); err != nil {
			return report, err
		}

		report.Checked++
		progress(report, len(rows))
	}

	return report, nil
}

// addRow adds the awards in a CSV row, whose fields row returns, and counts
// them in report. titles holds the titles of the movies in the database, and
// movies the films already looked up.
func (c ceremony) addRow(tx *sqlx.Tx, report *Report, titles map[string]string, row func(field string) string, movies map[film]string) error {
	year := row("Year")
	category := row("Category")
	winner := row("Winner") == "TRUE"

	f := film{row("FilmId"), row("Film"), year}
	imdbID, ok := movies[f]

	if !ok {
		var err error
		imdbID, err = c.findMovie(tx, f.id, f.title, f.year)

		if err != nil {
			return err
		}

		movies[f] = imdbID
	}

	// We can only add where movie exists in database and is in titles,
	// otherwise we get a violation on the foreign key to the movie table
	// or add awards to another movie during single-movie intake
	if _, ok := titles[imdbID]; imdbID == "" || !ok {
		return nil
	}

	nominees := row("Nominees")

	switch {
	case c.namesPeople(category) && strings.TrimSpace(nominees) != "":
		for n := range strings.SplitSeq(nominees, ", ") {
			// An empty nominee would match every one of the movie's people
			if n == "" {
				continue
			}

			personID, err := findPerson(tx, imdbID, n)
			if err != nil {
				return err
			}
			if personID == 0 {
				continue
			}

			err = upsert(
				tx, report, c.change(titles[imdbID], year, category, n, winner),
				category, imdbID, winner, year,
				sql.NullString{String: n, Valid: true},
				sql.NullInt64{Int64: int64(personID), Valid: true},
				sql.NullString{},
				c.awardType,
			)
			if err != nil {
				return fmt.Errorf("add %s %s to %s: %w", year, category, n, err)
			}

			slog.Debug("Added award", "type", c.awardType, "category", category, "person", n)
		}
	case c.songCategory != "" && category == c.songCategory:
		detail := row("Detail")

		err := upsert(
			tx, report, c.change(titles[imdbID], year, category, detail, winner),
			category, imdbID, winner, year,
			sql.NullString{},
			sql.NullInt64{},
			sql.NullString{String: detail, Valid: true},
			c.awardType,
		)
		if err != nil {
			return fmt.Errorf("add %s %s for %s: %w", year, category, detail, err)
		}

		slog.Debug("Added award", "type", c.awardType, "category", category, "detail", detail)
	default:
		err := upsert(
			tx, report, c.change(titles[imdbID], year, category, "", winner),
			category, imdbID, winner, year,
			sql.NullString{},
			sql.NullInt64{},
			sql.NullString{},
			c.awardType,
		)
		if err != nil {
			return fmt.Errorf("add %s %s: %w", year, category, err)
		}

		slog.Debug("Added award", "type", c.awardType, "category", category, "imdb_id", imdbID)
	}

	return nil
}

// change starts the Change for an award, with the person or song it names,
// for upsert to finish.
func (c ceremony) change(movie, year, category, subject string, winner bool) Change {
	award := year + " " + category

	if subject != "" {
		award += ": " + subject
	}

	return Change{Movie: movie, Award: award, Winner: winner}
}

// upsert inserts or updates an award and counts the change in report.
// xmax is 0 on a row the upsert added and set on one it updated. An award it
// leaves as it was returns no row.
func upsert(
	tx *sqlx.Tx,
	report *Report,
	change Change,
	category, imdbID string,
	winner bool,
	year string,
	person sql.NullString,
	personID sql.NullInt64,
	detail sql.NullString,
	awardType string,
) error {
	var stored struct {
		Added     bool          `db:"added"`
		WasWinner sql.NullBool  `db:"was_winner"`
		WasPerson sql.NullInt64 `db:"was_person"`
	}

	err := tx.Get(&stored, `
		WITH old AS (
		    SELECT winner, person_id FROM award
		    WHERE (type, imdb_id, name, YEAR, person, detail) IS NOT DISTINCT FROM ($8, $2, $1, $4, $5::text, $7::text)
		)
		INSERT INTO award (name, imdb_id, winner, YEAR, person, person_id, detail, type)
		    VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (type, imdb_id, name, YEAR, person, detail)
		    DO UPDATE SET
		        winner = excluded.winner,
		        person_id = excluded.person_id
		    WHERE (award.winner, award.person_id) IS DISTINCT FROM (excluded.winner, excluded.person_id)
		RETURNING xmax = 0 AS added, (SELECT winner FROM old) AS was_winner, (SELECT person_id FROM old) AS was_person
	`, category, imdbID, winner, year, person, personID, detail, awardType)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case stored.Added:
		report.Added++
		change.Added = true
	default:
		report.Updated++

		if stored.WasWinner.Valid && stored.WasWinner.Bool != change.Winner {
			change.Updates = append(change.Updates, fmt.Sprintf("winner: %s → %s", yesNo(stored.WasWinner.Bool), yesNo(change.Winner)))
		}

		if personID.Valid && personID.Int64 != stored.WasPerson.Int64 {
			change.Updates = append(change.Updates, "person: linked to the movie's person")
		}
	}

	report.Changes = append(report.Changes, change)

	return nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

// findMovie returns the IMDb ID of the movie in the database with the IMDb ID
// id or, if the ceremony matches titles, with the title, released the year
// before year. It returns "" if there is none.
func (c ceremony) findMovie(tx *sqlx.Tx, id string, title string, year string) (string, error) {
	var imdbID string

	if !c.matchTitle {
		if id == "" {
			return "", nil
		}

		err := tx.Get(&imdbID, `SELECT imdb_id FROM movie WHERE imdb_id = $1`, id)

		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}

		return imdbID, err
	}

	yearAsInt, err := strconv.Atoi(year)

	if err != nil {
		slog.Error("Could not parse award year", "type", c.awardType, "year", year)
		return "", nil
	}

	err = tx.Get(&imdbID, `
SELECT
    imdb_id
FROM
    movie
WHERE
    imdb_id <> ''
    AND (imdb_id = $1
        OR ($2 <> ''
            AND LOWER(title) = LOWER($2)
            AND EXTRACT(year FROM release_date) = $3))
ORDER BY
    imdb_id = $1 DESC,
    id
LIMIT 1
		`, id, title, yearAsInt-1)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	return imdbID, err
}

// likeEscaper escapes the characters a LIKE pattern treats as wildcards or
// its escape
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// findPerson returns the ID of a person among the movie's people whose name
// is name, ignoring case, or else contains it, or 0 if there is none. Ties go
// to the lowest ID, so every sync picks the same person.
func findPerson(tx *sqlx.Tx, imdbID string, name string) (int, error) {
	var id int

	err := tx.Get(&id, `
		SELECT
		    p.id
		FROM
		    movie m
		    INNER JOIN movie_person mp ON mp.movie_id = m.id
		    INNER JOIN person p ON p.id = mp.person_id
		WHERE
		    m.imdb_id = $1
		    AND p."name" ILIKE '%' || $2 || '%'
		ORDER BY
		    p."name" ILIKE $2 DESC,
		    p.id
		LIMIT 1
		`, imdbID, likeEscaper.Replace(name))

	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return id, err
}
