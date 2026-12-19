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
	Rating    int
	Review    string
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

const maxCSVBytes = 32 << 20

type table struct {
	columns map[string]bool
	rows    []map[string]string
}

// readTable reads a CSV whose first row names its columns, ignoring case,
// surrounding space and a UTF-8 BOM. Rows may be shorter or longer than the
// header, as exports add columns over time.
func readTable(data []byte) (table, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	header, err := r.Read()

	if errors.Is(err, io.EOF) {
		return table{}, errors.New("the file is empty")
	}

	if err != nil {
		return table{}, err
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

	t := table{columns: columns}

	for {
		record, err := r.Read()

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return table{}, err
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

func value(row map[string]string, keys ...string) string {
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

// parseRating10 reads a Rating from 1 to 10, or zero when there is none or
// it isn't one.
func parseRating10(value string) int {
	value = strings.TrimSpace(value)

	if value == "" {
		return 0
	}

	rating, err := strconv.Atoi(value)

	if err != nil || rating < 1 || rating > 10 {
		return 0
	}

	return rating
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

	rating := int(math.Round(stars * 2))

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
		return Parsed{}, InvalidExportError{Reason: "the file isn't an IMDb ratings export"}
	}

	var parsed Parsed

	for _, row := range t.rows {
		imdbID := value(row, "const")

		if !strings.HasPrefix(imdbID, "tt") || !importableType(value(row, "title type")) {
			parsed.Skipped++
			continue
		}

		watchedOn, ok := parseDate(value(row, "date rated"))

		if !ok {
			parsed.Skipped++
			continue
		}

		parsed.Items = append(parsed.Items, Item{
			Title:     value(row, "title"),
			Year:      parseYear(value(row, "year")),
			ImdbID:    imdbID,
			WatchedOn: watchedOn,
			Rating:    parseRating10(value(row, "your rating")),
		})
	}

	return parsed, nil
}

type letterboxdFilm struct {
	key        string
	title      string
	year       int
	fromDiary  bool
	watches    map[string]time.Time
	rating     int
	ratingDate time.Time
	review     string
	reviewDate time.Time
}

func (f *letterboxdFilm) addWatch(date time.Time) {
	key := date.Format("2006-01-02")

	if _, exists := f.watches[key]; !exists {
		f.watches[key] = date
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

func parseLetterboxd(data []byte) (Parsed, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

	if err != nil {
		return Parsed{}, InvalidExportError{Reason: "the file isn't a Letterboxd export zip"}
	}

	tables := map[string]table{}
	wanted := map[string]bool{"diary.csv": true, "watched.csv": true, "ratings.csv": true, "reviews.csv": true}

	for _, f := range zr.File {
		name := strings.ToLower(path.Base(f.Name))

		if f.FileInfo().IsDir() || !wanted[name] {
			continue
		}

		rc, err := f.Open()

		if err != nil {
			return Parsed{}, InvalidExportError{Reason: fmt.Sprintf("could not read %s", name)}
		}

		content, err := io.ReadAll(io.LimitReader(rc, maxCSVBytes+1))
		_ = rc.Close()

		if err != nil {
			return Parsed{}, InvalidExportError{Reason: fmt.Sprintf("could not read %s", name)}
		}

		if len(content) > maxCSVBytes {
			return Parsed{}, InvalidExportError{Reason: fmt.Sprintf("%s is too large", name)}
		}

		t, err := readTable(content)

		if err != nil {
			return Parsed{}, InvalidExportError{Reason: fmt.Sprintf("could not read %s", name)}
		}

		tables[name] = t
	}

	if len(tables) == 0 {
		return Parsed{}, InvalidExportError{Reason: "the Letterboxd export has no diary, watched, ratings or reviews file"}
	}

	films := map[string]*letterboxdFilm{}
	skipped := 0

	filmFor := func(row map[string]string) (*letterboxdFilm, bool) {
		name := value(row, "name", "title")
		uri := value(row, "letterboxd uri")
		year := parseYear(value(row, "year"))

		if name == "" {
			return nil, false
		}

		key := uri

		if key == "" {
			key = fmt.Sprintf("%s|%d", strings.ToLower(name), year)
		}

		film := films[key]

		if film == nil {
			film = &letterboxdFilm{key: key, title: name, year: year, watches: map[string]time.Time{}}
			films[key] = film
		}

		if film.title == "" {
			film.title = name
		}

		if film.year == 0 {
			film.year = year
		}

		return film, true
	}

	if t, ok := tables["diary.csv"]; ok {
		for _, row := range t.rows {
			film, ok := filmFor(row)

			if !ok {
				skipped++
				continue
			}

			date, ok := parseDate(value(row, "watched date", "date"))

			if !ok {
				skipped++
				continue
			}

			film.fromDiary = true
			film.addWatch(date)
			film.setRating(parseLetterboxdRating(value(row, "rating")), date)
		}
	}

	if t, ok := tables["watched.csv"]; ok {
		for _, row := range t.rows {
			film, ok := filmFor(row)

			if !ok {
				skipped++
				continue
			}

			// The diary holds a film's Watches with their details; watched.csv
			// only names the film
			if film.fromDiary {
				continue
			}

			date, ok := parseDate(value(row, "date"))

			if !ok {
				skipped++
				continue
			}

			film.addWatch(date)
		}
	}

	if t, ok := tables["ratings.csv"]; ok {
		for _, row := range t.rows {
			film, ok := filmFor(row)

			if !ok {
				skipped++
				continue
			}

			date, ok := parseDate(value(row, "date"))

			if !ok {
				skipped++
				continue
			}

			rating := parseLetterboxdRating(value(row, "rating"))

			if rating == 0 {
				continue
			}

			film.setRating(rating, date)

			// A rated film is one watched, even when watched.csv isn't in
			// the export
			if len(film.watches) == 0 {
				film.addWatch(date)
			}
		}
	}

	if t, ok := tables["reviews.csv"]; ok {
		for _, row := range t.rows {
			film, ok := filmFor(row)

			if !ok {
				skipped++
				continue
			}

			date, ok := parseDate(value(row, "watched date", "date"))

			if !ok {
				skipped++
				continue
			}

			film.setRating(parseLetterboxdRating(value(row, "rating")), date)
			film.setReview(value(row, "review", "content"), date)

			if len(film.watches) == 0 {
				film.addWatch(date)
			}
		}
	}

	type keyedItem struct {
		key  string
		item Item
	}

	keyed := []keyedItem{}

	for _, film := range films {
		dates := make([]time.Time, 0, len(film.watches))

		for _, date := range film.watches {
			dates = append(dates, date)
		}

		sort.Slice(dates, func(i, j int) bool {
			return dates[i].Before(dates[j])
		})

		for i, date := range dates {
			item := Item{Title: film.title, Year: film.year, WatchedOn: date}

			// The film's Rating and Review belong to its latest Watch, and
			// only once however many times it was watched
			if i == len(dates)-1 {
				item.Rating = film.rating
				item.Review = film.review
			}

			keyed = append(keyed, keyedItem{key: film.key, item: item})
		}
	}

	sort.Slice(keyed, func(i, j int) bool {
		a, b := keyed[i], keyed[j]

		if !a.item.WatchedOn.Equal(b.item.WatchedOn) {
			return a.item.WatchedOn.Before(b.item.WatchedOn)
		}

		if a.item.Title != b.item.Title {
			return strings.ToLower(a.item.Title) < strings.ToLower(b.item.Title)
		}

		if a.item.Year != b.item.Year {
			return a.item.Year < b.item.Year
		}

		return a.key < b.key
	})

	parsed := Parsed{Skipped: skipped, Items: make([]Item, 0, len(keyed))}

	for _, k := range keyed {
		parsed.Items = append(parsed.Items, k.item)
	}

	return parsed, nil
}
