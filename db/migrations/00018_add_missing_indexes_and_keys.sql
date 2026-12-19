-- +goose Up
-- Missing and redundant indexes, and missing keys (#343)
-- The pages of a company, country or language, a person's awards and a
-- Friend's Watches look rows up by these columns
CREATE INDEX movie_company_company_id_idx ON movie_company (company_id);

CREATE INDEX movie_country_country_id_idx ON movie_country (country_id);

CREATE INDEX movie_language_language_id_idx ON movie_language (language_id);

CREATE INDEX award_person_id_idx ON award (person_id);

CREATE INDEX seen_with_friend_id_idx ON seen_with (friend_id);

-- Served only user 1, and (user_id, movie_id) covers a lookup by user
DROP INDEX idx_seen_user_filtered;

DROP INDEX seen_user_id_idx;

-- A Watchlist entry and a Now playing row belong to a movie and a user that
-- exist. The production backup had no rows without them.
ALTER TABLE watchlist
    ADD CONSTRAINT watchlist_movie_id_fkey FOREIGN KEY (movie_id) REFERENCES movie (id),
    ADD CONSTRAINT watchlist_user_id_fkey FOREIGN KEY (user_id) REFERENCES "user" (id);

ALTER TABLE now_playing
    ADD CONSTRAINT now_playing_pkey PRIMARY KEY USING INDEX movie_id_user_pkey,
    ADD CONSTRAINT now_playing_movie_id_fkey FOREIGN KEY (movie_id) REFERENCES movie (id),
    ADD CONSTRAINT now_playing_user_id_fkey FOREIGN KEY (user_id) REFERENCES "user" (id);

-- Deleting a Watch removes its links to Friends
ALTER TABLE seen_with
    DROP CONSTRAINT seen_with_seen_id_fkey,
    ADD CONSTRAINT seen_with_seen_id_fkey FOREIGN KEY (seen_id) REFERENCES seen (id) ON DELETE CASCADE;
