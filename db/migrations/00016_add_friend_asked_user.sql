-- +goose Up
-- Usernames are unique in any case, so a username asks one account
DROP INDEX user_username_key;

CREATE UNIQUE INDEX user_username_key ON "user" (lower(username));

-- A link request reaches only the account that had the username when it was
-- asked (GLOSSARY.md), so a username taken later can't claim it. A username
-- nobody had leaves asked_user_id empty, and the request reaches no one.
-- asked_user_id stays on a linked Friend, like link_username.
ALTER TABLE friend
    ADD COLUMN asked_user_id integer REFERENCES "user" (id);

-- A Friend linked already asked their account. A request waiting reaches its
-- account only when the account is older than the Friend, so it existed when
-- asked. A request to an account created since is asked again.
UPDATE
    friend f
SET
    asked_user_id = coalesce(f.linked_user_id, (
            SELECT
                u.id
            FROM "user" u
            WHERE
                lower(u.username) = lower(f.link_username)
                AND u.created_at < f.created_at))
WHERE
    f.link_username IS NOT NULL;

-- One Friend per username asked, in any case
DROP INDEX friend_user_id_link_username;

CREATE UNIQUE INDEX friend_user_id_link_username ON friend (user_id, lower(link_username));

-- A user's Inbox finds the requests to their account
DROP INDEX friend_link_username;

CREATE INDEX friend_asked_user_id ON friend (asked_user_id)
WHERE
    linked_user_id IS NULL;
