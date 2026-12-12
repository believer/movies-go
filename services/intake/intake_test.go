package intake

import (
	"believer/movies/db/dbtest"
	"believer/movies/services/tmdb"
	"believer/movies/services/tmdb/tmdbtest"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ptr(s string) *string { return &s }

var inception = tmdb.MovieDetailsResponse{
	TmdbId:              27205,
	ImdbId:              "tt1375666",
	Title:               "Inception",
	Runtime:             148,
	ReleaseDate:         "2010-07-15",
	Genres:              []tmdb.Genre{{Name: "Science Fiction"}, {Name: "Action"}},
	SpokenLanguages:     []tmdb.Language{{ISO639: "en", EnglishName: "English", Name: "English"}},
	ProductionCountries: []tmdb.Country{{ID: "US", Name: "United States of America"}},
	ProductionCompanies: []tmdb.Company{{ID: 923, Name: "Legendary Pictures", OriginCountry: "US"}},
}

var inceptionCredits = tmdb.MovieCreditsResponse{
	Cast: []tmdb.CastResult{{ID: 6193, Name: "Leonardo DiCaprio", Character: ptr("Cobb")}},
	Crew: []tmdb.CrewResult{
		{Id: 525, Name: "Christopher Nolan", Department: "Directing", Job: ptr("Director")},
		{Id: 559, Name: "Wally Pfister", Department: "Camera", Job: ptr("Director of Photography")},
	},
}

func setup(t *testing.T) (*Intake, *tmdbtest.Fake, *sqlx.DB) {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "person", "genre", "language", "production_company", "production_country", "series", "user", "watchlist", "now_playing")

	_, err := db.Exec(`INSERT INTO production_country (id, name) VALUES ('US', 'United States of America')`)
	require.NoError(t, err)

	fake := &tmdbtest.Fake{}
	fake.Add(inception, inceptionCredits, "tt1375666", "27205")

	return New(db, fake), fake, db
}

func count(t *testing.T, db *sqlx.DB, query string, args ...any) int {
	t.Helper()

	var n int
	require.NoError(t, db.Get(&n, query, args...))

	return n
}

func TestEnsureMovie(t *testing.T) {
	t.Run("adds a missing movie with its metadata and awards", func(t *testing.T) {
		in, _, db := setup(t)

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{WilhelmScream: true})
		require.NoError(t, err)

		var movie struct {
			Title   string `db:"title"`
			TmdbID  int    `db:"tmdb_id"`
			Wilhelm bool   `db:"wilhelm"`
		}
		require.NoError(t, db.Get(&movie, `SELECT title, tmdb_id, wilhelm FROM movie WHERE id = $1`, id))
		assert.Equal(t, "Inception", movie.Title)
		assert.Equal(t, 27205, movie.TmdbID)
		assert.True(t, movie.Wilhelm)

		assert.Equal(t, 2, count(t, db, `SELECT count(*) FROM movie_genre WHERE movie_id = $1`, id))
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM movie_language WHERE movie_id = $1`, id))
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM movie_country WHERE movie_id = $1`, id))
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM movie_company WHERE movie_id = $1`, id))
		assert.Equal(t, 3, count(t, db, `SELECT count(*) FROM movie_person WHERE movie_id = $1`, id))

		// The cinematography award is matched to the crew member
		assert.Equal(t, 1, count(t, db, `
SELECT count(*) FROM award a
    INNER JOIN person p ON p.id = a.person_id
WHERE a.imdb_id = 'tt1375666' AND a.name = 'Cinematography' AND p.name = 'Wally Pfister' AND a.winner`))
	})

	t.Run("adds production countries it hasn't seen before", func(t *testing.T) {
		in, fake, db := setup(t)

		movie := inception
		movie.ProductionCountries = []tmdb.Country{
			{ID: "US", Name: "United States"},
			{ID: "SE", Name: "Sweden"},
		}
		fake.Add(movie, inceptionCredits, "tt1375666")

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		var countries []string
		require.NoError(t, db.Select(&countries, `
SELECT pc.name FROM movie_country mc
    INNER JOIN production_country pc ON pc.id = mc.country_id
