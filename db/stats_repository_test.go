package db

import (
	"believer/movies/components/graph"
	"believer/movies/db/dbtest"
	"believer/movies/types"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testStats struct {
	db *sqlx.DB
}

// setupStats returns a stats repository fixture backed by an empty test
// database with users 1 and 2. Tests using it skip with -short.
func setupStats(t *testing.T) testStats {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "user", "seen", "rating", "person")

	ts := testStats{db}
	ts.seedUser(t, 1)
	ts.seedUser(t, 2)

	return ts
}

func (ts testStats) seedUser(t *testing.T, id int) {
	t.Helper()
	ts.exec(t, `INSERT INTO "user" (id, username, password_hash, name) VALUES ($1, $2, '', $2)`, id, fmt.Sprintf("user%d", id))
}

// friend adds a Friend of the user and returns their ID.
func (ts testStats) friend(t *testing.T, userID int, name string) int {
	t.Helper()

	var id int

	if err := ts.db.Get(&id, `INSERT INTO friend (user_id, name) VALUES ($1, $2) RETURNING id`, userID, name); err != nil {
		t.Fatal(err)
	}

	return id
}

func (ts testStats) exec(t *testing.T, query string, args ...any) {
	t.Helper()

	if _, err := ts.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func (ts testStats) movie(t *testing.T, title string) int {
	t.Helper()

	var id int

	if err := ts.db.Get(&id, `INSERT INTO movie (title, imdb_id) VALUES ($1, $1) RETURNING id`, title); err != nil {
		t.Fatal(err)
	}

	return id
}

// movieIDs returns the movies' IDs, in order.
func movieIDs(movies types.Movies) []int {
	ids := []int{}

	for _, m := range movies {
		ids = append(ids, m.ID)
	}

	return ids
}

func (ts testStats) watch(t *testing.T, userID int, movieID int, date string) {
	t.Helper()
	ts.exec(t, `INSERT INTO seen (user_id, movie_id, date) VALUES ($1, $2, $3)`, userID, movieID, date)
}

// approximateWatch adds a Watch whose date is a stand-in, such as the day
// the movie was rated.
func (ts testStats) approximateWatch(t *testing.T, userID int, movieID int, date string) {
	t.Helper()
	ts.exec(t, `INSERT INTO seen (user_id, movie_id, date, approximate_date) VALUES ($1, $2, $3, true)`, userID, movieID, date)
}

func (ts testStats) rate(t *testing.T, userID int, movieID int, rating int, createdAt string) {
	t.Helper()
	ts.exec(t, `INSERT INTO rating (user_id, movie_id, rating, created_at) VALUES ($1, $2, $3, $4)`, userID, movieID, rating, createdAt)
}

// person adds a person and returns their ID. Each gets the next original_id,
// which is unique.
func (ts testStats) person(t *testing.T, name string, popularity float64) int {
	t.Helper()

	var id int

	if err := ts.db.Get(&id, `INSERT INTO person (name, original_id, popularity) SELECT $1, COALESCE(MAX(original_id), 0) + 1, $2 FROM person RETURNING id`, name, popularity); err != nil {
		t.Fatal(err)
	}

	return id
}

// credit gives a person a job on a movie.
func (ts testStats) credit(t *testing.T, movieID int, personID int, job string) {
	t.Helper()
	ts.exec(t, `INSERT INTO movie_person (movie_id, person_id, job) VALUES ($1, $2, $3)`, movieID, personID, job)
}

// director adds a person who directed the given movies and returns their ID.
func (ts testStats) director(t *testing.T, name string, movieIDs ...int) int {
	t.Helper()

	id := ts.person(t, name, 0)

	for _, movieID := range movieIDs {
		ts.credit(t, movieID, id, "director")
	}

	return id
}

// watchedAndRated adds a movie that user 1 watched once on date and rated on
// the same date.
func (ts testStats) watchedAndRated(t *testing.T, title string, rating int, date string) int {
	t.Helper()

	id := ts.movie(t, title)
	ts.watch(t, 1, id, date)
	ts.rate(t, 1, id, rating, date)

	return id
}

// bestOfTheYear returns user 1's best of 2024.
func (ts testStats) bestOfTheYear(t *testing.T) []types.ListItem {
	t.Helper()

	items, err := NewStatsRepository(ts.db).GetBestOfTheYear("1", "2024")

	if err != nil {
		t.Fatal(err)
	}

	return items
}

type ratedTitle struct {
	Name   string
	Rating int
}

func ratedTitles(items []types.ListItem) []ratedTitle {
	titles := []ratedTitle{}

	for _, item := range items {
		titles = append(titles, ratedTitle{item.Name, item.Count})
	}

	return titles
}

func TestGetBestOfTheYear(t *testing.T) {
	t.Run("returns the top 10 by rating, earliest watch first", func(t *testing.T) {
		ts := setupStats(t)

		ts.watchedAndRated(t, "Five", 5, "2024-01-01")
		ts.watchedAndRated(t, "Nine late", 9, "2024-05-01")
		ts.watchedAndRated(t, "Ten", 10, "2024-06-01")
		ts.watchedAndRated(t, "Nine early", 9, "2024-02-01")

		// Added in reverse so the order can't come from insertion
		for day := 8; day >= 1; day-- {
			ts.watchedAndRated(t, fmt.Sprintf("Seven %d", day), 7, fmt.Sprintf("2024-03-%02d", day))
		}

		assert.Equal(t, []ratedTitle{
			{"Ten", 10},
			{"Nine early", 9},
			{"Nine late", 9},
			{"Seven 1", 7},
			{"Seven 2", 7},
			{"Seven 3", 7},
			{"Seven 4", 7},
			{"Seven 5", 7},
			{"Seven 6", 7},
			{"Seven 7", 7},
		}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("returns every movie when fewer than 10 are eligible", func(t *testing.T) {
		ts := setupStats(t)

		ts.watchedAndRated(t, "Six", 6, "2024-04-01")
		ts.watchedAndRated(t, "Eight", 8, "2024-07-01")

		assert.Equal(t, []ratedTitle{{"Eight", 8}, {"Six", 6}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("returns nothing when no movies are eligible", func(t *testing.T) {
		ts := setupStats(t)

		ts.watchedAndRated(t, "Last year", 9, "2023-06-01")

		assert.Empty(t, ts.bestOfTheYear(t))
	})

	t.Run("leaves out movies watched twice in the year", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Twice", 9, "2024-02-01")
		ts.watch(t, 1, id, "2024-08-01")
		ts.watchedAndRated(t, "Once", 7, "2024-03-01")

		assert.Equal(t, []ratedTitle{{"Once", 7}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("leaves out movies also watched in another year", func(t *testing.T) {
		ts := setupStats(t)

		earlier := ts.watchedAndRated(t, "Also earlier", 9, "2024-02-01")
		ts.watch(t, 1, earlier, "2023-02-01")
		later := ts.watchedAndRated(t, "Also later", 9, "2024-02-01")
		ts.watch(t, 1, later, "2025-02-01")
		ts.watchedAndRated(t, "Only this year", 7, "2024-03-01")

		assert.Equal(t, []ratedTitle{{"Only this year", 7}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("ignores other users' watches and ratings", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Shared", 8, "2024-02-01")
		ts.watch(t, 2, id, "2023-02-01")
		ts.watch(t, 2, id, "2025-02-01")
		ts.rate(t, 2, id, 2, "2025-02-01")

		assert.Equal(t, []ratedTitle{{"Shared", 8}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("uses the latest rating of a movie rated again", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Rated again", 6, "2024-02-01")
		ts.rate(t, 1, id, 10, "2024-09-01")
		ts.watchedAndRated(t, "Nine", 9, "2024-01-01")

		assert.Equal(t, []ratedTitle{{"Rated again", 10}, {"Nine", 9}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("uses the latest rating even when it is lower", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Rated down", 9, "2024-02-01")
		ts.rate(t, 1, id, 4, "2024-09-01")
		ts.watchedAndRated(t, "Six", 6, "2024-01-01")

		assert.Equal(t, []ratedTitle{{"Six", 6}, {"Rated down", 4}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("uses the last added rating when two share a creation time", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Same time", 5, "2024-02-01")
		ts.rate(t, 1, id, 8, "2024-02-01")

		assert.Equal(t, []ratedTitle{{"Same time", 8}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("orders movies with the same rating and watch time by when they were added", func(t *testing.T) {
		ts := setupStats(t)

		for i := 1; i <= 11; i++ {
			ts.watchedAndRated(t, fmt.Sprintf("Tied %02d", i), 7, "2024-02-01")
		}

		titles := ratedTitles(ts.bestOfTheYear(t))

		assert.Len(t, titles, 10)
		assert.Equal(t, ratedTitle{"Tied 01", 7}, titles[0])
		assert.Equal(t, ratedTitle{"Tied 10", 7}, titles[9])
	})

	t.Run("leaves out approximate Watches", func(t *testing.T) {
		ts := setupStats(t)

		approx := ts.movie(t, "Approximate")
		ts.approximateWatch(t, 1, approx, "2024-02-01")
		ts.rate(t, 1, approx, 10, "2024-02-01")
		ts.watchedAndRated(t, "Exact", 7, "2024-03-01")

		assert.Equal(t, []ratedTitle{{"Exact", 7}}, ratedTitles(ts.bestOfTheYear(t)))
	})

	t.Run("leaves out a rewatch of an approximate Watch", func(t *testing.T) {
		ts := setupStats(t)

		// Filtering approximate_date in WHERE instead of HAVING would drop
		// the approximate Watch and miscount the exact rewatch as watched once
		priorYear := ts.watchedAndRated(t, "Approximate earlier", 10, "2024-02-01")
		ts.approximateWatch(t, 1, priorYear, "2020-02-01")

		sameYear := ts.watchedAndRated(t, "Approximate same year", 9, "2024-06-01")
		ts.approximateWatch(t, 1, sameYear, "2024-01-01")

		ts.watchedAndRated(t, "Once", 7, "2024-03-01")

		assert.Equal(t, []ratedTitle{{"Once", 7}}, ratedTitles(ts.bestOfTheYear(t)))
	})
}

// ratingCounts maps each Rating with movies to how many it has.
func ratingCounts(t *testing.T, data []graph.GraphData, err error) map[string]int {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}

	for _, d := range data {
		if d.Value > 0 {
			counts[d.Label] = d.Value
		}
	}

	return counts
}

func TestGetRatings(t *testing.T) {
	t.Run("counts a movie rated again once, under its latest rating", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Rated down", 10, "2024-02-01")
		ts.rate(t, 1, id, 9, "2024-09-01")
		ts.watchedAndRated(t, "Nine", 9, "2024-03-01")
		ts.rate(t, 2, id, 3, "2025-01-01")

		data, err := NewStatsRepository(ts.db).GetRatings("1")

		assert.Equal(t, map[string]int{"9": 2}, ratingCounts(t, data, err))
	})
}

func TestGetRatingsThisYear(t *testing.T) {
	t.Run("counts a movie rated again once, under its latest rating", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Rated down", 10, "2024-02-01")
		ts.rate(t, 1, id, 9, "2024-09-01")
		ts.watchedAndRated(t, "Eight", 8, "2024-03-01")
		ts.rate(t, 2, id, 3, "2025-01-01")

		data, err := NewStatsRepository(ts.db).GetRatingsThisYear("1", "2024-01-01")

		assert.Equal(t, map[string]int{"9": 1, "8": 1}, ratingCounts(t, data, err))
	})

	t.Run("counts a movie watched twice in the year once", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.watchedAndRated(t, "Twice", 7, "2024-02-01")
		ts.watch(t, 1, id, "2024-08-01")

		data, err := NewStatsRepository(ts.db).GetRatingsThisYear("1", "2024-01-01")

		assert.Equal(t, map[string]int{"7": 1}, ratingCounts(t, data, err))
	})

	t.Run("leaves out movies not watched in the year", func(t *testing.T) {
		ts := setupStats(t)

		ts.watchedAndRated(t, "Last year", 7, "2023-02-01")

		data, err := NewStatsRepository(ts.db).GetRatingsThisYear("1", "2024-01-01")

		assert.Empty(t, ratingCounts(t, data, err))
	})

	t.Run("leaves out approximate Watches", func(t *testing.T) {
		ts := setupStats(t)

		approx := ts.movie(t, "Approximate")
		ts.approximateWatch(t, 1, approx, "2024-02-01")
		ts.rate(t, 1, approx, 9, "2024-02-01")

		both := ts.watchedAndRated(t, "Both", 7, "2024-04-01")
		ts.approximateWatch(t, 1, both, "2024-01-01")

		ts.watchedAndRated(t, "Exact", 8, "2024-03-01")

		data, err := NewStatsRepository(ts.db).GetRatingsThisYear("1", "2024-01-01")

		assert.Equal(t, map[string]int{"8": 1, "7": 1}, ratingCounts(t, data, err))
	})
}

func TestGetHighestRankedPersonByJob(t *testing.T) {
	t.Run("counts a movie rated again once, with its latest rating", func(t *testing.T) {
		ts := setupStats(t)

		rated := ts.watchedAndRated(t, "Rated down", 10, "2024-02-01")
		ts.rate(t, 1, rated, 6, "2024-09-01")
		eight := ts.watchedAndRated(t, "Eight", 8, "2024-03-01")
		ts.rate(t, 2, eight, 1, "2025-01-01")
		ts.director(t, "Director", rated, eight)

		persons, err := NewStatsRepository(ts.db).GetHighestRankedPersonByJob("1", "director")

		if err != nil {
			t.Fatal(err)
		}

		assert.Len(t, persons, 1)
		assert.Equal(t, "Director", persons[0].Name)
		assert.Equal(t, 2, persons[0].Appearances)
		assert.Equal(t, 14, persons[0].TotalRating)
	})

	t.Run("ranks by average weighted by appearances, top 10", func(t *testing.T) {
		ts := setupStats(t)

		// 8 × log(3) beats 10 × log(2), so ranking by plain average fails
		ts.director(t, "Steady",
			ts.watchedAndRated(t, "Eight 1", 8, "2024-01-01"),
			ts.watchedAndRated(t, "Eight 2", 8, "2024-01-02"),
			ts.watchedAndRated(t, "Eight 3", 8, "2024-01-03"))
		ts.director(t, "Brilliant",
			ts.watchedAndRated(t, "Ten 1", 10, "2024-02-01"),
			ts.watchedAndRated(t, "Ten 2", 10, "2024-02-02"))

		// Ten more, ranked below, so the cutoff leaves the last one out
		for i := range 10 {
			ts.director(t, fmt.Sprintf("Fair %d", i),
				ts.watchedAndRated(t, fmt.Sprintf("Fair %d a", i), 10-i, "2024-03-01"),
				ts.watchedAndRated(t, fmt.Sprintf("Fair %d b", i), 1, "2024-03-02"))
		}

		persons, err := NewStatsRepository(ts.db).GetHighestRankedPersonByJob("1", "director")

		require.NoError(t, err)
		require.Len(t, persons, 10)
		assert.Equal(t, "Steady", persons[0].Name)
		assert.Equal(t, 24, persons[0].TotalRating)
		assert.InDelta(t, 8*math.Log10(3), persons[0].WeightedAverageRating, 1e-9)
		assert.Equal(t, "Brilliant", persons[1].Name)
		assert.Equal(t, "Fair 7", persons[9].Name)
	})

	t.Run("breaks ties on the weighted average by ID", func(t *testing.T) {
		ts := setupStats(t)

		tied := make([]int, 15)

		for i := range tied {
			tied[i] = ts.director(t, "Tied")
		}

		// Credited in reverse ID order, so the order of the rows doesn't
		// pass for the tiebreak
		for i := len(tied) - 1; i >= 0; i-- {
			ts.credit(t, ts.watchedAndRated(t, fmt.Sprintf("Tied %d a", i), 7, "2024-01-01"), tied[i], "director")
			ts.credit(t, ts.watchedAndRated(t, fmt.Sprintf("Tied %d b", i), 7, "2024-01-02"), tied[i], "director")
		}

		// With statistics the planner groups by hashing, as it does on
		// production data. Unanalyzed, it groups by sorting on person_id,
		// which returns ties in ID order without a tiebreak.
		ts.exec(t, `ANALYZE rating, movie_person`)

		persons, err := NewStatsRepository(ts.db).GetHighestRankedPersonByJob("1", "director")

		require.NoError(t, err)

		ids := make([]int, len(persons))

		for i, p := range persons {
			ids[i] = p.ID
		}

		// More ties than the top 10, so the cutoff picks the lowest IDs
		assert.Equal(t, tied[:10], ids)
	})
}

// imdbMovie adds a movie with an IMDb rating, stored as text like production
// stores it, and returns its ID.
func (ts testStats) imdbMovie(t *testing.T, title string, imdbRating any) int {
	t.Helper()

	var id int

	if err := ts.db.Get(&id, `INSERT INTO movie (title, imdb_id, imdb_rating) VALUES ($1, $1, $2) RETURNING id`, title, imdbRating); err != nil {
		t.Fatal(err)
	}

	return id
}

// ratedAgainstIMDb adds a movie with an IMDb rating that user 1 rated.
func (ts testStats) ratedAgainstIMDb(t *testing.T, title string, imdbRating string, rating int) int {
	t.Helper()

	id := ts.imdbMovie(t, title, imdbRating)
	ts.rate(t, 1, id, rating, "2024-01-01")

	return id
}

func titlesOf(takes []types.HotTake) []string {
	titles := []string{}

	for _, take := range takes {
		titles = append(titles, take.Title)
	}

	return titles
}

// hotTakes returns user 1's hot takes.
func (ts testStats) hotTakes(t *testing.T) types.HotTakes {
	t.Helper()

	takes, err := NewStatsRepository(ts.db).GetHotTakes("1")
	require.NoError(t, err)

	return takes
}

func TestGetHotTakes(t *testing.T) {
	t.Run("returns the top 10 above IMDb and the top 10 below", func(t *testing.T) {
		ts := setupStats(t)

		// Eleven each way, so the cutoff leaves the smallest one out
		for i := range 11 {
			ts.ratedAgainstIMDb(t, fmt.Sprintf("Above %02d", i), fmt.Sprintf("%.1f", 1+float64(i)/10), 10)
			ts.ratedAgainstIMDb(t, fmt.Sprintf("Below %02d", i), fmt.Sprintf("%.1f", 9.9-float64(i)/10), 1)
		}

		ts.ratedAgainstIMDb(t, "Agrees", "7.0", 7)

		takes := ts.hotTakes(t)

		assert.Equal(t, []string{
			"Above 00", "Above 01", "Above 02", "Above 03", "Above 04",
			"Above 05", "Above 06", "Above 07", "Above 08", "Above 09",
		}, titlesOf(takes.Above))
		assert.Equal(t, []string{
			"Below 00", "Below 01", "Below 02", "Below 03", "Below 04",
			"Below 05", "Below 06", "Below 07", "Below 08", "Below 09",
		}, titlesOf(takes.Below))
	})

	t.Run("returns the ratings and their exact difference", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.ratedAgainstIMDb(t, "Vertical Limit", "5.9", 9)

		assert.Equal(t, types.HotTakes{
			Above: []types.HotTake{{
				ID:         id,
				Title:      "Vertical Limit",
				Rating:     9,
				IMDbRating: 5.9,
				Difference: 3.1,
			}},
		}, ts.hotTakes(t))
	})

	t.Run("leaves out movies without an IMDb rating", func(t *testing.T) {
		ts := setupStats(t)

		for _, imdbRating := range []any{nil, "", "0"} {
			ts.rate(t, 1, ts.imdbMovie(t, fmt.Sprintf("No rating %v", imdbRating), imdbRating), 9, "2024-01-01")
		}

		ts.ratedAgainstIMDb(t, "Rated", "6.0", 9)

		takes := ts.hotTakes(t)

		assert.Equal(t, []string{"Rated"}, titlesOf(takes.Above))
		assert.Empty(t, takes.Below)
	})

	t.Run("uses the latest rating of a movie rated again", func(t *testing.T) {
		ts := setupStats(t)

		// The earlier rating is far above IMDb, the latest below it
		id := ts.ratedAgainstIMDb(t, "Rated down", "7.0", 10)
		ts.rate(t, 1, id, 5, "2024-09-01")

		takes := ts.hotTakes(t)

		assert.Empty(t, takes.Above)
		require.Len(t, takes.Below, 1)
		assert.Equal(t, 5, takes.Below[0].Rating)
		assert.InDelta(t, -2.0, takes.Below[0].Difference, 1e-9)
	})

	t.Run("ignores other users' ratings", func(t *testing.T) {
		ts := setupStats(t)

		id := ts.imdbMovie(t, "Theirs", "5.0")
		ts.rate(t, 2, id, 10, "2024-01-01")

		assert.Equal(t, types.HotTakes{}, ts.hotTakes(t))
	})

	t.Run("breaks ties on the difference by ID", func(t *testing.T) {
		ts := setupStats(t)

		// More than twice the cutoff each way, so Postgres sorts with a
		// bounded heap, which doesn't keep the rows' order
		above := make([]int, 25)
		below := make([]int, 25)

		for i := range above {
			above[i] = ts.imdbMovie(t, fmt.Sprintf("Above %02d", i), "5.0")
			below[i] = ts.imdbMovie(t, fmt.Sprintf("Below %02d", i), "5.0")
		}

		// Rated in reverse ID order, so the order of the rows doesn't pass
		// for the tiebreak
		for i := len(above) - 1; i >= 0; i-- {
			ts.rate(t, 1, below[i], 2, "2024-01-01")
			ts.rate(t, 1, above[i], 8, "2024-01-01")
		}

		ts.exec(t, `ANALYZE rating, movie`)

		takes := ts.hotTakes(t)

		assert.Equal(t, []string{
			"Above 00", "Above 01", "Above 02", "Above 03", "Above 04",
			"Above 05", "Above 06", "Above 07", "Above 08", "Above 09",
		}, titlesOf(takes.Above))
		assert.Equal(t, []string{
			"Below 00", "Below 01", "Below 02", "Below 03", "Below 04",
			"Below 05", "Below 06", "Below 07", "Below 08", "Below 09",
		}, titlesOf(takes.Below))
	})
}

func TestGetIMDbComparison(t *testing.T) {
	t.Run("averages the latest ratings minus IMDb's", func(t *testing.T) {
		ts := setupStats(t)

		ts.ratedAgainstIMDb(t, "Above", "6.5", 9)
		ts.ratedAgainstIMDb(t, "Below", "8.0", 7)
		id := ts.ratedAgainstIMDb(t, "Rated down", "7.0", 10)
		ts.rate(t, 1, id, 6, "2024-09-01")
		ts.rate(t, 1, ts.imdbMovie(t, "No rating", "0"), 1, "2024-01-01")
		ts.rate(t, 2, ts.imdbMovie(t, "Theirs", "5.0"), 10, "2024-01-01")

		comparison, err := NewStatsRepository(ts.db).GetIMDbComparison("1")

		require.NoError(t, err)
		assert.Equal(t, 3, comparison.Movies)
		// (2.5 - 1.0 - 1.0) / 3
		assert.InDelta(t, 0.5/3, comparison.AverageDifference, 1e-9)
	})

	t.Run("is zero without rated movies", func(t *testing.T) {
		ts := setupStats(t)

		comparison, err := NewStatsRepository(ts.db).GetIMDbComparison("1")

		require.NoError(t, err)
		assert.Equal(t, types.IMDbComparison{}, comparison)
	})
}

func (ts testStats) streaks(t *testing.T) types.Streaks {
	t.Helper()

	streaks, err := NewStatsRepository(ts.db).GetStreaks("1")
	require.NoError(t, err)

	return streaks
}

func day(t *testing.T, nt sql.NullTime) string {
	t.Helper()

	if !nt.Valid {
		return ""
	}

	return nt.Time.Format("2006-01-02")
}

func TestGetStreaks(t *testing.T) {
	t.Run("finds the most consecutive days with a Watch", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		for _, date := range []string{"2024-01-01", "2024-01-02", "2024-01-03"} {
			ts.watch(t, 1, id, date)
		}

		// Four days over a year end, with two Watches on one of them, so
		// counting Watches rather than days gives the wrong streak
		for _, date := range []string{"2024-12-30", "2024-12-31", "2024-12-31 22:00", "2025-01-01", "2025-01-02"} {
			ts.watch(t, 1, id, date)
		}

		ts.watch(t, 1, id, "2025-03-01")

		s := ts.streaks(t)

		assert.Equal(t, 4, s.StreakDays)
		assert.Equal(t, "2024-12-30", day(t, s.StreakStart))
		assert.Equal(t, "2025-01-02", day(t, s.StreakEnd))
	})

	t.Run("finds the most days without a Watch between two", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		for _, date := range []string{"2024-01-01", "2024-01-11", "2024-03-01 23:00", "2024-03-05"} {
			ts.watch(t, 1, id, date)
		}

		s := ts.streaks(t)

		// January 12 to February 29
		assert.Equal(t, 49, s.BreakDays)
		assert.Equal(t, "2024-01-11", day(t, s.BreakStart))
		assert.Equal(t, "2024-03-01", day(t, s.BreakEnd))
	})

	t.Run("finds the day with the most Watches", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		for _, date := range []string{"2024-01-01", "2024-01-01 12:00", "2024-02-01 10:00", "2024-02-01 14:00", "2024-02-01 23:59"} {
			ts.watch(t, 1, id, date)
		}

		s := ts.streaks(t)

		assert.Equal(t, 3, s.BusiestDayWatches)
		assert.Equal(t, "2024-02-01", day(t, s.BusiestDay))
	})

	t.Run("counts the days with more than one Watch", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		// Exactly two on one day counts, so "more than two" gives the wrong
		// count, and so does counting the Watches on those days
		for _, date := range []string{"2024-01-01", "2024-01-01 21:00", "2024-01-02", "2024-02-01 10:00", "2024-02-01 14:00", "2024-02-01 23:59"} {
			ts.watch(t, 1, id, date)
		}

		assert.Equal(t, 2, ts.streaks(t).BingeDays)
	})

	t.Run("breaks ties with the earliest record", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		// Added latest first, so the order of the rows doesn't pass for the
		// tiebreak. Two-day streaks with two Watches on their first day, ten
		// days apart.
		for _, start := range []string{"2024-03-01", "2024-02-10", "2024-01-21", "2024-01-01"} {
			date, err := time.Parse("2006-01-02", start)
			require.NoError(t, err)

			ts.watch(t, 1, id, date.Format(time.DateOnly))
			ts.watch(t, 1, id, date.Format(time.DateOnly)+" 12:00")
			ts.watch(t, 1, id, date.AddDate(0, 0, 1).Format(time.DateOnly))
		}

		ts.exec(t, `ANALYZE seen`)

		s := ts.streaks(t)

		assert.Equal(t, "2024-01-01", day(t, s.StreakStart))
		assert.Equal(t, "2024-01-02", day(t, s.BreakStart))
		assert.Equal(t, "2024-01-01", day(t, s.BusiestDay))
	})

	t.Run("leaves out approximate Watches", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		for _, date := range []string{"2023-12-30", "2023-12-30 12:00", "2023-12-31"} {
			ts.approximateWatch(t, 1, id, date)
		}

		ts.watch(t, 1, id, "2024-01-01")
		ts.watch(t, 1, id, "2024-02-01")

		s := ts.streaks(t)

		assert.Equal(t, 1, s.StreakDays)
		assert.Equal(t, "2024-01-01", day(t, s.StreakStart))
		assert.Equal(t, 1, s.BusiestDayWatches)
		assert.Equal(t, 0, s.BingeDays)
		assert.Equal(t, "2024-01-01", day(t, s.BreakStart))
	})

	t.Run("counts exact Watches before 2012", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		for _, date := range []string{"2005-03-01", "2005-03-02", "2005-03-03"} {
			ts.watch(t, 1, id, date)
		}

		ts.watch(t, 1, id, "2024-01-01")

		s := ts.streaks(t)

		assert.Equal(t, 3, s.StreakDays)
		assert.Equal(t, "2005-03-01", day(t, s.StreakStart))
	})

	t.Run("ignores other users' Watches", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		ts.watch(t, 1, id, "2024-01-01")
		ts.watch(t, 1, id, "2024-01-05")

		for _, date := range []string{"2024-01-02", "2024-01-02 12:00", "2024-01-03"} {
			ts.watch(t, 2, id, date)
		}

		s := ts.streaks(t)

		assert.Equal(t, 1, s.StreakDays)
		assert.Equal(t, 3, s.BreakDays)
		assert.Equal(t, 1, s.BusiestDayWatches)
		assert.Equal(t, 0, s.BingeDays)
	})

	t.Run("has no break with a single day of Watches", func(t *testing.T) {
		ts := setupStats(t)
		ts.watch(t, 1, ts.movie(t, "Movie"), "2024-01-01")

		s := ts.streaks(t)

		assert.Equal(t, 1, s.StreakDays)
		assert.Equal(t, 0, s.BreakDays)
		assert.False(t, s.BreakStart.Valid)
	})

	t.Run("has no records without Watches", func(t *testing.T) {
		ts := setupStats(t)

		assert.Equal(t, types.Streaks{}, ts.streaks(t))
	})
}

// cast credits people as the movie's cast in billing order.
func (ts testStats) cast(t *testing.T, movieID int, personIDs ...int) {
	t.Helper()

	for _, personID := range personIDs {
		ts.credit(t, movieID, personID, "cast")
	}
}

func pairNames(t *testing.T, pairs []types.PersonPair, err error) []string {
	t.Helper()
	require.NoError(t, err)

	names := []string{}

	for _, p := range pairs {
		names = append(names, fmt.Sprintf("%s & %s (%d)", p.ActorName, p.DirectorName, p.Movies))
	}

	return names
}

func TestGetActorDirectorPairs(t *testing.T) {
	t.Run("counts the movies each pair made, most first", func(t *testing.T) {
		ts := setupStats(t)

		bale := ts.person(t, "Christian Bale", 0)
		caine := ts.person(t, "Michael Caine", 0)
		movies := []int{
			ts.watchedAndRated(t, "Batman Begins", 8, "2024-01-01"),
			ts.watchedAndRated(t, "The Dark Knight", 9, "2024-01-02"),
			ts.watchedAndRated(t, "The Prestige", 9, "2024-01-03"),
		}

		ts.director(t, "Christopher Nolan", movies...)
		ts.cast(t, movies[0], bale, caine)
		ts.cast(t, movies[1], bale, caine)
		ts.cast(t, movies[2], caine, bale)

		// A rewatch counts the movie once
		ts.watch(t, 1, movies[2], "2024-06-01")

		pairs, err := NewStatsRepository(ts.db).GetActorDirectorPairs("1")

		// Ordered by ID within a count, and Bale was added first
		assert.Equal(t, []string{
			"Christian Bale & Christopher Nolan (3)",
			"Michael Caine & Christopher Nolan (3)",
		}, pairNames(t, pairs, err))
	})

	t.Run("leaves out pairs with a single movie", func(t *testing.T) {
		ts := setupStats(t)

		once := ts.watchedAndRated(t, "Once", 8, "2024-01-01")
		ts.director(t, "Director", once)
		ts.cast(t, once, ts.person(t, "Actor", 0))

		pairs, err := NewStatsRepository(ts.db).GetActorDirectorPairs("1")

		assert.Empty(t, pairNames(t, pairs, err))
	})

	t.Run("counts the top 5 billed cast only", func(t *testing.T) {
		ts := setupStats(t)

		billed := make([]int, 6)

		for i := range billed {
			billed[i] = ts.person(t, fmt.Sprintf("Billed %d", i+1), 0)
		}

		first := ts.watchedAndRated(t, "First", 8, "2024-01-01")
		second := ts.watchedAndRated(t, "Second", 8, "2024-01-02")
		ts.director(t, "Director", first, second)
		ts.cast(t, first, billed...)
		// Billed sixth here too, but fifth would count
		ts.cast(t, second, billed...)

		pairs, err := NewStatsRepository(ts.db).GetActorDirectorPairs("1")

		assert.Equal(t, []string{
			"Billed 1 & Director (2)",
			"Billed 2 & Director (2)",
			"Billed 3 & Director (2)",
			"Billed 4 & Director (2)",
			"Billed 5 & Director (2)",
		}, pairNames(t, pairs, err))
	})

	t.Run("leaves out actors who directed themselves", func(t *testing.T) {
		ts := setupStats(t)

		first := ts.watchedAndRated(t, "First", 8, "2024-01-01")
		second := ts.watchedAndRated(t, "Second", 8, "2024-01-02")
		eastwood := ts.director(t, "Clint Eastwood", first, second)
		ts.cast(t, first, eastwood)
		ts.cast(t, second, eastwood)

		pairs, err := NewStatsRepository(ts.db).GetActorDirectorPairs("1")

		assert.Empty(t, pairNames(t, pairs, err))
	})

	t.Run("counts the user's watched movies only", func(t *testing.T) {
		ts := setupStats(t)

		actor := ts.person(t, "Actor", 0)
		mine := ts.watchedAndRated(t, "Mine", 8, "2024-01-01")
		theirs := ts.movie(t, "Theirs")
		unseen := ts.movie(t, "Unseen")
		ts.watch(t, 2, theirs, "2024-01-01")
		ts.director(t, "Director", mine, theirs, unseen)

		for _, id := range []int{mine, theirs, unseen} {
			ts.cast(t, id, actor)
		}

		pairs, err := NewStatsRepository(ts.db).GetActorDirectorPairs("1")

		assert.Empty(t, pairNames(t, pairs, err))
	})

	t.Run("returns the top 10, ties by actor and director ID", func(t *testing.T) {
		ts := setupStats(t)

		directors := make([]int, 5)

		for i := range directors {
			directors[i] = ts.person(t, fmt.Sprintf("Director %c", 'A'+i), 0)
		}

		actors := make([]int, 5)

		for i := range actors {
			actors[i] = ts.person(t, fmt.Sprintf("Actor %d", i), 0)
		}

		// Credited in reverse ID order, so the order of the rows doesn't
		// pass for the tiebreak. Five actors stay within the top 5 billed,
		// and with five directors make 25 pairs: more than twice the cutoff,
		// so Postgres sorts with a bounded heap, which doesn't keep the
		// rows' order.
		for _, movie := range []int{
			ts.watchedAndRated(t, "First", 8, "2024-01-01"),
			ts.watchedAndRated(t, "Second", 8, "2024-01-02"),
		} {
			for i := len(directors) - 1; i >= 0; i-- {
				ts.credit(t, movie, directors[i], "director")
			}

			for i := len(actors) - 1; i >= 0; i-- {
				ts.credit(t, movie, actors[i], "cast")
			}
		}

		// A third movie puts the pair with the highest IDs on top
		third := ts.watchedAndRated(t, "Third", 8, "2024-01-03")
		ts.credit(t, third, directors[4], "director")
		ts.cast(t, third, actors[4])

		ts.exec(t, `ANALYZE movie_person, seen`)

		pairs, err := NewStatsRepository(ts.db).GetActorDirectorPairs("1")

		assert.Equal(t, []string{
			"Actor 4 & Director E (3)",
			"Actor 0 & Director A (2)",
			"Actor 0 & Director B (2)",
			"Actor 0 & Director C (2)",
			"Actor 0 & Director D (2)",
			"Actor 0 & Director E (2)",
			"Actor 1 & Director A (2)",
			"Actor 1 & Director B (2)",
			"Actor 1 & Director C (2)",
			"Actor 1 & Director D (2)",
		}, pairNames(t, pairs, err))
	})
}

func TestGetSeenWith(t *testing.T) {
	ts := setupStats(t)

	heat := ts.movie(t, "Heat")
	alien := ts.movie(t, "Alien")

	// watchWith logs a Watch by userID together with friendID
	watchWith := func(userID int, movieID int, friendID int, date string, approximate bool) {
		var seenID int
		require.NoError(t, ts.db.Get(&seenID, `INSERT INTO seen (user_id, movie_id, date, approximate_date) VALUES ($1, $2, $3, $4) RETURNING id`, userID, movieID, date, approximate))
		ts.exec(t, `INSERT INTO seen_with (seen_id, friend_id) VALUES ($1, $2)`, seenID, friendID)
	}

	// Both users have a Friend called Sam, who are different people
	watchWith(1, heat, ts.friend(t, 1, "Sam"), "2020-01-01", false)
	sam := ts.friend(t, 2, "Sam")
	watchWith(2, heat, sam, "2020-01-01", false)
	watchWith(2, alien, sam, "2021-06-15", false)
	// Approximate Watch in 2020 counts in All, but is excluded when filtering by 2020
	watchWith(2, alien, sam, "2020-05-01", true)

	// Kim is linked to user 1 both ways, so they link to their Profile
	kim := ts.friend(t, 2, "Kim")
	watchWith(2, heat, kim, "2020-01-01", false)
	ts.exec(t, `UPDATE friend SET link_username = 'user1', linked_user_id = 1 WHERE id = $1`, kim)
	ts.exec(t, `INSERT INTO friend (user_id, name, link_username, linked_user_id) VALUES (1, 'Two', 'user2', 2)`)

	repo := NewStatsRepository(ts.db)

	all, err := repo.GetSeenWith("2", "All")
	require.NoError(t, err)
	assert.Equal(t, []types.ListItem{
		{Name: "Sam", Count: 3},
		{Name: "Kim", ID: strconv.Itoa(kim), Count: 1},
	}, all)

	y2020, err := repo.GetSeenWith("2", "2020")
	require.NoError(t, err)
	assert.Equal(t, []types.ListItem{
		{Name: "Sam", Count: 1},
		{Name: "Kim", ID: strconv.Itoa(kim), Count: 1},
	}, y2020)

	y2021, err := repo.GetSeenWith("2", "2021")
	require.NoError(t, err)
	assert.Equal(t, []types.ListItem{
		{Name: "Sam", Count: 1},
	}, y2021)
}

func TestGetWatchedByYear(t *testing.T) {
	ts := setupStats(t)
	id := ts.movie(t, "Movie")

	ts.watch(t, 1, id, "2005-03-07 20:00")
	ts.watch(t, 1, id, "2024-01-02 20:00")
	ts.watch(t, 1, id, "2024-01-03 20:00")
	// A stand-in date, and another user's Watch
	ts.approximateWatch(t, 1, id, "2011-08-10 12:00")
	ts.approximateWatch(t, 1, id, "2024-01-08 12:00")
	ts.watch(t, 2, id, "2024-01-08 20:00")

	data, err := NewStatsRepository(ts.db).GetWatchedByYear("1")
	require.NoError(t, err)

	assert.Equal(t, []graph.GraphData{
		{Label: "2005", Value: 1},
		{Label: "2024", Value: 2},
	}, data)
}

func TestGetWatchedByWeekday(t *testing.T) {
	ts := setupStats(t)
	id := ts.movie(t, "Movie")

	ts.watch(t, 1, id, "2005-03-07 20:00")
	ts.watch(t, 1, id, "2024-01-02 20:00")
	ts.watch(t, 1, id, "2024-01-03 20:00")
	// A stand-in date, and another user's Watch, both on a Monday
	ts.approximateWatch(t, 1, id, "2024-01-08 12:00")
	ts.watch(t, 2, id, "2024-01-08 20:00")

	weekdays := func(year string) map[string]int {
		data, err := NewStatsRepository(ts.db).GetWatchedByWeekday("1", year)
		require.NoError(t, err)

		counts := map[string]int{}

		for _, d := range data {
			if d.Value > 0 {
				counts[d.Label] = d.Value
			}
		}

		return counts
	}

	assert.Equal(t, map[string]int{"Monday": 1, "Tuesday": 1, "Wednesday": 1}, weekdays("All"))
	assert.Equal(t, map[string]int{"Tuesday": 1, "Wednesday": 1}, weekdays("2024-09-10 00:00:00"))
	assert.Equal(t, map[string]int{"Monday": 1}, weekdays("2005-09-10 00:00:00"))
}

func TestGetWatchedThisYearByMonth(t *testing.T) {
	ts := setupStats(t)
	id := ts.movie(t, "Movie")

	ts.watch(t, 1, id, "2024-01-05 20:00")
	ts.watch(t, 1, id, "2024-01-20 20:00")
	ts.watch(t, 1, id, "2024-03-10 20:00")
	// Approximate Watches in a month with exact Watches and in a month with
	// none, so dropping the month from the join fails the 12-month check
	ts.approximateWatch(t, 1, id, "2024-01-12 12:00")
	ts.approximateWatch(t, 1, id, "2024-02-15 12:00")
	ts.watch(t, 1, id, "2023-01-10 20:00")
	ts.watch(t, 2, id, "2024-01-10 20:00")

	data, err := NewStatsRepository(ts.db).GetWatchedThisYearByMonth("1", "2024-06-01")
	require.NoError(t, err)
	require.Len(t, data, 12)

	assert.Equal(t, []graph.GraphData{
		{Label: "Jan", Value: 2},
		{Label: "Feb", Value: 0},
		{Label: "Mar", Value: 1},
		{Label: "Apr", Value: 0},
		{Label: "May", Value: 0},
		{Label: "Jun", Value: 0},
		{Label: "Jul", Value: 0},
		{Label: "Aug", Value: 0},
		{Label: "Sep", Value: 0},
		{Label: "Oct", Value: 0},
		{Label: "Nov", Value: 0},
		{Label: "Dec", Value: 0},
	}, data)
}

func TestGetMoviesByYear(t *testing.T) {
	movieWithRelease := func(t *testing.T, ts testStats, title string, releaseDate any) int {
		t.Helper()

		var id int
		require.NoError(t, ts.db.Get(&id, `INSERT INTO movie (title, imdb_id, release_date) VALUES ($1, $1, $2) RETURNING id`, title, releaseDate))

		return id
	}

	t.Run("counts watched movies by release year and ignores movies without a release date", func(t *testing.T) {
		ts := setupStats(t)

		heat := movieWithRelease(t, ts, "Heat", "1995-12-15")
		se7en := movieWithRelease(t, ts, "Se7en", "1995-09-22")
		dune := movieWithRelease(t, ts, "Dune", "2021-09-15")
		undated := movieWithRelease(t, ts, "Undated", nil)
		theirs := movieWithRelease(t, ts, "Theirs", "1999-03-31")

		// Heat watched twice counts once; undated has NULL release_date
		ts.watch(t, 1, heat, "2024-01-01")
		ts.watch(t, 1, heat, "2024-06-01")
		ts.watch(t, 1, se7en, "2023-05-01")
		ts.watch(t, 1, dune, "2024-03-01")
		ts.watch(t, 1, undated, "2024-04-01")
		ts.watch(t, 2, theirs, "2024-01-01")

		repo := NewStatsRepository(ts.db)

		all, err := repo.GetMoviesByYear("1", "All")
		require.NoError(t, err)
		assert.Equal(t, []graph.GraphData{
			{Label: "2021", Value: 1},
			{Label: "1995", Value: 2},
		}, all)

		only2024, err := repo.GetMoviesByYear("1", "2024")
		require.NoError(t, err)
		assert.Equal(t, []graph.GraphData{
			{Label: "2021", Value: 1},
			{Label: "1995", Value: 1},
		}, only2024)
	})

	t.Run("returns empty when the only watched movie has no release date", func(t *testing.T) {
		ts := setupStats(t)

		undated := movieWithRelease(t, ts, "Undated", nil)
		ts.watch(t, 1, undated, "2024-01-01")

		data, err := NewStatsRepository(ts.db).GetMoviesByYear("1", "All")
		require.NoError(t, err)
		assert.Empty(t, data)
	})

	t.Run("leaves out approximate Watches for a specific year, keeps them for All", func(t *testing.T) {
		ts := setupStats(t)

		exact1995 := movieWithRelease(t, ts, "Heat", "1995-12-15")
		approx1995 := movieWithRelease(t, ts, "Se7en", "1995-09-22")
		approx1999 := movieWithRelease(t, ts, "The Matrix", "1999-03-31")
		lastYear := movieWithRelease(t, ts, "Mulholland Drive", "2001-10-19")

		ts.watch(t, 1, exact1995, "2024-02-01")
		ts.approximateWatch(t, 1, approx1995, "2024-03-01")
		ts.approximateWatch(t, 1, approx1999, "2024-04-01")
		ts.watch(t, 1, lastYear, "2023-05-01")
		ts.watch(t, 2, approx1999, "2024-05-01")

		repo := NewStatsRepository(ts.db)

		yearData, err := repo.GetMoviesByYear("1", "2024")
		require.NoError(t, err)
		assert.Equal(t, []graph.GraphData{
			{Label: "1995", Value: 1},
		}, yearData)

		allData, err := repo.GetMoviesByYear("1", "All")
		require.NoError(t, err)
		assert.Equal(t, []graph.GraphData{
			{Label: "2001", Value: 1},
			{Label: "1999", Value: 1},
			{Label: "1995", Value: 2},
		}, allData)
	})
}

func TestGetRatingsForYear(t *testing.T) {
	t.Run("lists each movie once at its first Watch in the year", func(t *testing.T) {
		ts := setupStats(t)
		heat := ts.movie(t, "Heat")
		ronin := ts.movie(t, "Ronin")
		thief := ts.movie(t, "Thief")
		ts.rate(t, 1, heat, 8, "2025-03-01")
		ts.rate(t, 1, ronin, 8, "2025-05-01")
		ts.rate(t, 1, thief, 9, "2025-09-01")

		// Heat twice in the year, after a Watch the year before. Ronin between
		// Heat's two Watches, so ordering Heat by any Watch but its first moves
		// it after Ronin.
		ts.watch(t, 1, heat, "2024-12-30 20:00")
		ts.watch(t, 1, heat, "2025-03-01 20:00")
		ts.watch(t, 1, ronin, "2025-05-01 20:00")
		ts.watch(t, 1, heat, "2025-07-01 20:00")
		ts.watch(t, 1, thief, "2025-09-01 20:00")

		movies, err := NewStatsRepository(ts.db).GetRatingsForYear("2025", "1")

		require.NoError(t, err)
		assert.Equal(t, []int{thief, heat, ronin}, movieIDs(movies))
		assertUTC(t, "2025-03-01 20:00", movies[1].WatchedAt.Time)
	})

	t.Run("leaves out approximate Watches", func(t *testing.T) {
		ts := setupStats(t)
		approxOnly := ts.movie(t, "Approximate")
		both := ts.movie(t, "Both")
		exact := ts.movie(t, "Exact")
		ts.rate(t, 1, approxOnly, 10, "2025-01-01")
		ts.rate(t, 1, both, 8, "2025-01-01")
		ts.rate(t, 1, exact, 8, "2025-01-01")

		// Both has an earlier approximate Watch and a later exact Watch, with
		// Exact in between, so keeping the approximate Watch flips their order
		ts.approximateWatch(t, 1, approxOnly, "2025-02-01 12:00")
		ts.approximateWatch(t, 1, both, "2025-01-10 12:00")
		ts.watch(t, 1, exact, "2025-04-01 20:00")
		ts.watch(t, 1, both, "2025-06-01 20:00")

		movies, err := NewStatsRepository(ts.db).GetRatingsForYear("2025", "1")

		require.NoError(t, err)
		assert.Equal(t, []int{exact, both}, movieIDs(movies))
		assertUTC(t, "2025-06-01 20:00", movies[1].WatchedAt.Time)
	})
}

func TestGetTotalWatchedByJobAndYear(t *testing.T) {
	ts := setupStats(t)

	heat := ts.movie(t, "Heat")
	ronin := ts.movie(t, "Ronin")
	alien := ts.movie(t, "Alien")
	approx := ts.movie(t, "Approximate")
	theirs := ts.movie(t, "Theirs")
	pacino := ts.person(t, "Al Pacino", 0)
	deNiro := ts.person(t, "Robert De Niro", 0)
	ts.cast(t, heat, pacino, deNiro)
	ts.cast(t, ronin, deNiro)
	ts.cast(t, alien, ts.person(t, "Sigourney Weaver", 0))
	ts.cast(t, approx, ts.person(t, "Val Kilmer", 0))
	ts.cast(t, theirs, ts.person(t, "Someone Else", 0))
	ts.director(t, "Michael Mann", heat)

	// Heat twice and De Niro in two movies, so counting Watches or credits
	// counts them again. Approximate is left out of 2024 but kept for All.
	ts.watch(t, 1, heat, "2024-01-01")
	ts.watch(t, 1, heat, "2024-06-01")
	ts.watch(t, 1, ronin, "2024-03-01")
	ts.watch(t, 1, alien, "2023-01-01")
	ts.approximateWatch(t, 1, approx, "2024-04-01")
	ts.watch(t, 2, theirs, "2024-01-01")

	for _, tt := range []struct {
		year string
		want int
	}{
		{"2024", 2},
		{"All", 4},
	} {
		items, err := NewStatsRepository(ts.db).GetTotalWatchedByJobAndYear("1", "cast", tt.year)

		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, tt.want, items[0].Count, tt.year)
	}
}

// awardPersonStats returns user 1's most nominated and most winning person.
func (ts testStats) awardPersonStats(t *testing.T) (types.AwardPersonStat, types.AwardPersonStat) {
	t.Helper()

	repo := NewStatsRepository(ts.db)
	nominations, err := repo.GetMostAwardNominations("1")
	require.NoError(t, err)
	wins, err := repo.GetMostAwardWins("1")
	require.NoError(t, err)

	return nominations, wins
}

// award gives a person a winning award for a movie under the spelling name.
func (ts testStats) award(t *testing.T, movie string, category string, name string, personID int) {
	t.Helper()
	ts.exec(t, `INSERT INTO award (imdb_id, name, year, person, person_id, winner) VALUES ($1, $2, '2020', $3, $4, TRUE)`, movie, category, name, personID)
}

func TestGetMostAwardNominationsAndWins(t *testing.T) {
	t.Run("counts a person's awards under every spelling of their name", func(t *testing.T) {
		ts := setupStats(t)

		dune := ts.movie(t, "Dune")
		ts.watch(t, 1, dune, "2024-01-01")
		hoytema := ts.person(t, "Hoyte van Hoytema", 0)
		deakins := ts.person(t, "Roger Deakins", 0)
		ts.cast(t, dune, hoytema, deakins)

		// Four for van Hoytema under two spellings, neither of them his name
		// in person, and three for Deakins: counted per spelling, Deakins wins
		ts.award(t, "Dune", "A", "Hoyte Van Hoytema", hoytema)
		ts.award(t, "Dune", "B", "Hoyte Van Hoytema", hoytema)
		ts.award(t, "Dune", "C", "H. van Hoytema", hoytema)
		ts.award(t, "Dune", "D", "H. van Hoytema", hoytema)
		ts.exec(t, `INSERT INTO award (imdb_id, name, year, person, person_id, winner)
			VALUES ('Dune', 'E', '2020', 'H. van Hoytema', $1, FALSE)`, hoytema)

		for _, category := range []string{"A", "B", "C"} {
			ts.award(t, "Dune", category, "Roger Deakins", deakins)
		}

		nominations, wins := ts.awardPersonStats(t)

		assert.Equal(t, types.AwardPersonStat{Count: 5, ID: hoytema, Name: "Hoyte van Hoytema"}, nominations)
		assert.Equal(t, types.AwardPersonStat{Count: 4, ID: hoytema, Name: "Hoyte van Hoytema"}, wins)
	})

	t.Run("breaks ties by ID", func(t *testing.T) {
		ts := setupStats(t)

		dune := ts.movie(t, "Dune")
		ts.watch(t, 1, dune, "2024-01-01")

		tied := make([]int, 20)

		for i := range tied {
			tied[i] = ts.person(t, fmt.Sprintf("Tied %d", i), 0)
			ts.cast(t, dune, tied[i])
		}

		// Awarded in reverse ID order, so the order of the rows doesn't pass
		// for the tiebreak
		for i := len(tied) - 1; i >= 0; i-- {
			ts.award(t, "Dune", "Best", fmt.Sprintf("Tied %d", i), tied[i])
		}

		// With statistics the planner groups by hashing, as it does on
		// production data. Unanalyzed, it groups by sorting on the ID, and
		// a handful of hashed IDs can still come out in order.
		ts.exec(t, `ANALYZE award, movie_person, person, seen`)

		nominations, wins := ts.awardPersonStats(t)

		assert.Equal(t, tied[0], nominations.ID)
		assert.Equal(t, tied[0], wins.ID)
	})

	t.Run("returns zero without watches", func(t *testing.T) {
		ts := setupStats(t)

		nominations, wins := ts.awardPersonStats(t)

		assert.Equal(t, types.AwardPersonStat{}, nominations)
		assert.Equal(t, types.AwardPersonStat{}, wins)
	})

	t.Run("returns zero when no watched movie has an awarded person", func(t *testing.T) {
		ts := setupStats(t)

		unrewarded := ts.movie(t, "Unrewarded")
		ts.watch(t, 1, unrewarded, "2024-01-01")
		ts.cast(t, unrewarded, ts.person(t, "Nobody", 0))

		// User 2 watched an awarded movie, so another user's watches don't leak in
		awarded := ts.movie(t, "Awarded")
		ts.watch(t, 2, awarded, "2024-01-01")
		winner := ts.person(t, "Winner", 0)
		ts.cast(t, awarded, winner)
		ts.award(t, "Awarded", "Best", "Winner", winner)

		nominations, wins := ts.awardPersonStats(t)

		assert.Equal(t, types.AwardPersonStat{}, nominations)
		assert.Equal(t, types.AwardPersonStat{}, wins)
	})

	t.Run("returns zero wins when watched people only have nominations", func(t *testing.T) {
		ts := setupStats(t)

		dune := ts.movie(t, "Dune")
		ts.watch(t, 1, dune, "2024-01-01")
		nominee := ts.person(t, "Nominee", 0)
		ts.cast(t, dune, nominee)
		ts.exec(t, `INSERT INTO award (imdb_id, name, year, person, person_id, winner)
			VALUES ('Dune', 'Best', '2020', 'Nominee', $1, FALSE)`, nominee)

		nominations, wins := ts.awardPersonStats(t)

		assert.Equal(t, types.AwardPersonStat{Count: 1, ID: nominee, Name: "Nominee"}, nominations)
		assert.Equal(t, types.AwardPersonStat{}, wins)
	})
}

// tiedMovies adds n movies titled title and returns their IDs, in order.
// Their IMDb IDs keep them apart.
func (ts testStats) tiedMovies(t *testing.T, title string, n int) []int {
	t.Helper()

	ids := make([]int, n)

	for i := range ids {
		require.NoError(t, ts.db.Get(&ids[i], `INSERT INTO movie (title, imdb_id) VALUES ($1, $1 || $2::text) RETURNING id`, title, i))
	}

	return ids
}

// listItemIDs returns the items' IDs, in order.
func listItemIDs(items []types.ListItem) []string {
	ids := []string{}

	for _, item := range items {
		ids = append(ids, item.ID)
	}

	return ids
}

// itoas returns the IDs as strings, as a types.ListItem holds them.
func itoas(ids []int) []string {
	s := make([]string, len(ids))

	for i, id := range ids {
		s[i] = strconv.Itoa(id)
	}

	return s
}

func TestGetTopAwardedMovies(t *testing.T) {
	t.Run("lists the movies with the most wins by title, ties by ID", func(t *testing.T) {
		ts := setupStats(t)

		tied := ts.tiedMovies(t, "Heat", 3)
		alien := ts.movie(t, "Alien")
		fewer := ts.movie(t, "Fewer")

		// Awarded and watched in reverse ID order, so the order of the rows
		// doesn't pass for the tiebreak
		for _, id := range []int{fewer, alien, tied[2], tied[1], tied[0]} {
			ts.watch(t, 1, id, "2024-01-01")
			ts.exec(t, `INSERT INTO award (imdb_id, name, year, winner) SELECT imdb_id, 'Best Picture', '2020', TRUE FROM movie WHERE id = $1`, id)

			if id != fewer {
				ts.exec(t, `INSERT INTO award (imdb_id, name, year, winner) SELECT imdb_id, 'Editing', '2020', TRUE FROM movie WHERE id = $1`, id)
			}
		}

		movies, err := NewStatsRepository(ts.db).GetTopAwardedMovies("1")

		require.NoError(t, err)

		ids := []int{}

		for _, m := range movies {
			ids = append(ids, m.ID)
		}

		assert.Equal(t, []int{alien, tied[0], tied[1], tied[2]}, ids)
	})
}

func TestGetMostWatchedByJob(t *testing.T) {
	t.Run("breaks ties by ID", func(t *testing.T) {
		ts := setupStats(t)

		// More ties than twice the 50 ranked before joining person, all
		// named alike, so neither the ranking nor the name picks the top 10
		tied := make([]int, 101)

		for i := range tied {
			tied[i] = ts.person(t, "Tied", 0)
		}

		movie := ts.movie(t, "Heat")
		ts.watch(t, 1, movie, "2024-01-01")

		// Credited in reverse ID order, so the order of the rows doesn't
		// pass for the tiebreak
		for i := len(tied) - 1; i >= 0; i-- {
			ts.cast(t, movie, tied[i])
		}

		ts.exec(t, `ANALYZE movie_person, person, seen`)

		items, err := NewStatsRepository(ts.db).GetMostWatchedByJob("cast", "1", "All")

		require.NoError(t, err)
		assert.Equal(t, itoas(tied[:10]), listItemIDs(items))
	})

	t.Run("leaves out approximate Watches for a year, keeps them for All", func(t *testing.T) {
		ts := setupStats(t)

		pacino := ts.person(t, "Al Pacino", 0)
		kilmer := ts.person(t, "Val Kilmer", 0)
		exact := ts.movie(t, "Exact")
		approx := ts.movie(t, "Approximate")
		approxOnly := ts.movie(t, "Approximate only")
		ts.cast(t, exact, pacino)
		ts.cast(t, approx, pacino)
		ts.cast(t, approxOnly, kilmer)

		ts.watch(t, 1, exact, "2024-02-01")
		ts.approximateWatch(t, 1, approx, "2024-03-01")
		ts.approximateWatch(t, 1, approxOnly, "2024-04-01")

		repo := NewStatsRepository(ts.db)

		yearItems, err := repo.GetMostWatchedByJob("cast", "1", "2024")
		require.NoError(t, err)
		assert.Equal(t, []types.ListItem{
			{ID: strconv.Itoa(pacino), Name: "Al Pacino", Count: 1},
		}, yearItems)

		allItems, err := repo.GetMostWatchedByJob("cast", "1", "All")
		require.NoError(t, err)
		assert.Equal(t, []types.ListItem{
			{ID: strconv.Itoa(pacino), Name: "Al Pacino", Count: 2},
			{ID: strconv.Itoa(kilmer), Name: "Val Kilmer", Count: 1},
		}, allItems)
	})
}

func TestGetMostWatchedMovies(t *testing.T) {
	t.Run("breaks ties by ID", func(t *testing.T) {
		ts := setupStats(t)

		// More ties than twice the top 20
		tied := ts.tiedMovies(t, "Tied", 41)

		// Watched in reverse ID order, so the order of the rows doesn't pass
		// for the tiebreak
		for i := len(tied) - 1; i >= 0; i-- {
			ts.watch(t, 1, tied[i], "2024-01-01")
		}

		ts.exec(t, `ANALYZE movie, seen`)

		items, err := NewStatsRepository(ts.db).GetMostWatchedMovies("1")

		require.NoError(t, err)
		assert.Equal(t, itoas(tied[:20]), listItemIDs(items))
	})
}

func TestGetShortestAndLongestMovie(t *testing.T) {
	t.Run("returns the shortest movie, then the longest, ties by ID", func(t *testing.T) {
		ts := setupStats(t)

		short := ts.tiedMovies(t, "Short", 3)
		long := ts.tiedMovies(t, "Long", 3)
		middle := ts.movie(t, "Middle")
		ts.exec(t, `UPDATE movie SET runtime = 90 WHERE title = 'Short'`)
		ts.exec(t, `UPDATE movie SET runtime = 180 WHERE title = 'Long'`)
		ts.exec(t, `UPDATE movie SET runtime = 120 WHERE id = $1`, middle)

		// Watched in reverse ID order, so the order of the rows doesn't pass
		// for the tiebreak. The longest first, so the order they're
		// selected in doesn't pass for the result's.
		for _, id := range []int{long[2], long[1], long[0], middle, short[2], short[1], short[0]} {
			ts.watch(t, 1, id, "2024-01-01")
		}

		movies, err := NewStatsRepository(ts.db).GetShortestAndLongestMovie("1")

		require.NoError(t, err)
		assert.Equal(t, []int{short[0], long[0]}, movieIDs(movies))
	})
}

func TestCategoryStats(t *testing.T) {
	ts := setupStats(t)
	ts.exec(t, `TRUNCATE genre, language, production_company, production_country RESTART IDENTITY CASCADE`)

	movie := ts.movie(t, "Heat")
	ts.watch(t, 1, movie, "2024-01-01")

	// More ties than twice the top 10 of each, linked to the movie in
	// reverse ID order, so the order of the rows doesn't pass for the
	// tiebreak
	for i := 21; i >= 1; i-- {
		ts.exec(t, `INSERT INTO genre (id, name) VALUES ($1::int, 'Genre ' || $1::text)`, i)
		ts.exec(t, `INSERT INTO movie_genre (movie_id, genre_id) VALUES ($1, $2)`, movie, i)
		ts.exec(t, `INSERT INTO language (id, name, english_name) VALUES ($1::int, 'Language ' || $1::text, 'Language')`, i)
		ts.exec(t, `INSERT INTO movie_language (movie_id, language_id) VALUES ($1, $2)`, movie, i)
		ts.exec(t, `INSERT INTO production_company (id, tmdb_id, name) VALUES ($1::int, $1::int, 'Tied')`, i)
		ts.exec(t, `INSERT INTO movie_company (movie_id, company_id) VALUES ($1, $2)`, movie, i)
		ts.exec(t, `INSERT INTO production_country (id, name) VALUES (lpad($1::text, 2, '0'), 'Tied')`, i)
		ts.exec(t, `INSERT INTO movie_country (movie_id, country_id) VALUES ($1, lpad($2::text, 2, '0'))`, movie, i)
	}

	ts.exec(t, `ANALYZE genre, movie_genre, language, movie_language, production_company, movie_company, production_country, movie_country, seen`)

	first10 := itoas([]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	countries := []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10"}

	for _, tt := range []struct {
		name  string
		stats func(userID, year string) ([]types.ListItem, error)
		want  []string
	}{
		{"genres", NewGenreRepository(ts.db).GetGenreStats, first10},
		{"languages", NewLanguageRepository(ts.db).GetLanguageStats, first10},
		{"production companies", NewProductionCompanyRepository(ts.db).GetProductionCompanyStats, first10},
		{"production countries", NewProductionCountryRepository(ts.db).GetProductionCountryStats, countries},
	} {
		t.Run(tt.name+" break ties by ID", func(t *testing.T) {
			items, err := tt.stats("1", "All")

			require.NoError(t, err)
			assert.Equal(t, tt.want, listItemIDs(items))
		})
	}
}

func TestCategoryStatsApproximateWatches(t *testing.T) {
	ts := setupStats(t)
	ts.exec(t, `TRUNCATE genre, language, production_company, production_country RESTART IDENTITY CASCADE`)

	exact := ts.movie(t, "Exact")
	approx := ts.movie(t, "Approximate")
	priorYear := ts.movie(t, "Prior year")

	ts.watch(t, 1, exact, "2024-02-01")
	ts.approximateWatch(t, 1, approx, "2024-03-01")
	ts.watch(t, 1, priorYear, "2023-04-01")

	ts.exec(t, `INSERT INTO genre (id, name) VALUES (1, 'Drama'), (2, 'Thriller')`)
	ts.exec(t, `INSERT INTO movie_genre (movie_id, genre_id) VALUES ($1, 1), ($2, 1), ($2, 2), ($3, 2)`, exact, approx, priorYear)

	ts.exec(t, `INSERT INTO language (id, name, english_name) VALUES (1, 'English', 'English'), (2, 'Svenska', 'Swedish')`)
	ts.exec(t, `INSERT INTO movie_language (movie_id, language_id) VALUES ($1, 1), ($2, 1), ($2, 2), ($3, 2)`, exact, approx, priorYear)

	ts.exec(t, `INSERT INTO production_company (id, tmdb_id, name) VALUES (1, 1, 'Studio A'), (2, 2, 'Studio B')`)
	ts.exec(t, `INSERT INTO movie_company (movie_id, company_id) VALUES ($1, 1), ($2, 1), ($2, 2), ($3, 2)`, exact, approx, priorYear)

	ts.exec(t, `INSERT INTO production_country (id, name) VALUES ('US', 'United States'), ('SE', 'Sweden')`)
	ts.exec(t, `INSERT INTO movie_country (movie_id, country_id) VALUES ($1, 'US'), ($2, 'US'), ($2, 'SE'), ($3, 'SE')`, exact, approx, priorYear)

	counts := func(items []types.ListItem) map[string]int {
		m := map[string]int{}
		for _, item := range items {
			m[item.ID] = item.Count
		}
		return m
	}

	for _, tt := range []struct {
		name     string
		stats    func(userID, year string) ([]types.ListItem, error)
		firstID  string
		secondID string
	}{
		{"genres", NewGenreRepository(ts.db).GetGenreStats, "1", "2"},
		{"languages", NewLanguageRepository(ts.db).GetLanguageStats, "1", "2"},
		{"production companies", NewProductionCompanyRepository(ts.db).GetProductionCompanyStats, "1", "2"},
		{"production countries", NewProductionCountryRepository(ts.db).GetProductionCountryStats, "US", "SE"},
	} {
		t.Run(tt.name+" leave out approximate Watches for a year, keep them for All", func(t *testing.T) {
			yearItems, err := tt.stats("1", "2024")
			require.NoError(t, err)
			assert.Equal(t, map[string]int{tt.firstID: 1}, counts(yearItems))

			allItems, err := tt.stats("1", "All")
			require.NoError(t, err)
			assert.Equal(t, map[string]int{tt.firstID: 2, tt.secondID: 2}, counts(allItems))
		})
	}
}
