-- +goose Up
-- Migration 00005 pointed seen_with at Friends while keeping other_user_id
-- for the release before it, which went on tagging Watches with other users
-- until the deploy finished. Those Watches get Friends the way 00005 gave
-- them, and other_user_id goes: no deployed code reads or writes it.
INSERT INTO friend (user_id, name)
SELECT DISTINCT
    s.user_id,
    u.name
FROM
    seen_with sw
    INNER JOIN seen s ON s.id = sw.seen_id
    INNER JOIN "user" u ON u.id = sw.other_user_id
WHERE
    sw.friend_id IS NULL
ON CONFLICT
    DO NOTHING;

-- A Watch can come to list a Friend twice: tagged by both releases, or
-- with two users of the same name. The index goes while the rows are
-- matched, and comes back as the primary key once each pair is one row.
DROP INDEX seen_with_seen_id_friend_id;

UPDATE
    seen_with sw
SET
    friend_id = f.id
FROM
    seen s,
    "user" u,
    friend f
WHERE
    sw.friend_id IS NULL
    AND s.id = sw.seen_id
    AND u.id = sw.other_user_id
    AND f.user_id = s.user_id
    AND lower(f.name) = lower(u.name);

DELETE FROM seen_with a USING seen_with b
WHERE a.seen_id = b.seen_id
    AND a.friend_id = b.friend_id
    AND a.ctid > b.ctid;

-- Every row has a Friend now. Any that somehow doesn't can't be shown, and
-- would stop the app from starting at the NOT NULL below.
DELETE FROM seen_with
WHERE friend_id IS NULL;

ALTER TABLE seen_with
    DROP COLUMN other_user_id,
    ADD PRIMARY KEY (seen_id, friend_id);
