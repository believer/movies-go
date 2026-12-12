-- +goose Up
-- A user's Friends linked both ways, whose Profiles the user sees
-- (GLOSSARY.md). Read a Profile only through this view, so a link that
-- holds on one side alone shows nothing.
CREATE VIEW linked_friend AS
SELECT
    f.id,
    f.user_id,
    f.name,
    f.link_username AS username,
    f.linked_user_id
FROM
    friend f
WHERE
    f.linked_user_id IS NOT NULL
    AND EXISTS (
        SELECT
            1
        FROM
            friend back
        WHERE
            back.user_id = f.linked_user_id
            AND back.linked_user_id = f.user_id);
