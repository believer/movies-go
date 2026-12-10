-- +goose Up
-- People who founded or own a production company, from Wikidata. Keyed by
-- TMDB IDs rather than rows, so a pair matches as soon as movie intake adds
-- its person and company. cmd/sync-own-companies fills it.
CREATE TABLE own_company (
    person_tmdb_id integer NOT NULL,
    company_tmdb_id integer NOT NULL,
    founded boolean NOT NULL,
    owned boolean NOT NULL,
    PRIMARY KEY (person_tmdb_id, company_tmdb_id),
    CHECK (founded OR owned)
);

CREATE INDEX own_company_company_tmdb_id ON own_company (company_tmdb_id);
