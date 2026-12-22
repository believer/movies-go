// Package importer imports a diary from another service's export, such as
// IMDb's ratings CSV or a Letterboxd export zip.
package importer

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Source string

const (
	SourceIMDb       Source = "imdb"
	SourceLetterboxd Source = "letterboxd"
)

var ErrUnknownSource = errors.New("unknown import source")

// InvalidExportError is an export file importer.Parse couldn't read. Its
// Reason is safe to show the user.
type InvalidExportError struct {
	Reason string
}

func (e InvalidExportError) Error() string {
	return e.Reason
}

// ParseSource reads the source selector's value.
func ParseSource(value string) (Source, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "imdb":
		return SourceIMDb, nil
	case "letterboxd":
		return SourceLetterboxd, nil
	}

	return "", ErrUnknownSource
}

// Item is one Watch to log from an import, with the Rating and Review the
// export has for its movie. WatchedOn is a date at midnight UTC.
type Item struct {
	Title     string
	Year      int
	ImdbID    string
	WatchedOn time.Time
	// ApproximateDate is set when WatchedOn is the day the export rated or
	// listed the movie rather than a day it was watched. Any Watch of the
	// movie then counts as this one.
	ApproximateDate bool
	Rating          int
	Review          string
}

// Parsed is the watches an export holds, in the order to log them, and how
// many rows it had that aren't movies.
type Parsed struct {
	Items   []Item
	Skipped int
}

// Parse reads an export of source into the watches to log.
func Parse(source Source, data []byte) (Parsed, error) {
	switch source {
	case SourceIMDb:
		return parseIMDb(data)
	case SourceLetterboxd:
		return parseLetterboxd(data)
	default:
		return Parsed{}, ErrUnknownSource
	}
}

// MaxExportBytes is the largest export file an import reads.
const MaxExportBytes = 16 << 20

// maxUnzippedBytes is the largest CSV a Letterboxd zip may unpack to, so a
// small zip can't expand without limit.
const maxUnzippedBytes = 32 << 20

type csvTable struct {
	columns map[string]bool
	rows    []map[string]string
}

// readTable reads a CSV whose first row names its columns, ignoring case,
// surrounding space and a UTF-8 BOM. Rows may be shorter or longer than the
// header, as exports add columns over time.
func readTable(data []byte) (csvTable, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	header, err := r.Read()

	if errors.Is(err, io.EOF) {
		return csvTable{}, errors.New("the file is empty")
	}

	if err != nil {
		return csvTable{}, err
	}

	names := make([]string, len(header))
	columns := make(map[string]bool, len(header))

	for i, name := range header {
		if i == 0 {
			name = strings.TrimPrefix(name, "\ufeff")
		}

		name = strings.ToLower(strings.TrimSpace(name))
		names[i] = name
		columns[name] = true
	}

	t := csvTable{columns: columns}

	for {
		record, err := r.Read()

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return csvTable{}, err
		}

		row := make(map[string]string, len(names))

		for i, value := range record {
			if i < len(names) && names[i] != "" {
				row[names[i]] = value
			}
		}

		t.rows = append(t.rows, row)
	}

	return t, nil
}

// field returns the first of a row's columns keys that isn't blank.
func field(row map[string]string, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(row[key]); v != "" {
			return v
		}
	}

	return ""
}

func parseYear(value string) int {
	year, err := strconv.Atoi(strings.TrimSpace(value))

	if err != nil || year < 1000 || year > 9999 {
		return 0
	}

	return year
}

// parseDate reads a date from an export and returns it at midnight UTC.
func parseDate(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)

	if value == "" {
		return time.Time{}, false
	}

	for _, layout := range []string{
		"2006-01-02",
		"2006-1-2",
		"2006-01-02 15:04:05",
		time.RFC3339,
	} {
		parsed, err := time.Parse(layout, value)

		if err == nil {
			return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), true
		}
	}

	return time.Time{}, false
}

// parseIMDbRating reads a Rating from 1 to 10, or zero when there is none or
// it isn't one.
func parseIMDbRating(value string) int {
	rating, err := strconv.Atoi(strings.TrimSpace(value))

	if err != nil {
		return 0
	}

	return validRating(rating)
}

