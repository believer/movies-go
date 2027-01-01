package db

import (
	"believer/movies/components/list"
	"believer/movies/components/movie"
	"believer/movies/types"
	"database/sql"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type MovieQuerier interface {
	// Movie Detail Queries
	GetByID(id string, userID string) (types.Movie, error)
	GetReviewByMovieID(movieID string, userID string) (types.Review, error)
	RatingsByOthers(id string) (types.OthersStats, error)
	SeenByUser(id string, userID string) ([]movie.WatchedAt, error)
	IsWatchlisted(id string, userID string) (bool, error)
	Cast(id string) ([]types.JobCredits, bool, error)

	// Seen/Watched Queries
	GetFriends(userID string) ([]list.DataListItem, error)
	GetSeenMovie(seenID string, userID string) (types.WatchForm, error)
	DeleteSeenMovie(tx *sqlx.Tx, seenID string, userID string) error
	UpdateSeenMovie(seenID string, userID string, watchedAt time.Time, friends []string, newFriends []string) error
	GetWatchSuggestion(id int, userID string) (types.WatchSuggestion, error)

	// Ratings Queries
	DeleteRating(tx *sqlx.Tx, movieID int, userID string) error
	AddRating(tx *sqlx.Tx, userID string, movieID int, rating int) error
	UpdateRating(userID string, movieID int, rating int) error

	// General Movie Queries
	GetMovieByIDSimple(movieID int) (types.Movie, error)
	GetMovieByImdbID(imdbID string) (types.Movie, error)
	GetMovieTitleAndImdbID(movieID string) (types.Movie, error)
	GetUserWatchProviders(userID string) (string, error)
	GetAllSeries() ([]list.DataListItem, error)
	GetMovieAwards(imdbID string) (types.Awards, error)

	// Now Playing Queries
	DeleteNowPlayingDirect(userID string, movieID int) error
	UpdateNowPlaying(movieID int, position float64, userID string) error

	Begin() (*sqlx.Tx, error)
}

type MovieRepository struct {
	db *sqlx.DB
}

func NewMovieRepository(db *sqlx.DB) *MovieRepository {
	return &MovieRepository{db}
}

func (r *MovieRepository) Begin() (*sqlx.Tx, error) {
	return r.db.Beginx()
}

type CastDB struct {
	Job        string         `db:"job"`
	Names      pq.StringArray `db:"people_names"`
	Ids        pq.Int32Array  `db:"people_ids"`
	Characters pq.StringArray `db:"characters"`
}

// Movie Detail Queries
// =====================================================

func (r *MovieRepository) GetByID(id string, userID string) (types.Movie, error) {
	var movie types.Movie

	err := r.db.Get(&movie, `
SELECT
    m.id,
    m.title,
    m.release_date,
    m.runtime,
    m.imdb_id,
    COALESCE(m.overview, '') AS overview,
    m.original_title,
    COALESCE(m.tagline, '') AS tagline,
    COALESCE(MAX(np.position), 0) AS position,
    (MAX(np.movie_id) IS NOT NULL) AS now_playing,
    COALESCE(ARRAY_TO_JSON(ARRAY (
                SELECT
                    jsonb_build_object('id', s2.id::text, 'name', s2.name, 'number_in_series', ms2.number_in_series)
                FROM movie_series ms2
                JOIN series s2 ON s2.id = ms2.series_id
                WHERE
                    ms2.movie_id = m.id ORDER BY s2.name ASC)), '[]') AS all_series,
    r.rating,
    COALESCE(ARRAY_TO_JSON(ARRAY (
                SELECT
                    jsonb_build_object('id', id::text, 'name', name, 'owners', (
                            -- The company's Own company people, whatever
                            -- their credit on the movie
                            SELECT
                                COALESCE(jsonb_agg(jsonb_build_object('id', p.id::text, 'name', p.name) ORDER BY p.name, p.id), '[]')
                            FROM own_company o
                            JOIN person p ON p.original_id = o.person_tmdb_id
                            WHERE
                                o.company_tmdb_id = uniq_pc.tmdb_id))
                FROM ( SELECT DISTINCT ON (pc.id)
                        pc.id, pc.name, pc.tmdb_id
                    FROM production_company pc
                    JOIN movie_company mc2 ON mc2.company_id = pc.id
                    WHERE
                        mc2.movie_id = m.id ORDER BY pc.id, pc.name) AS uniq_pc ORDER BY name ASC)), '[]') AS production_companies,
    COALESCE(ARRAY_TO_JSON(ARRAY (
                SELECT
                    jsonb_build_object('id', id::text, 'name', name)
            FROM ( SELECT DISTINCT ON (pc.id)
                    pc.id, pc.name
                FROM production_country pc
                JOIN movie_country mc2 ON mc2.country_id = pc.id
                WHERE
                    mc2.movie_id = m.id ORDER BY pc.id, pc.name) AS uniq_pc ORDER BY name ASC)), '[]') AS production_countries,
    r.created_at AS "rated_at",
    COALESCE(ARRAY_TO_JSON(ARRAY_AGG(DISTINCT jsonb_build_object('name', g.name, 'id', g.id::text)) FILTER (WHERE g.name IS NOT NULL)), '[]') AS genres,
    COALESCE(ARRAY_TO_JSON(ARRAY_AGG(DISTINCT jsonb_build_object('name', l.english_name, 'id', l.id::text)) FILTER (WHERE l.english_name IS NOT NULL)), '[]') AS languages
FROM
    movie AS m
    LEFT JOIN movie_genre AS mg ON mg.movie_id = m.id
    LEFT JOIN genre AS g ON g.id = mg.genre_id
    LEFT JOIN latest_rating AS r ON r.movie_id = m.id
        AND r.user_id = $2
    LEFT JOIN movie_language AS ml ON ml.movie_id = m.id
    LEFT JOIN "language" AS l ON l.id = ml.language_id
    LEFT JOIN now_playing AS np ON np.movie_id = m.id
        AND np.user_id = $2
WHERE
    m.id = $1
GROUP BY
    1,
    r.rating,
    r.created_at
		`, id, userID)

	return movie, err
}

func (r *MovieRepository) GetReviewByMovieID(movieID string, userID string) (types.Review, error) {
	var review types.Review

	err := r.db.Get(&review, `
SELECT
    id,
    content,
    private
FROM
    review
WHERE
    movie_id = $1
    AND user_id = $2
		`, movieID, userID)

	return review, err
}

func (r *MovieRepository) RatingsByOthers(id string) (types.OthersStats, error) {
	var others types.OthersStats

	err := r.db.Get(&others, `
SELECT
    (
        SELECT
            count(DISTINCT user_id)
        FROM
            seen
        WHERE
            movie_id = $1) AS seen_count,
    (
        SELECT
            COALESCE(AVG(rating), 0)
        FROM
            latest_rating
        WHERE
            movie_id = $1) AS avg_rating
`, id)

	return others, err
}

func (r *MovieRepository) SeenByUser(id string, userID string) ([]movie.WatchedAt, error) {
	var watchedAt []movie.WatchedAt

	err := r.db.Select(&watchedAt, `
SELECT
    s.id,
    date,
    approximate_date,
    COALESCE(JSON_AGG(JSON_BUILD_OBJECT('id', lf.id, 'name', f.name) ORDER BY lower(f.name), f.id) FILTER (WHERE f.id IS NOT NULL), '[]') AS friends
FROM
    seen s
    LEFT JOIN seen_with sw ON sw.seen_id = s.id
    LEFT JOIN friend f ON f.id = sw.friend_id
    LEFT JOIN linked_friend lf ON lf.id = f.id
WHERE
    s.movie_id = $1
    AND s.user_id = $2
GROUP BY
    1
ORDER BY
    date DESC,
    -- Of two Watches on one day, the one logged last
    s.id DESC
`, id, userID)

	return watchedAt, err
}

func (r *MovieRepository) IsWatchlisted(id string, userID string) (bool, error) {
	var isInWatchlist bool

	err := r.db.Get(
		&isInWatchlist,
		`
		SELECT
		    EXISTS (
		        SELECT
		            *
		        FROM
		            watchlist
		        WHERE
		            movie_id = $1
		            AND user_id = $2)
`,
		id,
		userID,
	)

	return isInWatchlist, err
}

func (r *MovieRepository) Cast(id string) ([]types.JobCredits, bool, error) {
	var castOrCrew []CastDB

	err := r.db.Select(&castOrCrew, `
SELECT
    CASE mp.job
    WHEN 'cinematographer' THEN
        'Director of Photography'
    ELSE
        INITCAP(mp.job::text)
    END AS job,
    ARRAY_AGG(p.name ORDER BY num_movies DESC, p.popularity DESC, p.name ASC, p.id ASC) AS people_names,
    ARRAY_AGG(p.id ORDER BY num_movies DESC, p.popularity DESC, p.name ASC, p.id ASC) AS people_ids,
    CASE mp.job
    WHEN 'cast' THEN
        ARRAY_AGG(COALESCE(mp.character, '')
        ORDER BY num_movies DESC, p.popularity DESC, p.name ASC, p.id ASC)
    ELSE
        ARRAY[]::text[]
    END AS characters
FROM
    movie_person AS mp
    INNER JOIN person AS p ON p.id = mp.person_id
    -- Counts only this movie's people, through idx_person_id. A GROUP BY
    -- over movie_person joined here counts every person in the table.
    CROSS JOIN LATERAL (
        SELECT
            COUNT(*) AS num_movies
        FROM
            movie_person AS c
        WHERE
            c.person_id = p.id) AS movie_counts
WHERE
    mp.movie_id = $1
GROUP BY
    mp.job
    -- Sorts the cast and crew in a consistent order since UI renders
    -- it by looping through the array.
    -- Same as in movie-queries.go
ORDER BY
    CASE mp.job
    WHEN 'director' THEN
        1
    WHEN 'writer' THEN
        2
    WHEN 'cast' THEN
        3
    WHEN 'composer' THEN
        4
    WHEN 'producer' THEN
        5
    WHEN 'cinematographer' THEN
        6
    WHEN 'editor' THEN
        7
    END
		`, id)

	if err != nil {
		return nil, false, err
	}

	updatedCastOrCrew := make([]types.JobCredits, len(castOrCrew))
	hasCharacters := false

	for i, cast := range castOrCrew {
		characters := cast.Characters

		if cast.Job == "Cast" {
			for _, value := range characters {
				if value != "" {
					hasCharacters = true
					break
				}
			}
		}

		if len(characters) == 0 {
			characters = make([]string, len(cast.Names))
		}

		updatedCastOrCrew[i] = types.JobCredits{
			Job:    cast.Job,
			People: zipCast(cast.Names, cast.Ids, characters),
		}
	}

	return updatedCastOrCrew, hasCharacters, nil
}

func zipCast(names []string, ids []int32, characters []string) []types.Credit {
	zipped := make([]types.Credit, len(names))

	for i := range names {
		zipped[i] = types.Credit{
			Name:      names[i],
			ID:        int(ids[i]),
			Character: characters[i],
		}
	}

	return zipped
}

// Seen/Watched Queries
// =====================================================

// GetFriends returns the user's Friends by name.
func (r *MovieRepository) GetFriends(userID string) ([]list.DataListItem, error) {
	var friends []list.DataListItem
	err := r.db.Select(&friends, `
		SELECT
		    id AS "value",
		    name
		FROM
		    friend
		WHERE
		    user_id = $1
		ORDER BY
		    lower(name),
		    id
		`, userID)
	return friends, err
}

// GetSeenMovie returns the user's Watch, or sql.ErrNoRows when the user has
// no Watch with the ID.
func (r *MovieRepository) GetSeenMovie(seenID string, userID string) (types.WatchForm, error) {
	var watch types.WatchForm
	err := r.db.Get(&watch, `
SELECT
    date,
    approximate_date,
    COALESCE(ARRAY_AGG(sw.friend_id) FILTER (WHERE sw.friend_id IS NOT NULL), '{}') AS friend_ids
FROM
    seen s
    LEFT JOIN seen_with sw ON sw.seen_id = s.id
WHERE
    s.id = $1
    AND s.user_id = $2
GROUP BY
    id
`, seenID, userID)
	return watch, err
}

// DeleteSeenMovie deletes the user's Watch, or returns sql.ErrNoRows when the
// user has no Watch with the ID.
// Its links to Friends are removed by the seen_with cascade.
func (r *MovieRepository) DeleteSeenMovie(tx *sqlx.Tx, seenID string, userID string) error {
	res, err := tx.Exec(`DELETE FROM seen
WHERE id = $1
    AND user_id = $2`, seenID, userID)
	if err != nil {
		return err
	}

	return requireRow(res)
}

// UpdateSeenMovie updates the user's Watch, or returns sql.ErrNoRows when the
// user has no Watch with the ID. It lists the Friends with the IDs and names,
// as AddWatchFriends does.
func (r *MovieRepository) UpdateSeenMovie(seenID string, userID string, watchedAt time.Time, friends []string, newFriends []string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// seen.date holds UTC. Postgres would drop another zone's offset.
	res, err := tx.Exec(`UPDATE
    seen
SET
    date = $1,
    -- A new date is the one the user gave, so it's exact. Saving the same
    -- one, such as to change the Friends, keeps a stand-in.
    approximate_date = approximate_date
        AND date = $1
WHERE
    id = $2
    AND user_id = $3`, watchedAt.UTC(), seenID, userID)
	if err != nil {
		return err
	}

	// The seen_with statements below run only once the Watch is known to be
	// the user's
	if err := requireRow(res); err != nil {
		return err
	}

	_, err = tx.Exec(`DELETE FROM seen_with
WHERE seen_id = $1`, seenID)
	if err != nil {
		return err
	}

	if err := AddWatchFriends(tx, seenID, userID, friends, newFriends); err != nil {
		return err
	}

	return tx.Commit()
}

// requireRow returns sql.ErrNoRows when a statement changed no rows.
func requireRow(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// Ratings Queries
// =====================================================

func (r *MovieRepository) DeleteRating(tx *sqlx.Tx, movieID int, userID string) error {
	_, err := tx.Exec(`DELETE FROM rating
WHERE movie_id = $1
    AND user_id = $2`, movieID, userID)
	return err
}

func (r *MovieRepository) AddRating(tx *sqlx.Tx, userID string, movieID int, rating int) error {
	_, err := tx.Exec(`INSERT INTO rating (user_id, movie_id, rating)
    VALUES ($1, $2, $3)`, userID, movieID, rating)
	return err
}

// UpdateRating changes the user's latest Rating of the movie, leaving earlier
// ones as they were. It returns sql.ErrNoRows when the user hasn't rated it.
func (r *MovieRepository) UpdateRating(userID string, movieID int, rating int) error {
	result, err := r.db.Exec(`
UPDATE
    rating
SET
    rating = $1,
    updated_at = NOW()
WHERE
    id = (
        SELECT
            id
        FROM
            latest_rating
        WHERE
            movie_id = $2
            AND user_id = $3)`, rating, movieID, userID)

	if err != nil {
		return err
	}

	return requireRow(result)
}

// General Movie Queries
// =====================================================

func (r *MovieRepository) GetMovieByIDSimple(movieID int) (types.Movie, error) {
	var movie types.Movie
	err := r.db.Get(&movie, `SELECT
    id,
    title,
    runtime,
    imdb_id,
    tmdb_id
FROM
    movie
WHERE
    id = $1`, movieID)
	return movie, err
}

// GetMovieByImdbID returns the movie with the IMDb ID, or the TMDB ID when
// it's all digits.
func (r *MovieRepository) GetMovieByImdbID(imdbID string) (types.Movie, error) {
	if imdbID == "" {
		return types.Movie{}, sql.ErrNoRows
	}

	var movie types.Movie
	var err error

	if tmdbID, parseErr := strconv.Atoi(imdbID); parseErr == nil {
		err = r.db.Get(&movie, "SELECT title, id FROM movie WHERE tmdb_id = $1", tmdbID)
	} else {
		err = r.db.Get(&movie, "SELECT title, id FROM movie WHERE imdb_id = $1", imdbID)
	}

	return movie, err
}

func (r *MovieRepository) GetMovieTitleAndImdbID(movieID string) (types.Movie, error) {
	var movie types.Movie
	err := r.db.Get(&movie, `
SELECT
    imdb_id,
    title
FROM
    movie
WHERE
    id = $1`, movieID)
	return movie, err
}

func (r *MovieRepository) GetUserWatchProviders(userID string) (string, error) {
	var storedProviders string
	err := r.db.Get(&storedProviders, `
SELECT
    watch_providers
FROM
    "user"
WHERE
    id = $1`, userID)
	return storedProviders, err
}

func (r *MovieRepository) GetAllSeries() ([]list.DataListItem, error) {
	var options []list.DataListItem
	err := r.db.Select(&options, `SELECT
    id AS "value",
    name
FROM
    series
ORDER BY
    name ASC`)
	return options, err
}

// GetMovieAwards returns the movie's awards of every ceremony, wins first.
func (r *MovieRepository) GetMovieAwards(imdbID string) (types.Awards, error) {
	if imdbID == "" {
		return nil, nil
	}

	var awards types.Awards
	err := r.db.Select(&awards, `
SELECT
    name AS category,
    year,
    COALESCE(JSONB_AGG(
            CASE WHEN person IS NOT NULL
                AND person_id IS NOT NULL THEN
                JSONB_BUILD_OBJECT('name', person, 'id', person_id)
            WHEN person IS NOT NULL THEN
                JSONB_BUILD_OBJECT('name', person)
            ELSE
                JSONB_BUILD_OBJECT('name', 'N/A')
            END ORDER BY person) FILTER (WHERE person IS NOT NULL
            OR person_id IS NOT NULL), '[]'::jsonb) AS nominees,
    winner,
    detail,
    type
FROM
    award
WHERE
    imdb_id = $1
GROUP BY
    name,
    year,
    winner,
    detail,
    type
ORDER BY
    winner DESC,
    category ASC,
    year,
    detail,
    type
		`, imdbID)
	return awards, err
}

// Now Playing Queries
// =====================================================

func (r *MovieRepository) DeleteNowPlayingDirect(userID string, movieID int) error {
	_, err := r.db.Exec(`
DELETE FROM now_playing
WHERE user_id = $1
    AND movie_id = $2`, userID, movieID)
	return err
}

func (r *MovieRepository) UpdateNowPlaying(movieID int, position float64, userID string) error {
	_, err := r.db.Exec(`
		INSERT INTO now_playing (movie_id, position, user_id)
		    VALUES ($1, $2, $3)
		ON CONFLICT (movie_id, user_id)
		    DO UPDATE SET
		        position = excluded.position
	`, movieID, position, userID)
	return err
}
