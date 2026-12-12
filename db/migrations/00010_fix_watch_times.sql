-- +goose Up
-- Pages show times in the viewer's time zone (#276), and seen.date and
-- rating.created_at hold UTC.
--
-- A Watch saved as a date sits at midnight UTC, which is the day before west
-- of UTC. Noon UTC is the same date from UTC-12 to UTC+11, and keeps the UTC
-- date stats count by.
--
-- A time typed in the Watch forms was read as UTC, though typed in
-- Stockholm time, and so stored late by Stockholm's offset. A typed Watch,
-- on the minute, stored later than a Rating of the movie the user saved at
-- most that offset before it is one: it can't have been logged before it
-- happened. One statement, so a Watch the fix moves to midnight isn't then
-- taken for a date.
UPDATE
    seen s
SET
    date = CASE WHEN s.date::time = '00:00' THEN
        s.date + interval '12 hours'
    ELSE
        (s.date AT TIME ZONE 'Europe/Stockholm') AT TIME ZONE 'UTC'
    END
WHERE
    s.date::time = '00:00'
    OR (s.date = date_trunc('minute', s.date)
        AND EXISTS (
            SELECT
            FROM
                rating r
            WHERE
                r.user_id = s.user_id
                AND r.movie_id = s.movie_id
                AND r.created_at <= s.date
                -- Stockholm's offset from UTC at s.date
                AND s.date - r.created_at <= (s.date AT TIME ZONE 'UTC') - (s.date AT TIME ZONE 'Europe/Stockholm')));

-- A Rating saved as a date, likewise. updated_at moves with it when they're
-- the same, so it's never earlier.
UPDATE
    rating
SET
    created_at = created_at + interval '12 hours',
    updated_at = CASE WHEN updated_at = created_at THEN
        updated_at + interval '12 hours'
    ELSE
        updated_at
    END
WHERE
    created_at::time = '00:00';
