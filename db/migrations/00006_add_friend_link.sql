-- +goose Up
-- A Friend can be linked to their account (GLOSSARY.md). The user asks by
-- username, which needn't exist, so asking tells nothing about who has an
-- account. The link holds once that account accepts. link_username stays on
-- a linked Friend.
ALTER TABLE friend
    ADD COLUMN link_username text,
    ADD COLUMN linked_user_id integer REFERENCES "user" (id);

-- One Friend per username asked, and per account linked
CREATE UNIQUE INDEX friend_user_id_link_username ON friend (user_id, link_username);

CREATE UNIQUE INDEX friend_user_id_linked_user_id ON friend (user_id, linked_user_id);

-- A user's Inbox finds the requests to their username
CREATE INDEX friend_link_username ON friend (link_username)
WHERE
    linked_user_id IS NULL;
