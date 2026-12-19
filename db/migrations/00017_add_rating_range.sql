-- +goose Up
-- A Rating is 1 to 10 (#331). Production held only 1 to 10 when this was
-- added.
ALTER TABLE rating
    ADD CONSTRAINT rating_range CHECK (rating BETWEEN 1 AND 10);
