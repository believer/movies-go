package db

import (
	"believer/movies/db/dbtest"
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loadSQL runs a schema file the way psql would. The dumps set an empty
// search_path for the session, so the settings are reset afterwards.
func loadSQL(t *testing.T, db *sqlx.DB, file string) {
	t.Helper()

	sql, err := os.ReadFile(file)
	require.NoError(t, err)

	_, err = db.Exec(string(sql))
	require.NoError(t, err)

	_, err = db.Exec(`RESET ALL`)
	require.NoError(t, err)
}

func appliedVersions(t *testing.T, db *sqlx.DB) []int64 {
	t.Helper()

	var versions []int64
	err := db.Select(&versions, `SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY id`)
	require.NoError(t, err)

	return versions
}

func TestMigrateEmptyDatabase(t *testing.T) {
	db := dbtest.Scratch(t)

	// One connection, so the queries below run on the one the baseline used
	db.SetMaxOpenConns(1)

	applied, err := Migrate(context.Background(), db.DB)
	require.NoError(t, err)

	assert.Equal(t, []string{"baseline", "00002_add_latest_rating.sql"}, applied[:2])

	assert.Equal(t, []int64{0, 1}, appliedVersions(t, db)[:2])

	// Unqualified, so this fails if the baseline left an empty search_path
	var count int
	require.NoError(t, db.Get(&count, `SELECT count(*) FROM movie`))
	assert.Equal(t, 0, count)
}

// Production had the schema before it had migrations. Migrating it records
// the baseline without running it, and keeps its data.
func TestMigrateBaselinesExistingSchema(t *testing.T) {
	db := dbtest.Scratch(t)
	loadSQL(t, db, "migrations/baseline.sql")

	_, err := db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('Inception', 'tt1375666')`)
	require.NoError(t, err)

	_, err = Migrate(context.Background(), db.DB)
	require.NoError(t, err)

	assert.Equal(t, []int64{0, 1}, appliedVersions(t, db)[:2])

	var titles []string
	require.NoError(t, db.Select(&titles, `SELECT title FROM movie`))
	assert.Equal(t, []string{"Inception"}, titles)
}

// Before Friends, a Watch was seen with other users. Migrating gives each
// user a Friend for every user they watched with, and only those, and points
// their Watches at them.
func TestMigrateBackfillsFriends(t *testing.T) {
	db := dbtest.Scratch(t)
	loadSQL(t, db, "migrations/baseline.sql")

	_, err := db.Exec(`
INSERT INTO "user" (id, username, password_hash, name)
    VALUES (1, 'one', '', 'One'), (2, 'two', '', 'Two'), (3, 'three', '', 'Three');
INSERT INTO movie (id, title, imdb_id) VALUES (1, 'Heat', 'tt0113277');
-- User 1 watches twice with user 2 and once with user 3, user 2 once with
-- user 1. Nobody watches with themselves or with every user
INSERT INTO seen (id, user_id, movie_id, date) VALUES
    (1, 1, 1, '2020-01-01'), (2, 1, 1, '2021-01-01'), (3, 2, 1, '2020-01-01');
INSERT INTO seen_with (seen_id, other_user_id) VALUES (1, 2), (1, 3), (2, 2), (3, 1);`)
	require.NoError(t, err)

	_, err = Migrate(context.Background(), db.DB)
	require.NoError(t, err)

	var friends []string
	require.NoError(t, db.Select(&friends, `SELECT user_id || ':' || name FROM friend ORDER BY user_id, name`))
	assert.Equal(t, []string{"1:Three", "1:Two", "2:One"}, friends)

	var seenWith []string
	require.NoError(t, db.Select(&seenWith, `
SELECT sw.seen_id || ':' || f.name
FROM seen_with sw
    INNER JOIN friend f ON f.id = sw.friend_id
        AND f.user_id = (SELECT user_id FROM seen WHERE id = sw.seen_id)
ORDER BY sw.seen_id, f.name`))
	assert.Equal(t, []string{"1:Three", "1:Two", "2:Two", "3:One"}, seenWith)
}

// While migration 00005 deployed, the release before it went on tagging
// Watches with other users. Migrating on gives those their Friends too, and
// leaves seen_with with Friends alone.
func TestMigrateBackfillsFriendsTaggedDuringTheDeploy(t *testing.T) {
	db := dbtest.Scratch(t)
	ctx := context.Background()

	provider, err := newProvider(db.DB)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 8)
	require.NoError(t, err)

	_, err = db.Exec(`
INSERT INTO "user" (id, username, password_hash, name)
    VALUES (1, 'one', '', 'One'), (2, 'two', '', 'Two'), (3, 'three', '', 'Three'), (4, 'two-too', '', 'TWO');
INSERT INTO movie (id, title, imdb_id) VALUES (1, 'Heat', 'tt0113277');
INSERT INTO seen (id, user_id, movie_id, date) VALUES
    (1, 1, 1, '2020-01-01'), (2, 1, 1, '2021-01-01'), (3, 1, 1, '2022-01-01');
-- User 1's Friend from migration 00005
INSERT INTO friend (id, user_id, name) VALUES (1, 1, 'Two');
SELECT setval(pg_get_serial_sequence('friend', 'id'), 1);
INSERT INTO seen_with (seen_id, other_user_id, friend_id) VALUES
    -- By the old release: a user with a Friend already, and one without
    (1, 2, NULL), (1, 3, NULL),
    -- The same Watch by both releases
    (2, 2, NULL), (2, NULL, 1),
    -- Two users whose names are the same Friend's
    (3, 2, NULL), (3, 4, NULL);`)
	require.NoError(t, err)

	_, err = Migrate(ctx, db.DB)
	require.NoError(t, err)

	var friends []string
	require.NoError(t, db.Select(&friends, `SELECT user_id || ':' || name FROM friend ORDER BY user_id, name`))
	assert.Equal(t, []string{"1:Three", "1:Two"}, friends)

	var seenWith []string
	require.NoError(t, db.Select(&seenWith, `
SELECT sw.seen_id || ':' || f.name
FROM seen_with sw
    INNER JOIN friend f ON f.id = sw.friend_id
ORDER BY sw.seen_id, f.name`))
	assert.Equal(t, []string{"1:Three", "1:Two", "2:Two", "3:Two"}, seenWith)

	var columns []string
	require.NoError(t, db.Select(&columns, `SELECT column_name FROM information_schema.columns WHERE table_name = 'seen_with' ORDER BY column_name`))
	assert.Equal(t, []string{"friend_id", "seen_id"}, columns)

	_, err = db.Exec(`INSERT INTO seen_with (seen_id, friend_id) VALUES (1, NULL)`)
	assert.Error(t, err, "friend_id is required")
}

// Pages show times in the viewer's time zone (#276). A Watch or Rating
// saved as a date sat at midnight UTC, the day before west of UTC, and
// moves to noon UTC. A Watch typed in Stockholm time was read as UTC, and
// one stored later than a Rating of the movie saved up to Stockholm's
// offset before it is late by that offset.
func TestMigrateFixesWatchTimes(t *testing.T) {
	db := dbtest.Scratch(t)
	ctx := context.Background()

	provider, err := newProvider(db.DB)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 9)
	require.NoError(t, err)

	_, err = db.Exec(`
INSERT INTO "user" (id, username, password_hash, name)
    VALUES (1, 'one', '', 'One'), (2, 'two', '', 'Two');
INSERT INTO movie (id, title, imdb_id)
    SELECT id, 'Movie ' || id, 'tt' || id FROM generate_series(1, 10) AS id;
INSERT INTO seen (id, user_id, movie_id, date) VALUES
    -- Saved as dates
    (1, 1, 1, '2015-03-02 00:00'),
    -- Rated an hour before noon, so moving it first would make it late
    (2, 1, 2, '2015-03-04 00:00'),
    -- Typed in Stockholm time: half an hour after its Rating in winter time,
    -- UTC+1, and an hour and a half after in summer time, UTC+2
    (3, 1, 3, '2024-01-10 21:30'),
    (4, 1, 4, '2024-06-10 21:30'),
    -- Further after its Rating than the offset
    (5, 1, 5, '2024-01-12 22:30'),
    -- Before its Rating
    (6, 1, 6, '2024-01-14 20:00'),
    -- After another user's Rating of the movie
    (7, 1, 7, '2024-01-16 21:00'),
    -- Logged by the server's clock, in UTC
    (8, 1, 8, '2024-01-18 21:00:30.5'),
    -- Late, and midnight once it's fixed: a time, not a date
    (9, 1, 9, '2024-01-20 01:00'),
    -- Already at noon
    (10, 1, 10, '2024-01-22 12:00');
INSERT INTO rating (id, user_id, movie_id, rating, created_at, updated_at) VALUES
    (1, 1, 1, 8, '2015-03-02 00:00', '2015-03-02 00:00'),
    (2, 1, 2, 8, '2015-03-04 11:00', '2015-03-04 11:00'),
    (3, 1, 3, 8, '2024-01-10 21:00:12.5', '2024-01-10 21:00:12.5'),
    (4, 1, 4, 8, '2024-06-10 20:00:05', '2024-06-10 20:00:05'),
    (5, 1, 5, 8, '2024-01-12 21:00:00.3', '2024-01-12 21:00:00.3'),
    (6, 1, 6, 8, '2024-01-14 20:30', '2024-01-14 20:30'),
    (7, 2, 7, 8, '2024-01-16 20:45', '2024-01-16 20:45'),
    (8, 1, 8, 8, '2024-01-18 20:45', '2024-01-18 20:45'),
    (9, 1, 9, 8, '2024-01-20 00:30', '2024-01-20 00:30'),
    -- Saved as a date, and updated before it: an import's
    (10, 1, 1, 9, '2016-05-01 00:00', '2011-08-10 00:00');`)
	require.NoError(t, err)

	_, err = Migrate(ctx, db.DB)
	require.NoError(t, err)

	var watches []string
	require.NoError(t, db.Select(&watches, `SELECT id || ' ' || to_char(date, 'YYYY-MM-DD HH24:MI:SS.US') FROM seen ORDER BY id`))
	assert.Equal(t, []string{
		"1 2015-03-02 12:00:00.000000",
		"2 2015-03-04 12:00:00.000000",
		"3 2024-01-10 20:30:00.000000",
		"4 2024-06-10 19:30:00.000000",
		"5 2024-01-12 22:30:00.000000",
		"6 2024-01-14 20:00:00.000000",
		"7 2024-01-16 21:00:00.000000",
		"8 2024-01-18 21:00:30.500000",
		"9 2024-01-20 00:00:00.000000",
		"10 2024-01-22 12:00:00.000000",
	}, watches)

	var ratings []string
	require.NoError(t, db.Select(&ratings, `
SELECT id || ' ' || to_char(created_at, 'YYYY-MM-DD HH24:MI') || ' ' || to_char(updated_at, 'YYYY-MM-DD HH24:MI')
FROM rating
WHERE id IN (1, 2, 10)
ORDER BY id`))
	assert.Equal(t, []string{
		"1 2015-03-02 12:00 2015-03-02 12:00",
		"2 2015-03-04 11:00 2015-03-04 11:00",
		"10 2016-05-01 12:00 2011-08-10 00:00",
	}, ratings)
}

// The watch provider SVT is SVT Play on TMDB (#383), so a saved choice still
// matches and stays checked in Settings. Apple TV, which only ever matched
// the subscription, stays Apple TV: Apple TV Store is a choice of its own.
func TestMigrateRenamesSVTProvider(t *testing.T) {
	db := dbtest.Scratch(t)
	ctx := context.Background()

	provider, err := newProvider(db.DB)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 19)
	require.NoError(t, err)

	_, err = db.Exec(`
INSERT INTO "user" (id, username, password_hash, name, watch_providers) VALUES
    (1, 'one', '', 'One', 'SVT'),
    (2, 'two', '', 'Two', 'Netflix,SVT,SF Anytime'),
    (3, 'three', '', 'Three', 'Netflix,HBO Max'),
    (4, 'four', '', 'Four', 'SVT Play'),
    (5, 'five', '', 'Five', ''),
    (6, 'six', '', 'Six', 'Apple TV'),
    (7, 'seven', '', 'Seven', 'Netflix,Apple TV,SVT,SF Anytime'),
    (8, 'eight', '', 'Eight', 'Apple TV Store');`)
	require.NoError(t, err)

	_, err = Migrate(ctx, db.DB)
	require.NoError(t, err)

	var providers []string
	require.NoError(t, db.Select(&providers, `SELECT id || ':' || watch_providers FROM "user" ORDER BY id`))
	assert.Equal(t, []string{
		"1:SVT Play",
		"2:Netflix,SVT Play,SF Anytime",
		"3:Netflix,HBO Max",
		"4:SVT Play",
		"5:",
		"6:Apple TV",
		"7:Netflix,Apple TV,SVT Play,SF Anytime",
		"8:Apple TV Store",
	}, providers)
}

// Watches before 2012 are a bulk import dated to a few days of 2011, too
// untrustworthy for the stats (#413). They're flagged approximate for every
// user, so the stats leave them out as they did by year.
func TestMigrateFlagsWatchesBefore2012(t *testing.T) {
	db := dbtest.Scratch(t)
	ctx := context.Background()

	provider, err := newProvider(db.DB)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 21)
	require.NoError(t, err)

	_, err = db.Exec(`
INSERT INTO "user" (id, username, password_hash, name)
    VALUES (1, 'one', '', 'One'), (2, 'two', '', 'Two');
INSERT INTO movie (id, title, imdb_id)
    SELECT id, 'Movie ' || id, 'tt' || id FROM generate_series(1, 5) AS id;
INSERT INTO seen (id, user_id, movie_id, date) VALUES
    (1, 1, 1, '2011-08-10 12:00'),
    (2, 1, 2, '2001-07-12 12:00'),
    (3, 1, 3, '2011-12-31 23:59:59.5'),
    (4, 1, 4, '2012-01-01 00:00'),
    (5, 2, 5, '2005-03-03 20:00'),
    (6, 2, 5, '2024-05-05 20:00');`)
	require.NoError(t, err)

	_, err = Migrate(ctx, db.DB)
	require.NoError(t, err)

	var approximate []int
	require.NoError(t, db.Select(&approximate, `SELECT id FROM seen WHERE approximate_date ORDER BY id`))
	assert.Equal(t, []int{1, 2, 3, 5}, approximate)
}

// db/schema.sql, which tests and E2E load, records every migration, so the
// app starting against it has nothing to apply.
func TestMigrateSchemaFileIsUpToDate(t *testing.T) {
	db := dbtest.Scratch(t)
	loadSQL(t, db, "schema.sql")
	before := appliedVersions(t, db)

	applied, err := Migrate(context.Background(), db.DB)
	require.NoError(t, err)

	assert.Empty(t, applied)

	assert.Equal(t, before, appliedVersions(t, db))
}
