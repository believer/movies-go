package db

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// The benchmarks time each repository method that takes a user ID against a
// copy of the production backup, built with make bench-db and run with make
// bench. docs/agents/performance.md has the procedure.

// benchArgs holds representative arguments from the backup: the user with the
// most Watches, and the largest genre, list, series, person and so on.
type benchArgs struct {
	UserID string `db:"user_id"`
	// The user's most watched movie
	MovieID int `db:"movie_id"`
	// The movie with the most cast and crew
	CreditedMovieID int `db:"credited_movie_id"`
	// The user's most watched movie with a single Rating, so UpdateRating
	// rewrites no history
	RatedMovieID int `db:"rated_movie_id"`
	// The user's most watched movie without a Review from them
	UnreviewedMovieID int `db:"unreviewed_movie_id"`
	// The user's movie with the longest Review
	ReviewedMovieID int `db:"reviewed_movie_id"`
	// The user's most watched movie they're not playing
	UnplayedMovieID int `db:"unplayed_movie_id"`
	// The user's Watch with the most friends
	SeenID string `db:"seen_id"`
	// The user's oldest watchlist entry
	WatchlistMovieID int    `db:"watchlist_movie_id"`
	GenreID          string `db:"genre_id"`
	LanguageID       string `db:"language_id"`
	CompanyID        string `db:"company_id"`
	CountryID        string `db:"country_id"`
	ListID           string `db:"list_id"`
	// The series with the most movies, counting those of its sub-series
	SeriesID string `db:"series_id"`
	PersonID string `db:"person_id"`
	// The year the user watched the most movies in
	WatchYear string `db:"watch_year"`
	// The year the most movies were released in
	ReleaseYear string `db:"release_year"`
	// The user's most common rating
	Rating int `db:"rating"`
}

// benchArgsQuery picks benchArgs. Ties go to the lowest ID, so two copies of
// the backup pick the same arguments.
const benchArgsQuery = `
WITH RECURSIVE bench_user AS (
    SELECT
        user_id AS id
    FROM
        seen
    GROUP BY
        user_id
    ORDER BY
        count(*) DESC,
        user_id
    LIMIT 1
),
user_movie AS (
    SELECT
        movie_id,
        count(*) AS watches
    FROM
        seen
    WHERE
        user_id = (SELECT id FROM bench_user)
    GROUP BY
        movie_id
),
series_tree AS (
    SELECT
        id AS root_id,
        id AS series_id
    FROM
        series
    UNION ALL
    SELECT
        t.root_id,
        sp.series_id
    FROM
        series_tree t
        INNER JOIN series_parents sp ON sp.parent_id = t.series_id
)
SELECT
    (SELECT id FROM bench_user)::text AS user_id,
    (SELECT movie_id FROM user_movie ORDER BY watches DESC, movie_id LIMIT 1) AS movie_id,
    (SELECT movie_id FROM movie_person GROUP BY movie_id ORDER BY count(*) DESC, movie_id LIMIT 1) AS credited_movie_id,
    (SELECT um.movie_id FROM user_movie um
        INNER JOIN rating r ON r.movie_id = um.movie_id AND r.user_id = (SELECT id FROM bench_user)
        GROUP BY um.movie_id, um.watches
        HAVING count(*) = 1
        ORDER BY um.watches DESC, um.movie_id LIMIT 1) AS rated_movie_id,
    (SELECT um.movie_id FROM user_movie um
        WHERE NOT EXISTS (SELECT FROM review WHERE movie_id = um.movie_id AND user_id = (SELECT id FROM bench_user))
        ORDER BY um.watches DESC, um.movie_id LIMIT 1) AS unreviewed_movie_id,
    (SELECT movie_id FROM review WHERE user_id = (SELECT id FROM bench_user)
        ORDER BY length(content) DESC, movie_id LIMIT 1)::int AS reviewed_movie_id,
    (SELECT um.movie_id FROM user_movie um
        WHERE NOT EXISTS (SELECT FROM now_playing WHERE movie_id = um.movie_id AND user_id = (SELECT id FROM bench_user))
        ORDER BY um.watches DESC, um.movie_id LIMIT 1) AS unplayed_movie_id,
    (SELECT s.id FROM seen s
        LEFT JOIN seen_with sw ON sw.seen_id = s.id
        WHERE s.user_id = (SELECT id FROM bench_user)
        GROUP BY s.id
        ORDER BY count(sw.seen_id) DESC, s.id LIMIT 1)::text AS seen_id,
    (SELECT movie_id FROM watchlist WHERE user_id = (SELECT id FROM bench_user)
        ORDER BY created_at, movie_id LIMIT 1) AS watchlist_movie_id,
    (SELECT genre_id FROM movie_genre GROUP BY genre_id ORDER BY count(*) DESC, genre_id LIMIT 1)::text AS genre_id,
    (SELECT language_id FROM movie_language GROUP BY language_id ORDER BY count(*) DESC, language_id LIMIT 1)::text AS language_id,
    (SELECT company_id FROM movie_company GROUP BY company_id ORDER BY count(*) DESC, company_id LIMIT 1)::text AS company_id,
    (SELECT country_id FROM movie_country GROUP BY country_id ORDER BY count(*) DESC, country_id LIMIT 1) AS country_id,
    (SELECT list_id FROM official_list_movie GROUP BY list_id ORDER BY count(*) DESC, list_id LIMIT 1)::text AS list_id,
    (SELECT t.root_id FROM series_tree t
        INNER JOIN movie_series ms ON ms.series_id = t.series_id
        GROUP BY t.root_id
        ORDER BY count(*) DESC, t.root_id LIMIT 1)::text AS series_id,
    (SELECT person_id FROM movie_person GROUP BY person_id ORDER BY count(*) DESC, person_id LIMIT 1)::text AS person_id,
    -- An approximate Watch's year isn't the one it was watched in
    (SELECT date_part('year', date)::text FROM seen
        WHERE user_id = (SELECT id FROM bench_user) AND NOT approximate_date
        GROUP BY 1 ORDER BY count(*) DESC, 1 LIMIT 1) AS watch_year,
    (SELECT date_part('year', release_date)::text FROM movie
        WHERE release_date IS NOT NULL
        GROUP BY 1 ORDER BY count(*) DESC, 1 LIMIT 1) AS release_year,
    (SELECT rating FROM latest_rating WHERE user_id = (SELECT id FROM bench_user)
        GROUP BY rating ORDER BY count(*) DESC, rating LIMIT 1)::int AS rating
`

