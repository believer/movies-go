package importer

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSource(t *testing.T) {
	tests := []struct {
		value string
		want  Source
	}{
		{"imdb", SourceIMDb},
		{"IMDb", SourceIMDb},
		{"letterboxd", SourceLetterboxd},
		{" Letterboxd ", SourceLetterboxd},
	}

	for _, tc := range tests {
		got, err := ParseSource(tc.value)
		require.NoError(t, err, tc.value)
		assert.Equal(t, tc.want, got)
	}

	for _, value := range []string{"", "tmdb", "trakt"} {
		_, err := ParseSource(value)
		assert.ErrorIs(t, err, ErrUnknownSource, value)
	}
}

func day(t *testing.T, value string) time.Time {
	t.Helper()

	d, err := time.Parse("2006-01-02", value)
	require.NoError(t, err)

	return d
}

func TestParseIMDb(t *testing.T) {
	t.Run("reads ratings and skips titles that aren't movies", func(t *testing.T) {
		csv := `Const,Your Rating,Date Rated,Title,Original Title,URL,Title Type,IMDb Rating,Runtime (mins),Year,Genres,Num Votes,Release Date,Directors
tt0111161,10,2020-05-01,The Shawshank Redemption,The Shawshank Redemption,https://www.imdb.com/title/tt0111161/,Movie,9.3,142,1994,Drama,3000000,1994-10-14,Frank Darabont
tt0133093,9,2021-06-02,The Matrix,The Matrix,https://www.imdb.com/title/tt0133093/,Movie,8.7,136,1999,"Action, Sci-Fi",2000000,1999-03-31,"Lana Wachowski, Lilly Wachowski"
tt0000001,8,2022-07-03,Some Show,Some Show,https://www.imdb.com/title/tt0000001/,TV Series,8.0,45,2020,Drama,1000,2020-01-01,Someone
tt0000002,7,2022-07-04,Some Special,Some Special,https://www.imdb.com/title/tt0000002/,TV Special,7.5,60,2021,Comedy,200,2021-01-01,Someone
tt0000003,6,2022-07-05,Some Short,Some Short,https://www.imdb.com/title/tt0000003/,Short,7.0,10,2021,Comedy,200,2021-01-01,Someone
tt0000004,,2022-07-06,Unrated Movie,Unrated Movie,https://www.imdb.com/title/tt0000004/,Movie,6.0,90,2021,Drama,200,2021-01-01,Someone
tt0000005,5,not-a-date,Bad Date,Bad Date,https://www.imdb.com/title/tt0000005/,Movie,6.0,90,2021,Drama,200,2021-01-01,Someone
,5,2022-07-07,No Const,No Const,https://www.imdb.com/title/,Movie,6.0,90,2021,Drama,200,2021-01-01,Someone
tt0000006,5,2022-07-08,Some Game,Some Game,https://www.imdb.com/title/tt0000006/,Video Game,6.0,0,2021,Action,200,2021-01-01,Someone`

		parsed, err := Parse(SourceIMDb, []byte(csv))
		require.NoError(t, err)

		assert.Equal(t, 4, parsed.Skipped)
		assert.Equal(t, []Item{
			{ImdbID: "tt0111161", Title: "The Shawshank Redemption", Year: 1994, WatchedOn: day(t, "2020-05-01"), ApproximateDate: true, Rating: 10},
			{ImdbID: "tt0133093", Title: "The Matrix", Year: 1999, WatchedOn: day(t, "2021-06-02"), ApproximateDate: true, Rating: 9},
			{ImdbID: "tt0000002", Title: "Some Special", Year: 2021, WatchedOn: day(t, "2022-07-04"), ApproximateDate: true, Rating: 7},
			{ImdbID: "tt0000003", Title: "Some Short", Year: 2021, WatchedOn: day(t, "2022-07-05"), ApproximateDate: true, Rating: 6},
			{ImdbID: "tt0000004", Title: "Unrated Movie", Year: 2021, WatchedOn: day(t, "2022-07-06"), ApproximateDate: true},
		}, parsed.Items)
	})

	t.Run("reads a UTF-8 BOM and CRLF line endings", func(t *testing.T) {
		csv := "\ufeffConst,Your Rating,Date Rated,Title,Title Type,Year\r\ntt0111161,9,2020-05-01,The Shawshank Redemption,Movie,1994\r\n"

		parsed, err := Parse(SourceIMDb, []byte(csv))
		require.NoError(t, err)
		require.Len(t, parsed.Items, 1)
		assert.Equal(t, "tt0111161", parsed.Items[0].ImdbID)
		assert.Equal(t, day(t, "2020-05-01"), parsed.Items[0].WatchedOn)
	})

	t.Run("rejects a file that isn't an IMDb ratings export", func(t *testing.T) {
		_, err := Parse(SourceIMDb, []byte("Title,Year\nInception,2010\n"))
		assert.Error(t, err)
	})
}

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	for name, content := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}

	require.NoError(t, zw.Close())

	return buf.Bytes()
}

