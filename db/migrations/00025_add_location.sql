-- +goose Up
-- Where a user watched a movie: a name each user keeps for themselves,
-- never shown to anyone else (GLOSSARY.md).
CREATE TABLE location (
    id serial PRIMARY KEY,
    user_id integer NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
    name text NOT NULL,
    created_at timestamp without time zone DEFAULT now() NOT NULL
);

CREATE UNIQUE INDEX location_user_id_name ON location (user_id, lower(name));

ALTER TABLE seen
    ADD COLUMN location_id integer REFERENCES location (id) ON DELETE SET NULL;

CREATE INDEX seen_location_id ON seen (location_id)
WHERE
    location_id IS NOT NULL;
