package db

import (
	"believer/movies/db/dbtest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testAdmin struct {
	testStats
	repo *AdminRepository
}

// setupAdmin returns an admin repository backed by an empty test database
// with users 1 and 2, neither an admin.
func setupAdmin(t *testing.T) testAdmin {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "user", "watchlist")

	ts := testStats{db}
	ts.seedUser(t, 1)
	ts.seedUser(t, 2)

	return testAdmin{ts, NewAdminRepository(db)}
}

// fetched adds a movie released on releaseDate whose details were last
// fetched at updatedAt, and returns its ID. An empty releaseDate leaves it
// unset.
func (ta testAdmin) fetched(t *testing.T, title string, releaseDate string, updatedAt string) int {
	t.Helper()

	var id int

	err := ta.db.Get(&id, `
INSERT INTO movie (title, imdb_id, release_date, updated_at)
    VALUES ($1, $1, NULLIF ($2, '')::date, $3)
RETURNING
    id`, title, releaseDate, updatedAt)
	require.NoError(t, err)

	return id
}

func (ta testAdmin) watchlist(t *testing.T, userID int, movieID int) {
	t.Helper()
	ta.exec(t, `INSERT INTO watchlist (user_id, movie_id) VALUES ($1, $2)`, userID, movieID)
}

func TestIsAdmin(t *testing.T) {
	ta := setupAdmin(t)
	ta.exec(t, `UPDATE "user" SET role = 'admin' WHERE id = 2`)

	isAdmin, err := ta.repo.IsAdmin("2")
	require.NoError(t, err)
	assert.True(t, isAdmin)

	isAdmin, err = ta.repo.IsAdmin("1")
	require.NoError(t, err)
	assert.False(t, isAdmin, "user 1 is not an admin by ID alone")

	isAdmin, err = ta.repo.IsAdmin("999")
	require.NoError(t, err)
	assert.False(t, isAdmin, "a missing user is not an admin")
}

func TestGetStaleWatchlistMovies(t *testing.T) {
	ta := setupAdmin(t)

	stale := ta.fetched(t, "Fetched before release", "2026-07-31", "2025-06-01")
	staleTwice := ta.fetched(t, "On two watchlists", "2026-05-01", "2025-06-01")
	fresh := ta.fetched(t, "Fetched after release", "2026-07-31", "2026-08-01")
	unreleased := ta.fetched(t, "Not released yet", "2099-01-01", "2025-06-01")
	undated := ta.fetched(t, "No release date", "", "2025-06-01")
	ta.fetched(t, "Not on a watchlist", "2026-07-31", "2025-06-01")

	for _, id := range []int{stale, staleTwice, fresh, unreleased, undated} {
		ta.watchlist(t, 1, id)
	}

	ta.watchlist(t, 2, staleTwice)

	movies, err := ta.repo.GetStaleWatchlistMovies()
	require.NoError(t, err)

	var ids []int

	for _, m := range movies {
		ids = append(ids, m.ID)
	}

	// Latest release first
	assert.Equal(t, []int{stale, staleTwice}, ids)
}

func TestAdminSearchMovies(t *testing.T) {
	ta := setupAdmin(t)

	older := ta.fetched(t, "Spider-Man", "2002-05-03", "2025-01-01")
	newer := ta.fetched(t, "Spider-Man: Brand New Day", "2026-07-31", "2025-01-01")
	ta.fetched(t, "Heat", "1995-12-15", "2025-01-01")

	original := ta.fetched(t, "The Hidden Fortress", "1958-12-28", "2025-01-01")
	ta.exec(t, `UPDATE movie SET original_title = 'Kakushi toride no san akunin' WHERE id = $1`, original)

	movies, err := ta.repo.SearchMovies("spider-man")
	require.NoError(t, err)

	var ids []int

	for _, m := range movies {
		ids = append(ids, m.ID)
	}

	// Latest release first
	assert.Equal(t, []int{newer, older}, ids)

	movies, err = ta.repo.SearchMovies("toride")
	require.NoError(t, err)
	require.Len(t, movies, 1)
	assert.Equal(t, original, movies[0].ID)
}