// parseLetterboxdRating turns Letterboxd's half stars, 0.5 to 5, into a
// Rating from 1 to 10.
func parseLetterboxdRating(value string) int {
	value = strings.TrimSpace(value)

	if value == "" {
		return 0
	}

	stars, err := strconv.ParseFloat(value, 64)

	if err != nil || stars <= 0 {
		return 0
	}

	return validRating(int(math.Round(stars * 2)))
}

// validRating returns rating when it is a Rating from 1 to 10, otherwise
// zero.
func validRating(rating int) int {
	if rating < 1 || rating > 10 {
		return 0
	}

	return rating
}

// importableType reports whether an IMDb title type is a film the diary can
// hold. Episodes, series, games and podcasts aren't movies.
func importableType(titleType string) bool {
	switch strings.ToLower(strings.TrimSpace(titleType)) {
	case "", "movie", "tv movie", "tv special", "short", "tv short", "video":
		return true
	default:
		return false
	}
}

func parseIMDb(data []byte) (Parsed, error) {
	t, err := readTable(data)

	if err != nil || !t.columns["const"] || !t.columns["date rated"] {
		return Parsed{}, InvalidExportError{Reason: "That isn't an IMDb ratings export"}
	}

	var parsed Parsed

	for _, row := range t.rows {
		imdbID := field(row, "const")

		if !strings.HasPrefix(imdbID, "tt") || !importableType(field(row, "title type")) {
			parsed.Skipped++
			continue
		}

		watchedOn, ok := parseDate(field(row, "date rated"))

		if !ok {
			parsed.Skipped++
			continue
		}

		// IMDb only has the day the movie was rated
		parsed.Items = append(parsed.Items, Item{
			Title:           field(row, "title"),
			Year:            parseYear(field(row, "year")),
			ImdbID:          imdbID,
			WatchedOn:       watchedOn,
			ApproximateDate: true,
			Rating:          parseIMDbRating(field(row, "your rating")),
		})
	}

	return parsed, nil
}

type letterboxdFilm struct {
	title     string
	year      int
	fromDiary bool
	// watches maps each day the film was watched to whether that day is
	// approximate
	watches    map[string]letterboxdWatch
	rating     int
	ratingDate time.Time
	review     string
	reviewDate time.Time
}

type letterboxdWatch struct {
	date        time.Time
	approximate bool
}

func (f *letterboxdFilm) addWatch(date time.Time, approximate bool) {
	key := date.Format("2006-01-02")

	if existing, ok := f.watches[key]; !ok || (existing.approximate && !approximate) {
		f.watches[key] = letterboxdWatch{date: date, approximate: approximate}
	}
}

func (f *letterboxdFilm) setRating(rating int, date time.Time) {
	if rating == 0 {
		return
	}

	if f.rating == 0 || !date.Before(f.ratingDate) {
		f.rating = rating
		f.ratingDate = date
	}
}

func (f *letterboxdFilm) setReview(review string, date time.Time) {
	if strings.TrimSpace(review) == "" {
		return
	}

	if f.review == "" || !date.Before(f.reviewDate) {
		f.review = review
		f.reviewDate = date
	}
}

// removedEntries reports whether a folder in a Letterboxd export holds
// entries the user deleted from their diary, or ones left without a film.
func removedEntries(dir string) bool {
	for _, segment := range strings.Split(strings.ToLower(dir), "/") {
		if segment == "deleted" || segment == "orphaned" {
			return true
		}
	}

	return false
}

// readLetterboxdTables reads the CSVs of a Letterboxd export that hold
// Watches, Ratings and Reviews. A file nearer the zip's root wins over one
// of the same name deeper in, so a zip of the export's folder reads too.
func readLetterboxdTables(data []byte) (map[string]csvTable, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

	if err != nil {
		return nil, InvalidExportError{Reason: "That isn't a Letterboxd export zip"}
	}

	tables := map[string]csvTable{}
	depths := map[string]int{}
	wanted := map[string]bool{"diary.csv": true, "watched.csv": true, "ratings.csv": true, "reviews.csv": true}

	for _, f := range zr.File {
		dir, base := path.Split(f.Name)
		name := strings.ToLower(base)
		depth := strings.Count(f.Name, "/")

		if f.FileInfo().IsDir() || !wanted[name] || removedEntries(dir) {
			continue
		}

		if shallower, ok := depths[name]; ok && shallower <= depth {
			continue
		}

		rc, err := f.Open()

		if err != nil {
			return nil, InvalidExportError{Reason: fmt.Sprintf("We couldn't read %s", name)}
		}

		content, err := io.ReadAll(io.LimitReader(rc, maxUnzippedBytes+1))
		_ = rc.Close()

		if err != nil {
			return nil, InvalidExportError{Reason: fmt.Sprintf("We couldn't read %s", name)}
		}

		if len(content) > maxUnzippedBytes {
			return nil, InvalidExportError{Reason: fmt.Sprintf("%s is too large to import", name)}
		}

		t, err := readTable(content)

		if err != nil {
			return nil, InvalidExportError{Reason: fmt.Sprintf("We couldn't read %s", name)}
		}

		tables[name] = t
		depths[name] = depth
	}

	if len(tables) == 0 {
		return nil, InvalidExportError{Reason: "That Letterboxd export has no diary, watched, ratings or reviews file"}
	}

	return tables, nil
}

