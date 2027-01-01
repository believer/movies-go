-- +goose Up
-- Movies without an IMDb ID store '' and should not collide on a unique
-- constraint (#432). Postgres foreign keys cannot target a partial unique
-- index, so award_imdb_id_fkey is dropped alongside movie_imdb_id_key.
ALTER TABLE award
    DROP CONSTRAINT award_imdb_id_fkey;

ALTER TABLE movie
    DROP CONSTRAINT movie_imdb_id_key;

CREATE UNIQUE INDEX movie_imdb_id_unique ON movie (imdb_id)
WHERE
    imdb_id <> '';
