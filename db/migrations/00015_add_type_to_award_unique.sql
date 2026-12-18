-- +goose Up
-- Awards of the same name, year and person from different ceremonies, like
-- the Golden Globes' and BAFTAs' Best Director, are kept apart (#326)
DROP INDEX award_unique;

CREATE UNIQUE INDEX award_unique ON award (type, imdb_id, name, year, person, detail) NULLS NOT DISTINCT;
