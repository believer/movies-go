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

// files holds oscars.csv and baftas.csv, so the binary needs no files beside
// it to add awards.
//
//go:embed oscars.csv baftas.csv
var files embed.FS

// A ceremony's nominations are in a CSV file with a row per movie and
// category, and its awards are stored with its award type.
type ceremony struct {
	name      string
	file      string
	awardType string
	// namesPeople reports whether a category's award goes to the nominees
	// among the movie's people, rather than to the movie
	namesPeople func(category string) bool
	// matchTitle also finds the movie by its title, released the year
	// before the award's year
	matchTitle bool
}

// film is a movie as the CSV rows name it. A film's rows find the same
// movie, so it is looked up once.
type film struct{ id, title, year string }

// add adds the ceremony's awards for the movies with the IMDb IDs in ids.
// progress may be nil.
func (c ceremony) add(tx *sqlx.Tx, ids map[string]bool, progress Progress) (Report, error) {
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

		if ids[r[fields["FilmId"]]] {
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

		if err := c.addRow(tx, &report, row, movies); err != nil {
			return report, err
		}

		report.Checked++
		progress(report, len(rows))
	}

	return report, nil
}

// addRow adds the awards in a CSV row, whose fields row returns, and counts
// them in report. movies holds the films already looked up.
func (c ceremony) addRow(tx *sqlx.Tx, report *Report, row func(field string) string, movies map[film]string) error {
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

	// We can only add where movie exists in database, otherwise
	// we get a violation on the foreign key to the movie table
	if imdbID == "" {
		return nil
	}

	switch {
	case c.namesPeople(category):
		for _, n := range strings.Split(row("Nominees"), ", ") {
			personID, err := findPerson(tx, imdbID, n)

			if err != nil {
				return err
			}

			if personID == 0 {
				continue
			}

			err = upsert(tx, report, `
				INSERT INTO award (name, imdb_id, winner, YEAR, person, person_id, type)
				    VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (imdb_id, name, YEAR, person, detail)
				    DO UPDATE SET
				        winner = excluded.winner,
				        name = excluded.name,
				        person_id = excluded.person_id
				    WHERE (award.winner, award.name, award.person_id) IS DISTINCT FROM (excluded.winner, excluded.name, excluded.person_id)
				RETURNING xmax = 0
			`, category, imdbID, winner, year, n, personID, c.awardType)

			if err != nil {
				return fmt.Errorf("add %s %s to %s: %w", year, category, n, err)
			}

			slog.Debug("Added award", "type", c.awardType, "category", category, "person", n)
		}
	case category == "Music (Original Song)":
		detail := row("Detail")

		err := upsert(tx, report, `
			INSERT INTO award (name, imdb_id, winner, YEAR, detail, type)
			    VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (imdb_id, name, YEAR, person, detail)
			    DO UPDATE SET
			        winner = excluded.winner
			    WHERE award.winner <> excluded.winner
			RETURNING xmax = 0
		`, category, imdbID, winner, year, detail, c.awardType)

		if err != nil {
			return fmt.Errorf("add %s %s for %s: %w", year, category, detail, err)
		}

		slog.Debug("Added award", "type", c.awardType, "category", category, "detail", detail)
	default:
		err := upsert(tx, report, `
			INSERT INTO award (name, imdb_id, winner, YEAR, type)
			    VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (imdb_id, name, YEAR, person, detail)
			    DO UPDATE SET
			        winner = excluded.winner
			    WHERE award.winner <> excluded.winner
			RETURNING xmax = 0
		`, category, imdbID, winner, year, c.awardType)

		if err != nil {
			return fmt.Errorf("add %s %s: %w", year, category, err)
		}

		slog.Debug("Added award", "type", c.awardType, "category", category, "imdb_id", imdbID)
	}

	return nil
}

// upsert runs an award upsert that returns xmax = 0, and counts the award in
// report. xmax is 0 on a row the upsert added and set on one it updated. An
// award it leaves as it was returns no row.
func upsert(tx *sqlx.Tx, report *Report, query string, args ...any) error {
	var added bool
	err := tx.Get(&added, query, args...)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case added:
		report.Added++
	default:
		report.Updated++
	}

	return nil
}

// findMovie returns the IMDb ID of the movie in the database with the IMDb ID
// id or, if the ceremony matches titles, with the title, released the year
// before year. It returns "" if there is none.
func (c ceremony) findMovie(tx *sqlx.Tx, id string, title string, year string) (string, error) {
	var imdbID string

	if !c.matchTitle {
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
    imdb_id = $1
    OR (LOWER(title) = LOWER($2)
        AND EXTRACT(year FROM release_date) = $3)
		`, id, title, yearAsInt-1)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	return imdbID, err
}

// findPerson returns the ID of a person among the movie's people whose name
// contains name, or 0 if there is none.
func findPerson(tx *sqlx.Tx, imdbID string, name string) (int, error) {
	var person struct {
		ID   int    `db:"id"`
		Name string `db:"name"`
	}

	err := tx.Get(&person, `
		SELECT
		    p."name",
		    p.id
		FROM
		    movie m
		    INNER JOIN movie_person mp ON mp.movie_id = m.id
		    INNER JOIN person p ON p.id = mp.person_id
		WHERE
		    m.imdb_id = $1
		    AND p."name" ILIKE '%' || $2 || '%'
		`, imdbID, name)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	if person.Name == "" {
		return 0, nil
	}

	return person.ID, nil
}