func parseLetterboxd(data []byte) (Parsed, error) {
	tables, err := readLetterboxdTables(data)

	if err != nil {
		return Parsed{}, err
	}

	films := map[string]*letterboxdFilm{}
	skipped := 0

	// eachRow calls fn with the film and date of each row of a file, and
	// counts a row without a name or a date as skipped
	eachRow := func(file string, dateColumns []string, fn func(film *letterboxdFilm, row map[string]string, date time.Time)) {
		for _, row := range tables[file].rows {
			name := field(row, "name", "title")
			year := parseYear(field(row, "year"))
			date, ok := parseDate(field(row, dateColumns...))

			if name == "" || !ok {
				skipped++
				continue
			}

			// A diary entry's and a review's Letterboxd URI link to the
			// entry, not the film, so the film is its name and year
			key := fmt.Sprintf("%s|%d", strings.ToLower(name), year)
			film := films[key]

			if film == nil {
				film = &letterboxdFilm{title: name, year: year, watches: map[string]letterboxdWatch{}}
				films[key] = film
			}

			fn(film, row, date)
		}
	}

	eachRow("diary.csv", []string{"watched date", "date"}, func(film *letterboxdFilm, row map[string]string, date time.Time) {
		film.fromDiary = true
		film.addWatch(date, field(row, "watched date") == "")
		film.setRating(parseLetterboxdRating(field(row, "rating")), date)
	})

	// The diary holds a film's Watches with their details; watched.csv only
	// names the film, on the day it was marked watched
	eachRow("watched.csv", []string{"date"}, func(film *letterboxdFilm, _ map[string]string, date time.Time) {
		if !film.fromDiary {
			film.addWatch(date, true)
		}
	})

	eachRow("ratings.csv", []string{"date"}, func(film *letterboxdFilm, row map[string]string, date time.Time) {
		rating := parseLetterboxdRating(field(row, "rating"))

		if rating == 0 {
			return
		}

		film.setRating(rating, date)

		// A rated film is one watched, even when watched.csv isn't in the
		// export
		if len(film.watches) == 0 {
			film.addWatch(date, true)
		}
	})

	eachRow("reviews.csv", []string{"watched date", "date"}, func(film *letterboxdFilm, row map[string]string, date time.Time) {
		film.setRating(parseLetterboxdRating(field(row, "rating")), date)
		film.setReview(field(row, "review", "content"), date)

		if len(film.watches) == 0 {
			film.addWatch(date, field(row, "watched date") == "")
		}
	})

	items := []Item{}

	for _, film := range films {
		watches := make([]letterboxdWatch, 0, len(film.watches))

		for _, w := range film.watches {
			watches = append(watches, w)
		}

		sort.Slice(watches, func(i, j int) bool {
			return watches[i].date.Before(watches[j].date)
		})

		for i, w := range watches {
			item := Item{Title: film.title, Year: film.year, WatchedOn: w.date, ApproximateDate: w.approximate}

			// The film's Rating and Review belong to its latest Watch, and
			// only once however many times it was watched
			if i == len(watches)-1 {
				item.Rating = film.rating
				item.Review = film.review
			}

			items = append(items, item)
		}
	}

	// A film is its name and year, so the sort ends on a unique key
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]

		if !a.WatchedOn.Equal(b.WatchedOn) {
			return a.WatchedOn.Before(b.WatchedOn)
		}

		if !strings.EqualFold(a.Title, b.Title) {
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		}

		return a.Year < b.Year
	})

	return Parsed{Skipped: skipped, Items: items}, nil
}