WHERE mc.movie_id = $1 ORDER BY pc.id`, id))

		// Existing countries keep their name
		assert.Equal(t, []string{"Sweden", "United States of America"}, countries)
	})

	t.Run("adds a company whose country isn't known without its country", func(t *testing.T) {
		in, fake, db := setup(t)

		// GB is neither one of the movie's countries nor in production_country
		movie := inception
		movie.ProductionCompanies = []tmdb.Company{{ID: 1, Name: "Working Title Films", OriginCountry: "GB"}}
		fake.Add(movie, inceptionCredits, "tt1375666")

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		assert.Equal(t, 1, count(t, db, `
SELECT count(*) FROM movie_company mc
    INNER JOIN production_company pc ON pc.id = mc.company_id
WHERE mc.movie_id = $1 AND pc.country IS NULL`, id))
	})

	t.Run("fills in a company's missing country once it is known", func(t *testing.T) {
		in, _, db := setup(t)

		_, err := db.Exec(`INSERT INTO production_company (tmdb_id, name) VALUES (923, 'Legendary Pictures')`)
		require.NoError(t, err)

		_, err = in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		var country string
		require.NoError(t, db.Get(&country, `SELECT country FROM production_company WHERE tmdb_id = 923`))
		assert.Equal(t, "US", country)
	})

	t.Run("keeps a company's existing country", func(t *testing.T) {
		in, _, db := setup(t)

		_, err := db.Exec(`INSERT INTO production_country (id, name) VALUES ('SE', 'Sweden')`)
		require.NoError(t, err)

		_, err = db.Exec(`INSERT INTO production_company (tmdb_id, name, country) VALUES (923, 'Legendary Pictures', 'SE')`)
		require.NoError(t, err)

		_, err = in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		var country string
		require.NoError(t, db.Get(&country, `SELECT country FROM production_company WHERE tmdb_id = 923`))
		assert.Equal(t, "SE", country)
	})

	t.Run("finds an existing movie by IMDb or TMDB ID without fetching", func(t *testing.T) {
		in, fake, _ := setup(t)

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		byImdb, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		byTmdb, err := in.EnsureMovie(ByExternalID("27205"), MovieOptions{})
		require.NoError(t, err)

		byID, err := in.EnsureMovie(ByID(id), MovieOptions{})
		require.NoError(t, err)

		assert.Equal(t, []int{id, id, id}, []int{byImdb, byTmdb, byID})
		assert.Equal(t, []string{"tt1375666"}, fake.Calls())
	})

	t.Run("returns ErrMovieNotFound for unknown movies", func(t *testing.T) {
		in, _, db := setup(t)

		_, err := in.EnsureMovie(ByExternalID("tt0000000"), MovieOptions{})
		assert.ErrorIs(t, err, ErrMovieNotFound)

		_, err = in.EnsureMovie(ByID(999), MovieOptions{})
		assert.ErrorIs(t, err, ErrMovieNotFound)

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM movie`))
	})

	t.Run("adds the movie to a new or existing series", func(t *testing.T) {
		in, _, db := setup(t)

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{
			Series: &SeriesEntry{Name: "Dreams", Number: 1},
		})
		require.NoError(t, err)

		var seriesID int
		require.NoError(t, db.Get(&seriesID, `SELECT id FROM series WHERE name = 'Dreams'`))

		_, err = in.EnsureMovie(ByID(id), MovieOptions{
			Series: &SeriesEntry{ID: seriesID, Number: 2.5},
		})
		require.NoError(t, err)

		var numbers []float64
		require.NoError(t, db.Select(&numbers, `SELECT number_in_series FROM movie_series WHERE movie_id = $1 ORDER BY 1`, id))
		assert.Equal(t, []float64{1, 2.5}, numbers)
	})

	t.Run("returns ErrAlreadyInSeries when the movie has that number", func(t *testing.T) {
		in, _, db := setup(t)

		entry := MovieOptions{Series: &SeriesEntry{Name: "Nolan", Number: 1}}

		_, err := in.EnsureMovie(ByExternalID("tt1375666"), entry)
		require.NoError(t, err)

		_, err = in.EnsureMovie(ByExternalID("tt1375666"), entry)
		assert.ErrorIs(t, err, ErrAlreadyInSeries)

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM movie_series`))
	})

	t.Run("rolls back the new movie when adding it to the series fails", func(t *testing.T) {
		in, _, db := setup(t)

		// Series 999 doesn't exist
		_, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{
			Series: &SeriesEntry{ID: 999, Number: 1},
		})
		assert.Error(t, err)

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM movie`))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM genre`))
	})
}

func TestRefreshMovie(t *testing.T) {
	t.Run("overwrites details from TMDB", func(t *testing.T) {
		in, fake, db := setup(t)

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		updated := inception
		updated.Title = "Inception (2010)"
		updated.Genres = append(updated.Genres, tmdb.Genre{Name: "Thriller"})
		fake.Add(updated, inceptionCredits, "tt1375666")

		require.NoError(t, in.RefreshMovie(id))

		var title string
		require.NoError(t, db.Get(&title, `SELECT title FROM movie WHERE id = $1`, id))
		assert.Equal(t, "Inception (2010)", title)
		assert.Equal(t, 3, count(t, db, `SELECT count(*) FROM movie_genre WHERE movie_id = $1`, id))

		// Awards are upserted, not duplicated
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM award WHERE imdb_id = 'tt1375666' AND name = 'Cinematography'`))
	})

	t.Run("returns ErrMovieNotFound for unknown movie", func(t *testing.T) {
		in, _, _ := setup(t)

		assert.ErrorIs(t, in.RefreshMovie(999), ErrMovieNotFound)
	})

	t.Run("keeps the movie as it was when the refresh fails", func(t *testing.T) {
		in, fake, db := setup(t)

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		// Postgres can't store a NUL byte, so the genres fail after the
		// title and languages are written
		updated := inception
		updated.Title = "Inception (2010)"
		updated.Genres = []tmdb.Genre{{Name: "Thriller\x00"}}
		fake.Add(updated, inceptionCredits, "tt1375666")

		assert.Error(t, in.RefreshMovie(id))

		var title string
		require.NoError(t, db.Get(&title, `SELECT title FROM movie WHERE id = $1`, id))
		assert.Equal(t, "Inception", title)
	})
}