type benchEnv struct {
	db   *sqlx.DB
	args benchArgs
}

// openBenchEnv connects once per run, since go test calls each benchmark
// several times to find b.N
var openBenchEnv = sync.OnceValues(func() (benchEnv, error) {
	url := os.Getenv("BENCH_DATABASE_URL")
	db, err := sqlx.Connect("postgres", url)

	if err != nil {
		return benchEnv{}, fmt.Errorf("connect to BENCH_DATABASE_URL (run make bench-db first): %w", err)
	}

	var args benchArgs

	if err := db.Get(&args, benchArgsQuery); err != nil {
		return benchEnv{}, fmt.Errorf("find representative arguments, is BENCH_DATABASE_URL a copy of the production backup? %w", err)
	}

	return benchEnv{db, args}, nil
})

// benchDB returns the bench database and its representative arguments, or
// skips the benchmark when BENCH_DATABASE_URL is unset.
func benchDB(b *testing.B) (*sqlx.DB, benchArgs) {
	b.Helper()

	if os.Getenv("BENCH_DATABASE_URL") == "" {
		b.Skip("BENCH_DATABASE_URL not set: run make bench-db, then make bench")
	}

	env, err := openBenchEnv()

	if err != nil {
		b.Fatal(err)
	}

	return env.db, env.args
}

// benchCase times run. before and after, when set, run off the timer around
// each call: a write uses them to put the data back, so every iteration and
// every later run sees the same rows.
type benchCase struct {
	name   string
	before func(b *testing.B)
	run    func() error
	after  func(b *testing.B)
}

func runBench(b *testing.B, cases []benchCase) {
	b.Helper()

	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				if c.before != nil {
					b.StopTimer()
					c.before(b)
					b.StartTimer()
				}

				if err := c.run(); err != nil {
					b.Fatal(err)
				}

				if c.after != nil {
					b.StopTimer()
					c.after(b)
					b.StartTimer()
				}
			}
		})
	}
}

func benchExec(b *testing.B, db *sqlx.DB, query string, args ...any) {
	b.Helper()

	if _, err := db.Exec(query, args...); err != nil {
		b.Fatal(err)
	}
}

// benchTx gives a case a transaction that's rolled back after each call
func benchTx(db *sqlx.DB, tx **sqlx.Tx) (before, after func(b *testing.B)) {
	before = func(b *testing.B) {
		var err error

		if *tx, err = db.Beginx(); err != nil {
			b.Fatal(err)
		}
	}

	after = func(b *testing.B) {
		if err := (*tx).Rollback(); err != nil {
			b.Fatal(err)
		}
	}

	return before, after
}

func BenchmarkAdmin(b *testing.B) {
	db, a := benchDB(b)
	r := NewAdminRepository(db)

	runBench(b, []benchCase{
		{name: "IsAdmin", run: func() error { _, err := r.IsAdmin(a.UserID); return err }},
		{name: "GetStaleWatchlistMovies", run: func() error { _, err := r.GetStaleWatchlistMovies(); return err }},
	})
}

func BenchmarkAwards(b *testing.B) {
	db, a := benchDB(b)
	r := NewAwardsRepository(db)

	// One award is the largest result: every movie with an award has one
	runBench(b, []benchCase{
		{name: "GetByNominations", run: func() error { _, err := r.GetByNominations(a.UserID, 1, "academy-award"); return err }},
		{name: "GetByWins", run: func() error { _, err := r.GetByWins(a.UserID, 1, "academy-award"); return err }},
	})
}

