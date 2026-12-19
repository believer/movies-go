-- +goose Up
-- Awards of the same name, year and person from different ceremonies, like
-- the Golden Globes' and BAFTAs' Best Director, are kept apart (#326)
DROP INDEX award_unique;

CREATE UNIQUE INDEX award_unique ON award (type, imdb_id, name, year, person, detail) NULLS NOT DISTINCT;

-- A movie's awards were found through award_unique, which led with imdb_id
CREATE INDEX award_imdb_id_idx ON award (imdb_id);