func TestParseLetterboxd(t *testing.T) {
	// As in a real export, a diary entry's and a review's Letterboxd URI
	// link to the entry, and watched.csv's and ratings.csv's to the film.
	// Inception's latest watch is neither its first nor its last row, and
	// has its lowest rating, so "first row", "last row" and "highest
	// rating" all give another answer than "latest wins".
	files := map[string]string{
		"diary.csv": "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Tags,Watched Date\n" +
			"2021-03-03,Inception,2010,https://boxd.it/entry1,4,No,,2021-03-03\n" +
			"2023-02-21,Inception,2010,https://boxd.it/entry3,3.5,Yes,,2023-02-20\n" +
			"2022-01-16,Inception,2010,https://boxd.it/entry2,4.5,Yes,,2022-01-15\n" +
			"2020-01-02,Date Fallback,2001,https://boxd.it/entry4,,No,,\n",
		"watched.csv": "Date,Name,Year,Letterboxd URI\n" +
			"2019-08-08,Watched Only,2005,https://boxd.it/watched\n" +
			"2021-03-03,Inception,2010,https://boxd.it/inception\n" +
			"not-a-date,Bad Date,2000,https://boxd.it/bad\n",
		"ratings.csv": "Date,Name,Year,Letterboxd URI,Rating\n" +
			"2025-04-18,Barbie,2023,https://boxd.it/barbie,4\n" +
			"2023-02-21,Inception,2010,https://boxd.it/inception,3.5\n",
		"reviews.csv": "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Review,Tags,Watched Date\n" +
			"2021-03-03,Inception,2010,https://boxd.it/entry1,4,No,First dream.,,2021-03-03\n" +
			"2023-02-21,Inception,2010,https://boxd.it/entry3,3.5,Yes,\"Still dreaming, years later.\",,2023-02-20\n" +
			"2022-01-16,Inception,2010,https://boxd.it/entry2,4.5,Yes,Second dream.,,2022-01-15\n" +
			"2018-09-09,Reviewed Only,1999,https://boxd.it/entry5,4,No,\"A review with a comma, and a newline:\nsecond line.\",,2018-09-09\n",
		"watchlist.csv": "Date,Name,Year,Letterboxd URI\n2025-04-18,The Substance,2024,https://boxd.it/substance\n",
		"profile.csv":   "Date Joined,Username\n2025-04-18,someone\n",
	}

	parsed, err := Parse(SourceLetterboxd, zipBytes(t, files))
	require.NoError(t, err)

	assert.Equal(t, 1, parsed.Skipped)
	assert.Equal(t, []Item{
		{Title: "Reviewed Only", Year: 1999, WatchedOn: day(t, "2018-09-09"), Rating: 8, Review: "A review with a comma, and a newline:\nsecond line."},
		{Title: "Watched Only", Year: 2005, WatchedOn: day(t, "2019-08-08"), ApproximateDate: true},
		{Title: "Date Fallback", Year: 2001, WatchedOn: day(t, "2020-01-02"), ApproximateDate: true},
		{Title: "Inception", Year: 2010, WatchedOn: day(t, "2021-03-03")},
		{Title: "Inception", Year: 2010, WatchedOn: day(t, "2022-01-15")},
		{Title: "Inception", Year: 2010, WatchedOn: day(t, "2023-02-20"), Rating: 7, Review: "Still dreaming, years later."},
		{Title: "Barbie", Year: 2023, WatchedOn: day(t, "2025-04-18"), ApproximateDate: true, Rating: 8},
	}, parsed.Items)
}

