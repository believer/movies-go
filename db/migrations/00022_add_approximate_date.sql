-- +goose Up
-- A Watch whose date is a stand-in, such as the day the movie was rated, not
-- the day it was seen (#413). Stats that need the day leave it out.
ALTER TABLE seen
    ADD COLUMN approximate_date boolean NOT NULL DEFAULT false;

-- Watches before 2012 are a bulk import of the years before tracking
-- started, dated to a few days of 2011, so the stats left out every year
-- before 2012
UPDATE
    seen
SET
    approximate_date = true
WHERE
    date < '2012-01-01';
