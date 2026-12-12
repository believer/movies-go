-- +goose Up
-- A Watch a linked Friend logged with the user, for the user to add to their
-- own diary or dismiss (GLOSSARY.md). answered_at is set either way, so
-- editing the Watch again doesn't suggest it again.
CREATE TABLE watch_suggestion (
    id serial PRIMARY KEY,
    seen_id integer NOT NULL REFERENCES seen (id) ON DELETE CASCADE,
    user_id integer NOT NULL REFERENCES "user" (id),
    created_at timestamp without time zone DEFAULT now() NOT NULL,
    answered_at timestamp without time zone,
    UNIQUE (seen_id, user_id)
);

-- A user's Inbox finds the suggestions to them
CREATE INDEX watch_suggestion_user_id ON watch_suggestion (user_id)
WHERE
    answered_at IS NULL;

-- The suggestions a user sees: unanswered, from a Friend still linked both
-- ways, and of a movie the user has no Watch of within 24 hours of the
-- suggested one. A rule read here, rather than kept in the table, holds in
-- whatever order Watches are logged, edited, deleted or unlinked.
CREATE VIEW open_watch_suggestion AS
SELECT
    ws.id,
    ws.user_id,
    s.movie_id,
    s.date AS watched_at,
    lf.id AS friend_id,
    lf.name AS friend_name,
    (
        SELECT
            MAX(mine.date)
        FROM
            seen mine
        WHERE
            mine.user_id = ws.user_id
            AND mine.movie_id = s.movie_id) AS logged_at
FROM
    watch_suggestion ws
    INNER JOIN seen s ON s.id = ws.seen_id
    INNER JOIN linked_friend lf ON lf.user_id = ws.user_id
        AND lf.linked_user_id = s.user_id
WHERE
    ws.answered_at IS NULL
    AND NOT EXISTS (
        SELECT
            1
        FROM
            seen mine
        WHERE
            mine.user_id = ws.user_id
            AND mine.movie_id = s.movie_id
            AND mine.date BETWEEN s.date - interval '24 hours' AND s.date + interval '24 hours');