func TestLookup(t *testing.T) {
	t.Run("finds a movie by IMDb or TMDB ID without fetching", func(t *testing.T) {
		in, fake, _ := setup(t)

		id, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		byImdb, err := in.Lookup(ByExternalID("tt1375666"))
		require.NoError(t, err)

		byTmdb, err := in.Lookup(ByExternalID("27205"))
		require.NoError(t, err)

		assert.Equal(t, []int{id, id}, []int{byImdb, byTmdb})
		assert.Equal(t, []string{"tt1375666"}, fake.Calls())
	})

	t.Run("returns 0 for a movie that isn't in the database, without fetching", func(t *testing.T) {
		in, fake, db := setup(t)

		id, err := in.Lookup(ByExternalID("tt1375666"))
		require.NoError(t, err)

		assert.Equal(t, 0, id)
		assert.Empty(t, fake.Calls())
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM movie`))
	})
}

func TestLookupAll(t *testing.T) {
	t.Run("finds each movie by ID, IMDb or TMDB ID in the order asked, without fetching", func(t *testing.T) {
		in, fake, db := setup(t)

		inceptionID, err := in.EnsureMovie(ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		// Added second, so its ID is higher, and asked for first
		var heatID int
		require.NoError(t, db.Get(&heatID, `INSERT INTO movie (title, imdb_id, tmdb_id) VALUES ('Heat', 'tt0113277', 949) RETURNING id`))

		ids, err := in.LookupAll([]MovieRef{
			ByExternalID("949"),
			ByExternalID("tt9999999"),
			ByExternalID("tt1375666"),
			ByID(inceptionID),
			ByExternalID("27205"),
			ByID(heatID + 1000),
		})
		require.NoError(t, err)

		assert.Equal(t, []int{heatID, 0, inceptionID, inceptionID, inceptionID, 0}, ids)
		assert.Equal(t, []string{"tt1375666"}, fake.Calls())
	})

	t.Run("returns no IDs for no movies", func(t *testing.T) {
		in, _, _ := setup(t)

		ids, err := in.LookupAll(nil)
		require.NoError(t, err)

		assert.Empty(t, ids)
	})

	t.Run("rejects an ID that is neither an IMDb nor a TMDB ID", func(t *testing.T) {
		in, _, _ := setup(t)

		_, err := in.LookupAll([]MovieRef{ByExternalID("inception")})

		assert.EqualError(t, err, `"inception" is neither an IMDb nor a TMDB ID`)
	})
}
