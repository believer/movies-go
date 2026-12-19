-- +goose Up
-- A diary import from another service's export (IMDb or Letterboxd). The
-- export is parsed into import_item rows up front, then each is logged as a
-- Watch in order. A job is done when none of its items has an outcome.
CREATE TABLE import_job (
    id serial PRIMARY KEY,
    user_id integer NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
    source text NOT NULL,
    -- Rows the export had that it doesn't import, such as TV episodes, so
    -- the summary can say how many were left out
    skipped integer NOT NULL DEFAULT 0,
    created_at timestamp without time zone DEFAULT now() NOT NULL
);

CREATE INDEX import_job_user_id_idx ON import_job (user_id, id DESC);

CREATE TABLE import_item (
    id serial PRIMARY KEY,
    job_id integer NOT NULL REFERENCES import_job (id) ON DELETE CASCADE,
    position integer NOT NULL,
    title text NOT NULL,
    year integer,
    imdb_id text,
    watched_on date NOT NULL,
    -- watched_on is the day the export rated or listed the movie, not a day
    -- it was watched, so any Watch of the movie counts as this one
    approximate_date boolean NOT NULL DEFAULT false,
    rating smallint CHECK (rating IS NULL OR (rating >= 1 AND rating <= 10)),
    review text,
    outcome text CHECK (outcome IS NULL OR outcome IN ('imported', 'existing', 'not_found', 'failed')),
    UNIQUE (job_id, position)
);

-- A job finds its next unprocessed item in order
CREATE INDEX import_item_pending_idx ON import_item (job_id, position)
WHERE
    outcome IS NULL;
