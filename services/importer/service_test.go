package importer

import (
	"believer/movies/db/dbtest"
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"believer/movies/services/tmdb/tmdbtest"
	"database/sql"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSearcher struct {
	results []tmdb.SearchResult
	queries []string
}

func (f *fakeSearcher) Search(query string) (tmdb.SearchMovieResponse, error) {
	f.queries = append(f.queries, query)

	return tmdb.SearchMovieResponse{Results: f.results}, nil
}

var shawshank = tmdb.MovieDetailsResponse{
	ImdbId:      "tt0111161",
	TmdbId:      278,
	Title:       "The Shawshank Redemption",
	Runtime:     142,
	ReleaseDate: "1994-09-23",
}

type importerTest struct {
	db       *sqlx.DB
	source   *tmdbtest.Fake
	searcher *fakeSearcher
	service  *Service
}

func setupImporter(t *testing.T) importerTest {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "person", "genre", "language", "production_company", "production_country", "series", "user", "watchlist", "now_playing")

	_, err := db.Exec(`INSERT INTO production_country (id, name) VALUES ('US', 'United States of America')`)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO "user" (id, username, password_hash, name) VALUES (1, 'me', '', 'Me'), (2, 'other', '', 'Other')`)
	require.NoError(t, err)

	source := &tmdbtest.Fake{}
	searcher := &fakeSearcher{}
	service := New(db, intake.New(db, source), searcher)

	return importerTest{db: db, source: source, searcher: searcher, service: service}
}

func (it importerTest) count(t *testing.T, query string, args ...any) int {
	t.Helper()

	var n int
	require.NoError(t, it.db.Get(&n, query, args...))

	return n
}

func stepAll(t *testing.T, service *Service, userID string, job Job) Job {
	t.Helper()

	for i := 0; !job.Finished; i++ {
		require.Less(t, i, 20, "import didn't finish")

		var err error
		job, err = service.Step(userID, job.ID)
		require.NoError(t, err)
	}

	return job
}

func TestServiceImportIMDb(t *testing.T) {
	csv := `Const,Your Rating,Date Rated,Title,Title Type,Year
tt0111161,10,2020-05-01,The Shawshank Redemption,Movie,1994
tt0000009,7,2021-06-02,Existing Movie,Movie,2000
tt9999999,5,2022-07-03,Missing Movie,Movie,2022`

	t.Run("imports watches, ratings and not-found rows one at a time", func(t *testing.T) {
		it := setupImporter(t)
		it.source.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161", "278")
		_, err := it.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('Existing Movie', 'tt0000009')`)
		require.NoError(t, err)

		job, err := it.service.Start("1", SourceIMDb, []byte(csv))
		require.NoError(t, err)
		assert.False(t, job.Finished)
		assert.Equal(t, 3, job.Total)
		assert.Equal(t, 0, job.Processed)

		job = stepAll(t, it.service, "1", job)
		assert.True(t, job.Finished)
		assert.Equal(t, 3, job.Processed)
		assert.Equal(t, 2, job.Imported)
		assert.Equal(t, 0, job.Existing)
		assert.Equal(t, 1, job.NotFound)
		assert.Equal(t, 0, job.Failed)

		var watches []struct {
			Title string `db:"title"`
			Date  string `db:"date"`
		}
		require.NoError(t, it.db.Select(&watches, `
SELECT m.title, to_char(s.date, 'YYYY-MM-DD HH24:MI') AS date
FROM seen s
    INNER JOIN movie m ON m.id = s.movie_id
WHERE s.user_id = 1
ORDER BY m.title`))
		assert.Equal(t, []struct {
			Title string `db:"title"`
			Date  string `db:"date"`
		}{
			{"Existing Movie", "2021-06-02 12:00"},
			{"The Shawshank Redemption", "2020-05-01 12:00"},
		}, watches)

		var ratings []struct {
			Title  string `db:"title"`
			Rating int    `db:"rating"`
		}
		require.NoError(t, it.db.Select(&ratings, `
SELECT m.title, r.rating
FROM rating r
    INNER JOIN movie m ON m.id = r.movie_id
WHERE r.user_id = 1
ORDER BY m.title`))
		assert.Equal(t, []struct {
			Title  string `db:"title"`
			Rating int    `db:"rating"`
		}{
			{"Existing Movie", 7},
			{"The Shawshank Redemption", 10},
		}, ratings)

		// The existing movie isn't fetched again from TMDB
		calls := it.source.Calls()
		assert.Contains(t, calls, "tt0111161")
		assert.Contains(t, calls, "tt9999999")
		assert.NotContains(t, calls, "tt0000009")
	})

	t.Run("re-importing doesn't duplicate watches or ratings", func(t *testing.T) {
		it := setupImporter(t)
		it.source.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161", "278")
		_, err := it.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('Existing Movie', 'tt0000009')`)
		require.NoError(t, err)

		first, err := it.service.Start("1", SourceIMDb, []byte(csv))
		require.NoError(t, err)
		first = stepAll(t, it.service, "1", first)
		require.Equal(t, 2, first.Imported)

		second, err := it.service.Start("1", SourceIMDb, []byte(csv))
		require.NoError(t, err)
		second = stepAll(t, it.service, "1", second)

		assert.Equal(t, Job{
			ID:        second.ID,
			Source:    SourceIMDb,
			Total:     3,
			Processed: 3,
			Imported:  0,
			Existing:  2,
			NotFound:  1,
			Finished:  true,
		}, second)
		assert.Equal(t, 2, it.count(t, `SELECT count(*) FROM seen WHERE user_id = 1`))
		assert.Equal(t, 2, it.count(t, `SELECT count(*) FROM rating WHERE user_id = 1`))
	})
}

func TestServiceImportLetterboxd(t *testing.T) {
	zip := zipBytes(t, map[string]string{
		"diary.csv": "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Tags,Watched Date\n" +
			"2020-01-02,The Shawshank Redemption,1994,https://boxd.it/sh,4.5,No,,2020-01-02\n",
		"reviews.csv": "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Review,Tags,Watched Date\n" +
			"2020-01-02,The Shawshank Redemption,1994,https://boxd.it/sh,4.5,No,\"Hope is a good thing.\",,2020-01-02\n",
	})

	t.Run("matches a film by title and year, and logs its rating and review", func(t *testing.T) {
		it := setupImporter(t)
		it.source.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161", "278")
		it.searcher.results = []tmdb.SearchResult{
			{Id: 999, Title: "The Shawshank Redemption", ReleaseDate: "2010-01-01"},
			{Id: 278, Title: "The Shawshank Redemption", ReleaseDate: "1994-09-23"},
		}

		job, err := it.service.Start("1", SourceLetterboxd, zip)
		require.NoError(t, err)
		job = stepAll(t, it.service, "1", job)
		assert.Equal(t, 1, job.Imported)

		assert.Equal(t, []string{"The Shawshank Redemption"}, it.searcher.queries)
		assert.Equal(t, []string{"278"}, it.source.Calls())
		assert.Equal(t, 1, it.count(t, `SELECT count(*) FROM seen WHERE user_id = 1 AND date = '2020-01-02 12:00'`))
		assert.Equal(t, 9, it.count(t, `SELECT rating FROM rating WHERE user_id = 1`))
		assert.Equal(t, 1, it.count(t, `SELECT count(*) FROM review WHERE user_id = 1 AND content = 'Hope is a good thing.' AND NOT private`))
	})

	t.Run("counts a film TMDB doesn't find as not found", func(t *testing.T) {
		it := setupImporter(t)

		job, err := it.service.Start("1", SourceLetterboxd, zip)
		require.NoError(t, err)
		job = stepAll(t, it.service, "1", job)

		assert.Equal(t, 0, job.Imported)
		assert.Equal(t, 1, job.NotFound)
		assert.Equal(t, 0, it.count(t, `SELECT count(*) FROM seen`))
	})
}

func TestServiceImportJobState(t *testing.T) {
	csv := []byte("Const,Your Rating,Date Rated,Title,Title Type\n")

	t.Run("refuses a second import while one is unfinished", func(t *testing.T) {
		it := setupImporter(t)
		it.source.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161", "278")

		data := []byte("Const,Your Rating,Date Rated,Title,Title Type\ntt0111161,10,2020-05-01,The Shawshank Redemption,Movie\n")
		job, err := it.service.Start("1", SourceIMDb, data)
		require.NoError(t, err)

		_, err = it.service.Start("1", SourceIMDb, data)
		assert.ErrorIs(t, err, ErrImportRunning)

		latest, err := it.service.Latest("1")
		require.NoError(t, err)
		require.NotNil(t, latest)
		assert.Equal(t, job.ID, latest.ID)

		other, err := it.service.Latest("2")
		require.NoError(t, err)
		assert.Nil(t, other)
	})

	t.Run("a job belongs to its user", func(t *testing.T) {
		it := setupImporter(t)
		it.source.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161", "278")

		data := []byte("Const,Your Rating,Date Rated,Title,Title Type\ntt0111161,10,2020-05-01,The Shawshank Redemption,Movie\n")
		job, err := it.service.Start("1", SourceIMDb, data)
		require.NoError(t, err)

		_, err = it.service.Step("2", job.ID)
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("rejects an export with no watches", func(t *testing.T) {
		it := setupImporter(t)

		_, err := it.service.Start("1", SourceIMDb, csv)
		assert.ErrorIs(t, err, ErrNoWatches)
	})
}

func TestJobSummary(t *testing.T) {
	assert.Equal(t, "1 watch imported, 0 already existed, 0 not found.", Job{Imported: 1}.Summary())
	assert.Equal(t, "12 watches imported, 3 already existed, 2 not found, 1 failed, 4 skipped.", Job{
		Imported: 12, Existing: 3, NotFound: 2, Failed: 1, Skipped: 4,
	}.Summary())
}
