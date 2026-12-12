package lists

import (
	"believer/movies/db/dbtest"
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"believer/movies/services/tmdb/tmdbtest"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Three movies TMDB knows, each by IMDb and TMDB ID
var (
	heat     = tmdb.MovieDetailsResponse{TmdbId: 949, ImdbId: "tt0113277", Title: "Heat"}
	alien    = tmdb.MovieDetailsResponse{TmdbId: 348, ImdbId: "tt0078748", Title: "Alien"}
	vertigo  = tmdb.MovieDetailsResponse{TmdbId: 426, ImdbId: "tt0052357", Title: "Vertigo"}
	bestOf   = List{Slug: "best-of", Name: "Best of", Description: "The best movies.", Source: "Somewhere"}
	unknown  = "tt9999999"
	longAgo  = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	listRank = `SELECT m.imdb_id, l.rank FROM official_list_movie l JOIN movie m ON m.id = l.movie_id WHERE l.list_id = $1 ORDER BY l.rank, m.id`
)

type ranked struct {
	ImdbID string `db:"imdb_id"`
	Rank   int    `db:"rank"`
}

func setup(t *testing.T) (*Syncer, *tmdbtest.Fake, *sqlx.DB) {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "official_list", "movie", "person", "genre", "language", "production_company", "production_country", "series")

	fake := &tmdbtest.Fake{}
	for _, m := range []tmdb.MovieDetailsResponse{heat, alien, vertigo} {
		fake.Add(m, tmdb.MovieCreditsResponse{}, m.ImdbId, strconv.Itoa(m.TmdbId))
	}

	return New(db, intake.New(db, fake), fake), fake, db
}

func withIDs(l List, ids ...string) List {
	l.IDs = ids
	return l
}

// addMovie puts a movie in the database the way an earlier intake would have
func addMovie(t *testing.T, db *sqlx.DB, m tmdb.MovieDetailsResponse) int {
	t.Helper()

	var id int
	require.NoError(t, db.Get(&id, `INSERT INTO movie (title, imdb_id, tmdb_id) VALUES ($1, $2, $3) RETURNING id`, m.Title, m.ImdbId, m.TmdbId))

	return id
}

func listID(t *testing.T, db *sqlx.DB, slug string) int {
	t.Helper()

	var id int
	require.NoError(t, db.Get(&id, `SELECT id FROM official_list WHERE slug = $1`, slug))

	return id
}

func ranks(t *testing.T, db *sqlx.DB, listID int) []ranked {
	t.Helper()

	var rows []ranked
	require.NoError(t, db.Select(&rows, listRank, listID))

	return rows
}

func count(t *testing.T, db *sqlx.DB, query string) int {
	t.Helper()

	var n int
	require.NoError(t, db.Get(&n, query))

	return n
}