func BenchmarkFeed(b *testing.B) {
	db, a := benchDB(b)
	r := NewFeedRepository(db)

	runBench(b, []benchCase{
		{name: "SearchMoviesByRating", run: func() error {
			_, err := r.SearchMoviesByRating(strconv.Itoa(a.Rating), a.UserID)
			return err
		}},
		{name: "GetFeedMovies", run: func() error { _, err := r.GetFeedMovies(a.UserID, 0); return err }},
	})
}

func BenchmarkGenre(b *testing.B) {
	db, a := benchDB(b)
	r := NewGenreRepository(db)

	runBench(b, []benchCase{
		{name: "GetGenreMovies", run: func() error { _, err := r.GetGenreMovies(a.GenreID, a.UserID, 0); return err }},
		{name: "GetGenreStats", run: func() error { _, err := r.GetGenreStats(a.UserID, "All"); return err }},
	})
}

func BenchmarkLanguage(b *testing.B) {
	db, a := benchDB(b)
	r := NewLanguageRepository(db)

	runBench(b, []benchCase{
		{name: "GetLanguageMovies", run: func() error { _, err := r.GetLanguageMovies(a.LanguageID, a.UserID, 0); return err }},
		{name: "GetLanguageStats", run: func() error { _, err := r.GetLanguageStats(a.UserID, "All"); return err }},
	})
}

func BenchmarkList(b *testing.B) {
	db, a := benchDB(b)
	r := NewListRepository(db)

	runBench(b, []benchCase{
		{name: "GetLists", run: func() error { _, err := r.GetLists(a.UserID); return err }},
		{name: "GetListMovies", run: func() error { _, err := r.GetListMovies(a.ListID, a.UserID); return err }},
	})
}

