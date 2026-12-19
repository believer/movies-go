-- +goose Up
-- My Watch Providers named SVT and Apple TV, while JustWatch/TMDB name the
-- providers SVT Play and Apple TV Store, so saved choices didn't match.
-- Rename the tokens in each stored comma-separated list, keeping their place.
UPDATE "user"
SET watch_providers = array_to_string(
    ARRAY(
        SELECT CASE
            WHEN p.provider = 'SVT' THEN 'SVT Play'
            WHEN p.provider = 'Apple TV' THEN 'Apple TV Store'
            ELSE p.provider
        END
        FROM unnest(string_to_array(watch_providers, ',')) WITH ORDINALITY AS p(provider, idx)
        ORDER BY p.idx
    ),
    ','
)
WHERE 'SVT' = ANY (string_to_array(watch_providers, ','))
    OR 'Apple TV' = ANY (string_to_array(watch_providers, ','));