func TestParseLetterboxdFolders(t *testing.T) {
	diary := func(name string) string {
		return "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Tags,Watched Date\n" +
			"2022-01-15," + name + ",2010,https://boxd.it/entry,,No,,2022-01-15\n"
	}

	t.Run("skips the entries deleted from the diary or left without a film", func(t *testing.T) {
		parsed, err := Parse(SourceLetterboxd, zipBytes(t, map[string]string{
			"diary.csv":            diary("Kept"),
			"deleted/diary.csv":    diary("Deleted"),
			"orphaned/diary.csv":   diary("Orphaned"),
			"deleted/reviews.csv":  "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Review,Tags,Watched Date\n2022-01-15,Deleted Review,2010,https://boxd.it/x,4,No,Gone.,,2022-01-15\n",
			"orphaned/reviews.csv": "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Review,Tags,Watched Date\n2022-01-15,Orphaned Review,2010,https://boxd.it/y,4,No,Gone.,,2022-01-15\n",
		}))
		require.NoError(t, err)

		require.Len(t, parsed.Items, 1)
		assert.Equal(t, "Kept", parsed.Items[0].Title)
	})

	t.Run("reads an export zipped in its folder", func(t *testing.T) {
		parsed, err := Parse(SourceLetterboxd, zipBytes(t, map[string]string{
			"letterboxd-me/diary.csv":         diary("Kept"),
			"letterboxd-me/deleted/diary.csv": diary("Deleted"),
		}))
		require.NoError(t, err)

		require.Len(t, parsed.Items, 1)
		assert.Equal(t, "Kept", parsed.Items[0].Title)
	})

	t.Run("prefers the file nearest the root", func(t *testing.T) {
		parsed, err := Parse(SourceLetterboxd, zipBytes(t, map[string]string{
			"diary.csv":       diary("Root"),
			"extra/diary.csv": diary("Nested"),
		}))
		require.NoError(t, err)

		require.Len(t, parsed.Items, 1)
		assert.Equal(t, "Root", parsed.Items[0].Title)
	})
}

func TestParseLetterboxdRatingOnly(t *testing.T) {
	zip := zipBytes(t, map[string]string{
		"ratings.csv": "Date,Name,Year,Letterboxd URI,Rating\n2021-03-04,Only Rated,1999,https://boxd.it/rated,3.5\n",
	})

	parsed, err := Parse(SourceLetterboxd, zip)
	require.NoError(t, err)
	require.Len(t, parsed.Items, 1)
	assert.Equal(t, Item{Title: "Only Rated", Year: 1999, WatchedOn: day(t, "2021-03-04"), ApproximateDate: true, Rating: 7}, parsed.Items[0])
}

func TestParseLetterboxdErrors(t *testing.T) {
	t.Run("rejects a file that isn't a zip", func(t *testing.T) {
		_, err := Parse(SourceLetterboxd, []byte("not a zip"))
		assert.Error(t, err)
	})

	t.Run("rejects an export without a diary, watched, ratings or reviews file", func(t *testing.T) {
		_, err := Parse(SourceLetterboxd, zipBytes(t, map[string]string{
			"profile.csv":   "Date Joined,Username\n2025-04-18,someone\n",
			"watchlist.csv": "Date,Name,Year,Letterboxd URI\n",
		}))
		assert.Error(t, err)
	})
}

func TestParseUnknownSource(t *testing.T) {
	_, err := Parse("trakt", nil)
	assert.ErrorIs(t, err, ErrUnknownSource)
}