func BenchmarkMovie(b *testing.B) {
	db, a := benchDB(b)
	r := NewMovieRepository(db)
	movieID := strconv.Itoa(a.MovieID)
	suggestionID := benchSuggestion(b, db, a)

	// UpdateSeenMovie writes the Watch's own date and friends back
	var watch struct {
		Date    time.Time      `db:"date"`
		Friends pq.StringArray `db:"friends"`
	}

	err := db.Get(&watch, `
SELECT
    s.date,
    COALESCE(ARRAY_AGG(sw.friend_id::text ORDER BY sw.friend_id) FILTER (WHERE sw.friend_id IS NOT NULL), '{}') AS friends
FROM
    seen s
    LEFT JOIN seen_with sw ON sw.seen_id = s.id
WHERE
    s.id = $1
    AND s.user_id = $2
GROUP BY
    s.id`, a.SeenID, a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	var rating int

	if err := db.Get(&rating, `SELECT rating FROM latest_rating WHERE movie_id = $1 AND user_id = $2`, a.RatedMovieID, a.UserID); err != nil {
		b.Fatal(err)
	}

	var tx *sqlx.Tx
	begin, rollback := benchTx(db, &tx)

	runBench(b, []benchCase{
		{name: "GetByID", run: func() error { _, err := r.GetByID(movieID, a.UserID); return err }},
		{name: "GetReviewByMovieID", run: func() error {
			_, err := r.GetReviewByMovieID(strconv.Itoa(a.ReviewedMovieID), a.UserID)
			return err
		}},
		{name: "SeenByUser", run: func() error { _, err := r.SeenByUser(movieID, a.UserID); return err }},
		{name: "IsWatchlisted", run: func() error { _, err := r.IsWatchlisted(movieID, a.UserID); return err }},
		{name: "Cast", run: func() error { _, _, err := r.Cast(movieID); return err }},
		{name: "CastMostCredited", run: func() error { _, _, err := r.Cast(strconv.Itoa(a.CreditedMovieID)); return err }},
		{name: "GetFriends", run: func() error { _, err := r.GetFriends(a.UserID); return err }},
		{name: "GetLocations", run: func() error { _, err := r.GetLocations(a.UserID); return err }},
		{name: "GetWatchSuggestion", run: func() error { _, err := r.GetWatchSuggestion(suggestionID, a.UserID); return err }},
		{name: "GetSeenMovie", run: func() error { _, err := r.GetSeenMovie(a.SeenID, a.UserID); return err }},
		{name: "DeleteSeenMovie", before: begin, after: rollback, run: func() error {
			return r.DeleteSeenMovie(tx, a.SeenID, a.UserID)
		}},
		{name: "UpdateSeenMovie", run: func() error {
			return r.UpdateSeenMovie(a.SeenID, a.UserID, watch.Date, watch.Friends, nil, "")
		}},
		{name: "DeleteRating", before: begin, after: rollback, run: func() error {
			return r.DeleteRating(tx, a.RatedMovieID, a.UserID)
		}},
		{name: "AddRating", before: begin, after: rollback, run: func() error {
			return r.AddRating(tx, a.UserID, a.RatedMovieID, rating)
		}},
		// Leaves the Rating as it was, apart from updated_at
		{name: "UpdateRating", run: func() error {
			return r.UpdateRating(a.UserID, a.RatedMovieID, rating)
		}},
		{name: "GetUserWatchProviders", run: func() error { _, err := r.GetUserWatchProviders(a.UserID); return err }},
		{name: "DeleteNowPlayingDirect",
			before: func(b *testing.B) {
				benchExec(b, db, `INSERT INTO now_playing (movie_id, user_id, position) VALUES ($1, $2, 0.5)`, a.UnplayedMovieID, a.UserID)
			},
			run: func() error { return r.DeleteNowPlayingDirect(a.UserID, a.UnplayedMovieID) },
		},
		{name: "UpdateNowPlaying",
			run: func() error { return r.UpdateNowPlaying(a.UnplayedMovieID, 0.5, a.UserID) },
			after: func(b *testing.B) {
				benchExec(b, db, `DELETE FROM now_playing WHERE movie_id = $1 AND user_id = $2`, a.UnplayedMovieID, a.UserID)
			},
		},
	})
}

func BenchmarkNowPlaying(b *testing.B) {
	db, a := benchDB(b)
	r := NewNowPlayingRepository(db)

	runBench(b, []benchCase{
		{name: "GetNowPlaying", run: func() error { _, err := r.GetNowPlaying(a.UserID); return err }},
	})
}

func BenchmarkPerson(b *testing.B) {
	db, a := benchDB(b)
	r := NewPersonRepository(db)

	runBench(b, []benchCase{
		{name: "GetPersonByID", run: func() error { _, err := r.GetPersonByID(a.PersonID, a.UserID); return err }},
		{name: "GetOwnCompanies", run: func() error { _, err := r.GetOwnCompanies(a.PersonID, a.UserID); return err }},
	})
}

func BenchmarkProductionCompany(b *testing.B) {
	db, a := benchDB(b)
	r := NewProductionCompanyRepository(db)

	runBench(b, []benchCase{
		{name: "GetProductionCompanyMovies", run: func() error {
			_, err := r.GetProductionCompanyMovies(a.CompanyID, a.UserID, 0)
			return err
		}},
		{name: "GetProductionCompanyStats", run: func() error { _, err := r.GetProductionCompanyStats(a.UserID, "All"); return err }},
		{name: "GetCompanyOwners", run: func() error { _, err := r.GetCompanyOwners(a.CompanyID); return err }},
	})
}

func BenchmarkProductionCountry(b *testing.B) {
	db, a := benchDB(b)
	r := NewProductionCountryRepository(db)

	runBench(b, []benchCase{
		{name: "GetProductionCountryMovies", run: func() error {
			_, err := r.GetProductionCountryMovies(a.CountryID, a.UserID, 0)
			return err
		}},
		{name: "GetProductionCountryStats", run: func() error { _, err := r.GetProductionCountryStats(a.UserID, "All"); return err }},
	})
}

func BenchmarkRatings(b *testing.B) {
	db, a := benchDB(b)
	r := NewRatingsRepository(db)

	runBench(b, []benchCase{
		{name: "GetMoviesByRating", run: func() error { _, err := r.GetMoviesByRating(a.UserID, a.Rating, 0); return err }},
	})
}

func BenchmarkReview(b *testing.B) {
	db, a := benchDB(b)
	r := NewReviewRepository(db)

	// UpdateReview writes the Review's own content back, and DeleteReview
	// puts it back as it was
	var review struct {
		ID      int    `db:"id"`
		Content string `db:"content"`
		Private bool   `db:"private"`
	}

	err := db.Get(&review, `SELECT id, content, private FROM review WHERE movie_id = $1 AND user_id = $2`, a.ReviewedMovieID, a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	reviewID := strconv.Itoa(review.ID)

	runBench(b, []benchCase{
		{name: "GetReviewByID", run: func() error { _, err := r.GetReviewByID(reviewID, a.UserID); return err }},
		{name: "UpdateReview", run: func() error {
			_, err := r.UpdateReview(reviewID, a.UserID, review.Content, review.Private)
			return err
		}},
		{name: "DeleteReview",
			run: func() error { return r.DeleteReview(reviewID, a.UserID) },
			after: func(b *testing.B) {
				benchExec(b, db, `INSERT INTO review (id, user_id, movie_id, content, private) VALUES ($1, $2, $3, $4, $5)`,
					review.ID, a.UserID, a.ReviewedMovieID, review.Content, review.Private)
			},
		},
		{name: "InsertReview",
			run: func() error {
				_, err := r.InsertReview("Benchmark review", true, a.UserID, a.UnreviewedMovieID)
				return err
			},
			after: func(b *testing.B) {
				benchExec(b, db, `DELETE FROM review WHERE movie_id = $1 AND user_id = $2`, a.UnreviewedMovieID, a.UserID)
			},
		},
	})
}

// benchSuggestion suggests a Watch to the user from a user of its own,
// linked both ways, for the length of the benchmark, and returns its ID. The
// Watch is dated long before any of the user's, so none hides it.
func benchSuggestion(b *testing.B, db *sqlx.DB, a benchArgs) int {
	b.Helper()

	var suggesterID int

	if err := db.Get(&suggesterID, `INSERT INTO "user" (username, password_hash, name) VALUES ('benchmark-suggester', '', 'Benchmark suggester') RETURNING id`); err != nil {
		b.Fatal(err)
	}

	b.Cleanup(func() {
		benchExec(b, db, `DELETE FROM seen WHERE user_id = $1`, suggesterID)
		benchExec(b, db, `DELETE FROM friend WHERE user_id = $1 OR linked_user_id = $1`, suggesterID)
		benchExec(b, db, `DELETE FROM "user" WHERE id = $1`, suggesterID)
	})

	benchExec(b, db, `INSERT INTO friend (user_id, name, link_username, linked_user_id) VALUES ($1, 'Benchmark suggester', 'benchmark-suggester', $2)`, a.UserID, suggesterID)
	benchExec(b, db, `INSERT INTO friend (user_id, name, link_username, linked_user_id) SELECT $1, 'Benchmark', username, id FROM "user" WHERE id = $2`, suggesterID, a.UserID)

	var id int

	err := db.Get(&id, `
WITH watch AS (
    INSERT INTO seen (user_id, movie_id, date) VALUES ($1, $2, '1900-01-01') RETURNING id
)
INSERT INTO watch_suggestion (seen_id, user_id)
SELECT id, $3 FROM watch
RETURNING id`, suggesterID, a.MovieID, a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	return id
}

func BenchmarkFriend(b *testing.B) {
	db, a := benchDB(b)
	r := NewFriendRepository(db)

	// RenameFriend writes the name of the user's Friend on the most Watches
	// back
	var friend struct {
		ID   int    `db:"id"`
		Name string `db:"name"`
	}

	err := db.Get(&friend, `
SELECT f.id, f.name
FROM friend f
    LEFT JOIN seen_with sw ON sw.friend_id = f.id
WHERE f.user_id = $1
GROUP BY f.id
ORDER BY count(sw.seen_id) DESC, f.id
LIMIT 1`, a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	// AddFriend and DeleteFriend use a Friend of their own
	const benchName = "Benchmark friend"
	var benchID int

	// Link requests to the user come from an account of their own, whose
	// name no Friend of the user's has
	var username string

	if err := db.Get(&username, `SELECT username FROM "user" WHERE id = $1`, a.UserID); err != nil {
		b.Fatal(err)
	}

	var askerID int

	if err := db.Get(&askerID, `INSERT INTO "user" (username, password_hash, name) VALUES ('benchmark-asker', '', 'Benchmark asker') RETURNING id`); err != nil {
		b.Fatal(err)
	}

	b.Cleanup(func() {
		benchExec(b, db, `DELETE FROM friend WHERE user_id = $1 OR linked_user_id = $1`, askerID)
		benchExec(b, db, `DELETE FROM "user" WHERE id = $1`, askerID)
	})

	addBenchFriend := func(b *testing.B) {
		if err := db.Get(&benchID, `INSERT INTO friend (user_id, name) VALUES ($1, $2) RETURNING id`, a.UserID, benchName); err != nil {
			b.Fatal(err)
		}
	}

	deleteBenchFriend := func(b *testing.B) {
		benchExec(b, db, `DELETE FROM friend WHERE id = $1`, benchID)
	}

	askUser := func(b *testing.B) {
		if err := db.Get(&benchID, `INSERT INTO friend (user_id, name, link_username, asked_user_id) VALUES ($1, 'Benchmark', $2, $3) RETURNING id`, askerID, username, a.UserID); err != nil {
			b.Fatal(err)
		}
	}

	forgetAsker := func(b *testing.B) {
		benchExec(b, db, `DELETE FROM friend WHERE user_id = $1 OR linked_user_id = $1`, askerID)
	}

	suggestionID := benchSuggestion(b, db, a)

	runBench(b, []benchCase{
		{name: "GetWatchSuggestions", run: func() error { _, err := r.GetWatchSuggestions(a.UserID); return err }},
		{name: "CountWatchSuggestions", run: func() error { _, err := r.CountWatchSuggestions(a.UserID); return err }},
		{name: "DismissWatchSuggestion",
			run: func() error { return r.DismissWatchSuggestion(suggestionID, a.UserID) },
			after: func(b *testing.B) {
				benchExec(b, db, `UPDATE watch_suggestion SET answered_at = NULL WHERE id = $1`, suggestionID)
			},
		},
		{name: "RequestLink",
			before: addBenchFriend,
			run:    func() error { return r.RequestLink(benchID, a.UserID, "benchmark-asker") },
			after:  deleteBenchFriend,
		},
		{name: "Unlink",
			before: func(b *testing.B) {
				addBenchFriend(b)
				benchExec(b, db, `UPDATE friend SET link_username = 'benchmark-asker' WHERE id = $1`, benchID)
			},
			run:   func() error { return r.Unlink(benchID, a.UserID) },
			after: deleteBenchFriend,
		},
		{name: "GetLinkRequests", run: func() error { _, err := r.GetLinkRequests(a.UserID); return err }},
		{name: "CountLinkRequests", run: func() error { _, err := r.CountLinkRequests(a.UserID); return err }},
		{name: "AcceptLink",
			before: askUser,
			run:    func() error { return r.AcceptLink(benchID, a.UserID) },
			after:  forgetAsker,
		},
		{name: "DeclineLink",
			before: askUser,
			run:    func() error { return r.DeclineLink(benchID, a.UserID) },
			after:  forgetAsker,
		},
		{name: "GetFriends", run: func() error { _, err := r.GetFriends(a.UserID); return err }},
		{name: "AddFriend",
			run: func() error { return r.AddFriend(a.UserID, benchName) },
			after: func(b *testing.B) {
				benchExec(b, db, `DELETE FROM friend WHERE user_id = $1 AND name = $2`, a.UserID, benchName)
			},
		},
		{name: "RenameFriend", run: func() error { return r.RenameFriend(friend.ID, a.UserID, friend.Name) }},
		{name: "DeleteFriend",
			before: func(b *testing.B) {
				if err := db.Get(&benchID, `INSERT INTO friend (user_id, name) VALUES ($1, $2) RETURNING id`, a.UserID, benchName); err != nil {
					b.Fatal(err)
				}
			},
			run: func() error { return r.DeleteFriend(benchID, a.UserID) },
		},
	})
}

func BenchmarkProfile(b *testing.B) {
	db, a := benchDB(b)
	r := NewProfileRepository(db)

	// The user links a Friend of their own with the user with the next most
	// Watches, both ways, for the length of the benchmark
	var other struct {
		ID       int    `db:"id"`
		Username string `db:"username"`
	}

	err := db.Get(&other, `
SELECT u.id, u.username
FROM "user" u
    INNER JOIN seen s ON s.user_id = u.id
WHERE u.id != $1
GROUP BY u.id
ORDER BY count(*) DESC, u.id
LIMIT 1`, a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	var friendID int

	err = db.Get(&friendID, `
INSERT INTO friend (user_id, name, link_username, linked_user_id)
SELECT $1, 'Benchmark profile', $2, $3
RETURNING id`, a.UserID, other.Username, other.ID)

	if err != nil {
		b.Fatal(err)
	}

	benchExec(b, db, `
INSERT INTO friend (user_id, name, link_username, linked_user_id)
SELECT $1, 'Benchmark profile', username, id FROM "user" WHERE id = $2`, other.ID, a.UserID)

	b.Cleanup(func() {
		benchExec(b, db, `DELETE FROM friend WHERE name = 'Benchmark profile' AND user_id IN ($1, $2)`, a.UserID, other.ID)
	})

	runBench(b, []benchCase{
		{name: "GetProfile", run: func() error { _, err := r.GetProfile(friendID, a.UserID); return err }},
		{name: "GetProfileWatches", run: func() error { _, err := r.GetProfileWatches(friendID, a.UserID); return err }},
		{name: "GetProfileGenres", run: func() error { _, err := r.GetProfileGenres(friendID, a.UserID); return err }},
	})
}

func BenchmarkLocation(b *testing.B) {
	db, a := benchDB(b)
	r := NewLocationRepository(db)

	const benchName = "Benchmark location"
	var locID int
	if err := db.Get(&locID, `INSERT INTO location (user_id, name) VALUES ($1, $2) RETURNING id`, a.UserID, "Benchmark existing location"); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		benchExec(b, db, `DELETE FROM location WHERE id = $1`, locID)
	})

	locIDStr := strconv.Itoa(locID)
	var benchID int

	runBench(b, []benchCase{
		{name: "GetLocations", run: func() error { _, err := r.GetLocations(a.UserID); return err }},
		{name: "ListLocations", run: func() error { _, err := r.ListLocations(a.UserID); return err }},
		{name: "AddLocation",
			run: func() error { return r.AddLocation(a.UserID, benchName) },
			after: func(b *testing.B) {
				benchExec(b, db, `DELETE FROM location WHERE user_id = $1 AND name = $2`, a.UserID, benchName)
			},
		},
		{name: "RenameLocation", run: func() error { return r.RenameLocation(locID, a.UserID, "Benchmark existing location") }},
		{name: "DeleteLocation",
			before: func(b *testing.B) {
				if err := db.Get(&benchID, `INSERT INTO location (user_id, name) VALUES ($1, $2) RETURNING id`, a.UserID, benchName); err != nil {
					b.Fatal(err)
				}
			},
			run: func() error { return r.DeleteLocation(benchID, a.UserID) },
		},
		{name: "GetLocationName", run: func() error { _, err := r.GetLocationName(locIDStr, a.UserID); return err }},
		{name: "GetLocationMovies", run: func() error { _, err := r.GetLocationMovies(locIDStr, a.UserID, 0); return err }},
		{name: "GetLocationStats", run: func() error { _, err := r.GetLocationStats(a.UserID, "All"); return err }},
	})
}

func BenchmarkSeries(b *testing.B) {
	db, a := benchDB(b)
	r := NewSeriesRepository(db)
	seriesID, err := strconv.Atoi(a.SeriesID)

	if err != nil {
		b.Fatal(err)
	}

	runBench(b, []benchCase{
		{name: "GetSeriesMovies", run: func() error { _, err := r.GetSeriesMovies(a.SeriesID, a.UserID); return err }},
		{name: "GetAdminSeries", run: func() error { _, err := r.GetAdminSeries(seriesID); return err }},
		{name: "SearchSeries", run: func() error { _, err := r.SearchSeries("the"); return err }},
		{name: "GetSeriesNames", run: func() error { _, err := r.GetSeriesNames(); return err }},
	})
}

func BenchmarkSettings(b *testing.B) {
	db, a := benchDB(b)
	r := NewSettingsRepository(db)

	providers, err := r.GetWatchProviders(a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	runBench(b, []benchCase{
		{name: "GetWatchProviders", run: func() error { _, err := r.GetWatchProviders(a.UserID); return err }},
		// Writes the user's own providers back
		{name: "UpdateWatchProviders", run: func() error { return r.UpdateWatchProviders(a.UserID, providers) }},
	})
}

func BenchmarkStats(b *testing.B) {
	db, a := benchDB(b)
	r := NewStatsRepository(db)
	// The stats page passes a timestamp for the year-of-date queries
	yearTime := a.WatchYear + "-06-15 12:00:00"

	runBench(b, []benchCase{
		{name: "GetReviewsCount", run: func() error { _, err := r.GetReviewsCount(a.UserID); return err }},
		{name: "GetStatsData", run: func() error { _, err := r.GetStatsData(a.UserID); return err }},
		{name: "GetMostWatchedByJob", run: func() error { _, err := r.GetMostWatchedByJob("cast", a.UserID, "All"); return err }},
		{name: "GetMostWatchedMovies", run: func() error { _, err := r.GetMostWatchedMovies(a.UserID); return err }},
		{name: "GetMoviesByYear", run: func() error { _, err := r.GetMoviesByYear(a.UserID, "All"); return err }},
		{name: "GetRatings", run: func() error { _, err := r.GetRatings(a.UserID); return err }},
		{name: "GetWatchedThisYearByMonth", run: func() error { _, err := r.GetWatchedThisYearByMonth(a.UserID, yearTime); return err }},
		{name: "GetShortestAndLongestMovie", run: func() error { _, err := r.GetShortestAndLongestMovie(a.UserID); return err }},
		{name: "GetTotalWatchedByJobAndYear", run: func() error {
			_, err := r.GetTotalWatchedByJobAndYear(a.UserID, "cast", "All")
			return err
		}},
		{name: "GetWatchedByYear", run: func() error { _, err := r.GetWatchedByYear(a.UserID); return err }},
		{name: "GetWatchedByWeekday", run: func() error { _, err := r.GetWatchedByWeekday(a.UserID, "All"); return err }},
		{name: "GetWilhelmScreamCount", run: func() error { _, err := r.GetWilhelmScreamCount(a.UserID); return err }},
		{name: "GetRatingsThisYear", run: func() error { _, err := r.GetRatingsThisYear(a.UserID, yearTime); return err }},
		{name: "GetMostAwardNominations", run: func() error { _, err := r.GetMostAwardNominations(a.UserID); return err }},
		{name: "GetMostAwardWins", run: func() error { _, err := r.GetMostAwardWins(a.UserID); return err }},
		{name: "GetTopAwardedMovies", run: func() error { _, err := r.GetTopAwardedMovies(a.UserID); return err }},
		{name: "GetRatingsForYear", run: func() error { _, err := r.GetRatingsForYear(a.WatchYear, a.UserID); return err }},
		{name: "GetBestOfTheYear", run: func() error { _, err := r.GetBestOfTheYear(a.UserID, a.WatchYear); return err }},
		{name: "GetWilhelmMovies", run: func() error { _, err := r.GetWilhelmMovies(a.UserID, 0); return err }},
		{name: "GetSeenWith", run: func() error { _, err := r.GetSeenWith(a.UserID, "All"); return err }},
		{name: "GetHighestRankedPersonByJob", run: func() error {
			_, err := r.GetHighestRankedPersonByJob(a.UserID, "cast")
			return err
		}},
		{name: "GetHotTakes", run: func() error { _, err := r.GetHotTakes(a.UserID); return err }},
		{name: "GetIMDbComparison", run: func() error { _, err := r.GetIMDbComparison(a.UserID); return err }},
		{name: "GetStreaks", run: func() error { _, err := r.GetStreaks(a.UserID); return err }},
		{name: "GetActorDirectorPairs", run: func() error { _, err := r.GetActorDirectorPairs(a.UserID); return err }},
		{name: "GetOwnProductions", run: func() error { _, err := r.GetOwnProductions(a.UserID); return err }},
		{name: "GetMostWatchedSeries", run: func() error { _, err := r.GetMostWatchedSeries(a.UserID); return err }},
	})
}

func BenchmarkWatchlist(b *testing.B) {
	db, a := benchDB(b)
	r := NewWatchlistRepository(db)

	// DeleteFromWatchlist puts the entry back as it was
	var entry struct {
		ID        int       `db:"id"`
		CreatedAt time.Time `db:"created_at"`
	}

	err := db.Get(&entry, `SELECT id, created_at FROM watchlist WHERE movie_id = $1 AND user_id = $2`, a.WatchlistMovieID, a.UserID)

	if err != nil {
		b.Fatal(err)
	}

	runBench(b, []benchCase{
		{name: "GetUnreleasedMovies", run: func() error { _, err := r.GetUnreleasedMovies(a.UserID, "Release date"); return err }},
		{name: "GetReleasedMovies", run: func() error { _, err := r.GetReleasedMovies(a.UserID, "Date added"); return err }},
		{name: "GetTBDMovies", run: func() error { _, err := r.GetTBDMovies(a.UserID); return err }},
		{name: "DeleteFromWatchlist",
			run: func() error { return r.DeleteFromWatchlist(strconv.Itoa(a.WatchlistMovieID), a.UserID) },
			after: func(b *testing.B) {
				benchExec(b, db, `INSERT INTO watchlist (id, movie_id, user_id, created_at) VALUES ($1, $2, $3, $4)`,
					entry.ID, a.WatchlistMovieID, a.UserID, entry.CreatedAt)
			},
		},
	})
}

func BenchmarkYears(b *testing.B) {
	db, a := benchDB(b)
	r := NewYearsRepository(db)

	runBench(b, []benchCase{
		{name: "GetMoviesByYear", run: func() error { _, err := r.GetMoviesByYear(a.UserID, a.ReleaseYear, 0); return err }},
	})
}

func BenchmarkWatchYears(b *testing.B) {
	db, a := benchDB(b)
	r := NewWatchYears(db)

	runBench(b, []benchCase{
		{name: "FirstWatchYear", run: func() error { _, err := r.FirstWatchYear(a.UserID); return err }},
	})
}

// TestBenchmarksCoverUserMethods checks that every Querier method taking a
// userID has a case, named after the method, in the Benchmark named after
// the Querier: StatsQuerier.GetRatings needs "GetRatings" in BenchmarkStats.
func TestBenchmarksCoverUserMethods(t *testing.T) {
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")

	if err != nil {
		t.Fatal(err)
	}

	// Benchmark name to the names of the benchCases in its body
	cases := map[string]map[string]bool{}
	// Benchmark name to the methods it needs
	methods := map[string][]string{}

	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, 0)

		if err != nil {
			t.Fatal(err)
		}

		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Benchmark") && fn.Body != nil {
				names := map[string]bool{}

				// Only a name: field counts, so a string argument like "cast"
				// can't pass for a case
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					kv, ok := n.(*ast.KeyValueExpr)

					if !ok {
						return true
					}

					key, ok := kv.Key.(*ast.Ident)
					lit, isLit := kv.Value.(*ast.BasicLit)

					if ok && isLit && key.Name == "name" && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil {
							names[s] = true
						}
					}

					return true
				})

				cases[fn.Name.Name] = names
			}
		}

		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)

			if !ok || !strings.HasSuffix(spec.Name.Name, "Querier") {
				return true
			}

			iface, ok := spec.Type.(*ast.InterfaceType)

			if !ok {
				return true
			}

			bench := "Benchmark" + strings.TrimSuffix(spec.Name.Name, "Querier")

			for _, m := range iface.Methods.List {
				fn, ok := m.Type.(*ast.FuncType)

				if !ok || len(m.Names) == 0 {
					continue
				}

				for _, param := range fn.Params.List {
					for _, name := range param.Names {
						if name.Name == "userID" {
							methods[bench] = append(methods[bench], m.Names[0].Name)
						}
					}
				}
			}

			return true
		})
	}

	if len(methods) < 10 {
		t.Fatalf("found user methods in only %d Queriers, expected the repositories'", len(methods))
	}

	for bench, names := range methods {
		for _, name := range names {
			if !cases[bench][name] {
				t.Errorf("%s takes a userID but %s has no %q case", name, bench, name)
			}
		}
	}
}