func TestSync(t *testing.T) {
	t.Run("creates the list, adding missing movies by IMDb or TMDB ID", func(t *testing.T) {
		s, fake, db := setup(t)
		addMovie(t, db, heat)

		report, err := s.Sync(withIDs(bestOf, "tt0113277", "348", "tt0052357"))
		require.NoError(t, err)

		assert.Equal(t, Report{
			Slug:        "best-of",
			Checked:     3,
			Created:     true,
			NewMovies:   []string{"348", "tt0052357"},
			Added:       3,
			AddedMovies: []Placed{{Name: "Heat", Now: 1}, {Name: "Alien", Now: 2}, {Name: "Vertigo", Now: 3}},
		}, report)
		assert.Equal(t, []string{"348", "tt0052357"}, fake.Calls(), "movies in the database aren't fetched")

		var list struct {
			Name        string `db:"name"`
			Description string `db:"description"`
			Source      string `db:"source"`
		}
		require.NoError(t, db.Get(&list, `SELECT name, description, source FROM official_list WHERE slug = 'best-of'`))
		assert.Equal(t, "Best of", list.Name)
		assert.Equal(t, "The best movies.", list.Description)
		assert.Equal(t, "Somewhere", list.Source)

		assert.Equal(t, []ranked{{"tt0113277", 1}, {"tt0078748", 2}, {"tt0052357", 3}}, ranks(t, db, listID(t, db, "best-of")))
	})

	t.Run("changes nothing when synced again", func(t *testing.T) {
		s, _, db := setup(t)
		list := withIDs(bestOf, "tt0113277", "348")

		_, err := s.Sync(list)
		require.NoError(t, err)
		_, err = db.Exec(`UPDATE official_list SET updated_at = $1`, longAgo)
		require.NoError(t, err)

		var before []int
		require.NoError(t, db.Select(&before, `SELECT id FROM official_list_movie ORDER BY id`))

		planned, err := s.Plan(list)
		require.NoError(t, err)
		report, err := s.Sync(list)
		require.NoError(t, err)

		assert.False(t, planned.Changed(), "%+v", planned)
		assert.False(t, report.Changed(), "%+v", report)

		var after []int
		require.NoError(t, db.Select(&after, `SELECT id FROM official_list_movie ORDER BY id`))
		assert.Equal(t, before, after, "membership rows are kept, not rewritten")

		var updatedAt time.Time
		require.NoError(t, db.Get(&updatedAt, `SELECT updated_at FROM official_list`))
		assert.True(t, updatedAt.Equal(longAgo), "updated_at moved to %v", updatedAt)
	})

	t.Run("updates an existing list in place to match the file", func(t *testing.T) {
		s, _, db := setup(t)
		h, a, v := addMovie(t, db, heat), addMovie(t, db, alien), addMovie(t, db, vertigo)

		_, err := db.Exec(`INSERT INTO official_list (id, slug, name, description, source, updated_at) VALUES (7, 'best-of', 'Old name', 'Old.', 'Old source', $1)`, longAgo)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO official_list_movie (list_id, movie_id, rank) VALUES (7, $1, 3), (7, $2, 1), (7, $3, 2)`, h, a, v)
		require.NoError(t, err)

		report, err := s.Sync(withIDs(bestOf, "tt0113277", "tt0078748"))
		require.NoError(t, err)

		assert.Equal(t, Report{
			Slug: "best-of", Checked: 2, Updated: true, Removed: 1, Reranked: 2,
			Edits:          []string{"name: Old name → Best of", "description changed", "source: Old source → Somewhere"},
			RemovedMovies:  []Placed{{Name: "Vertigo", Was: 2}},
			RerankedMovies: []Placed{{Name: "Heat", Was: 3, Now: 1}, {Name: "Alien", Was: 1, Now: 2}},
		}, report)
		assert.Equal(t, 7, listID(t, db, "best-of"), "the list keeps its ID, and so its URL")
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM official_list`))
		assert.Equal(t, []ranked{{"tt0113277", 1}, {"tt0078748", 2}}, ranks(t, db, 7))

		var name string
		var updatedAt time.Time
		require.NoError(t, db.QueryRow(`SELECT name, updated_at FROM official_list WHERE id = 7`).Scan(&name, &updatedAt))
		assert.Equal(t, "Best of", name)
		assert.True(t, updatedAt.After(longAgo))
	})

	t.Run("moves updated_at when only the movies change", func(t *testing.T) {
		s, _, db := setup(t)

		_, err := s.Sync(withIDs(bestOf, "tt0113277"))
		require.NoError(t, err)
		_, err = db.Exec(`UPDATE official_list SET updated_at = $1`, longAgo)
		require.NoError(t, err)

		report, err := s.Sync(withIDs(bestOf, "tt0113277", "tt0078748"))
		require.NoError(t, err)

		assert.Equal(t, Report{Slug: "best-of", Checked: 2, NewMovies: []string{"tt0078748"}, Added: 1, AddedMovies: []Placed{{Name: "Alien", Now: 2}}}, report)

		var updatedAt time.Time
		require.NoError(t, db.Get(&updatedAt, `SELECT updated_at FROM official_list`))
		assert.True(t, updatedAt.After(longAgo))
	})

	t.Run("skips IDs TMDB doesn't know and ranks the rest by their place in the file", func(t *testing.T) {
		s, _, db := setup(t)

		report, err := s.Sync(withIDs(bestOf, "tt0113277", unknown, "tt0078748"))
		require.NoError(t, err)

		assert.Equal(t, []string{unknown}, report.Unresolved)
		assert.Equal(t, []ranked{{"tt0113277", 1}, {"tt0078748", 3}}, ranks(t, db, listID(t, db, "best-of")))
	})

	t.Run("reports each movie it adds, after looking up the whole list", func(t *testing.T) {
		s, _, db := setup(t)
		addMovie(t, db, alien)

		var progress []string
		s.Progress = func(id string, n, total int) {
			progress = append(progress, fmt.Sprintf("%s %d/%d", id, n, total))
		}

		_, err := s.Sync(withIDs(bestOf, "tt0113277", "tt0078748", unknown, "426"))
		require.NoError(t, err)

		assert.Equal(t, []string{"tt0113277 1/3", unknown + " 2/3", "426 3/3"}, progress)
		assert.Equal(t, []ranked{{"tt0113277", 1}, {"tt0078748", 2}, {"tt0052357", 4}}, ranks(t, db, listID(t, db, "best-of")))
	})

	t.Run("stores tied ranks from the file", func(t *testing.T) {
		s, _, db := setup(t)

		list := withIDs(bestOf, "tt0113277", "tt0078748", "tt0052357")
		list.Ranks = []int{1, 1, 3}

		_, err := s.Sync(list)
		require.NoError(t, err)

		assert.Equal(t, []ranked{{"tt0113277", 1}, {"tt0078748", 1}, {"tt0052357", 3}}, ranks(t, db, listID(t, db, "best-of")))
	})

	t.Run("stores an unranked list's movies with no rank", func(t *testing.T) {
		s, _, db := setup(t)

		list := withIDs(bestOf, "tt0113277", "tt0078748")
		list.Unranked = true
		list.Ranks = []int{0, 0}

		_, err := s.Sync(list)
		require.NoError(t, err)

		assert.Equal(t, 2, count(t, db, `SELECT count(*) FROM official_list_movie WHERE rank IS NULL`))

		report, err := s.Sync(list)
		require.NoError(t, err)
		assert.False(t, report.Changed(), "%+v", report)
	})

	t.Run("rejects two IDs for the same movie without writing the list", func(t *testing.T) {
		s, _, db := setup(t)

		_, err := s.Sync(withIDs(bestOf, "tt0113277", "949"))
		assert.ErrorContains(t, err, "949")

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM official_list`))
	})
}

func TestPlan(t *testing.T) {
	t.Run("reports what a sync would do without writing", func(t *testing.T) {
		s, fake, db := setup(t)
		addMovie(t, db, heat)

		report, err := s.Plan(withIDs(bestOf, "tt0113277", "348", unknown))
		require.NoError(t, err)

		assert.Equal(t, Report{
			Slug:        "best-of",
			Checked:     3,
			Created:     true,
			NewMovies:   []string{"348"},
			Added:       2,
			AddedMovies: []Placed{{Name: "Heat", Now: 1}, {Name: "348", Now: 2}},
			Unresolved:  []string{unknown},
		}, report)
		assert.Equal(t, []string{"348", unknown}, fake.Calls(), "only missing movies are checked on TMDB")

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM official_list`))
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM movie`))
	})

	t.Run("reports each movie it would add", func(t *testing.T) {
		s, _, _ := setup(t)

		var progress []string
		s.Progress = func(id string, n, total int) {
			progress = append(progress, fmt.Sprintf("%s %d/%d", id, n, total))
		}

		_, err := s.Plan(withIDs(bestOf, "tt0113277", "348"))
		require.NoError(t, err)

		assert.Equal(t, []string{"tt0113277 1/2", "348 2/2"}, progress)
	})

	t.Run("reports changes to an existing list", func(t *testing.T) {
		s, _, db := setup(t)

		_, err := s.Sync(withIDs(bestOf, "tt0113277", "tt0078748", "tt0052357"))
		require.NoError(t, err)

		renamed := withIDs(bestOf, "tt0078748", "tt0113277")
		renamed.Source = "Elsewhere"

		report, err := s.Plan(renamed)
		require.NoError(t, err)

		assert.Equal(t, Report{
			Slug: "best-of", Checked: 2, Updated: true, Removed: 1, Reranked: 2,
			Edits:          []string{"source: Somewhere → Elsewhere"},
			RemovedMovies:  []Placed{{Name: "Vertigo", Was: 3}},
			RerankedMovies: []Placed{{Name: "Alien", Was: 2, Now: 1}, {Name: "Heat", Was: 1, Now: 2}},
		}, report)
		assert.Equal(t, []ranked{{"tt0113277", 1}, {"tt0078748", 2}, {"tt0052357", 3}}, ranks(t, db, listID(t, db, "best-of")))
	})
}
