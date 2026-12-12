-- +goose Up
-- Someone a user watches movies with: a name each user keeps for themselves,
-- not an account (GLOSSARY.md).
CREATE TABLE friend (
    id serial PRIMARY KEY,
    user_id integer NOT NULL REFERENCES "user" (id),
    name text NOT NULL,
    created_at timestamp without time zone DEFAULT now() NOT NULL
);

CREATE UNIQUE INDEX friend_user_id_name ON friend (user_id, lower(name));

-- A Watch is seen with Friends instead of users. other_user_id stays, nullable,
-- for the release this one replaces, and goes once no deployed code writes it.
ALTER TABLE seen_with
    ADD COLUMN friend_id integer REFERENCES friend (id) ON DELETE CASCADE,
    ALTER COLUMN other_user_id DROP NOT NULL;

-- Each user gets a Friend for every user they have a Watch with
INSERT INTO friend (user_id, name)
SELECT DISTINCT
    s.user_id,
    u.name
FROM
    seen_with sw
    INNER JOIN seen s ON s.id = sw.seen_id
    INNER JOIN "user" u ON u.id = sw.other_user_id
ON CONFLICT
    DO NOTHING;

UPDATE
    seen_with sw
SET
    friend_id = f.id
FROM
    seen s,
    "user" u,
    friend f
WHERE
    s.id = sw.seen_id
    AND u.id = sw.other_user_id
    AND f.user_id = s.user_id
    AND lower(f.name) = lower(u.name);

-- Two users with the same name become one Friend, so a Watch with both keeps
-- one row
DELETE FROM seen_with a USING seen_with b
WHERE a.seen_id = b.seen_id
    AND a.friend_id = b.friend_id
    AND a.other_user_id > b.other_user_id;

CREATE UNIQUE INDEX seen_with_seen_id_friend_id ON seen_with (seen_id, friend_id);
