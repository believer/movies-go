-- +goose Up
-- My Watch Providers named SVT, while TMDB/Just Watch names the provider SVT
-- Play, so the saved choice didn't match. Rename the token in each stored
-- comma-separated list, keeping its place.
UPDATE "user"
SET watch_providers = array_to_string(
    ARRAY(
        SELECT CASE WHEN p.provider = 'SVT' THEN 'SVT Play' ELSE p.provider END
        FROM unnest(string_to_array(watch_providers, ',')) WITH ORDINALITY AS p(provider, idx)
        ORDER BY p.idx
    ),
    ','
)
WHERE 'SVT' = ANY (string_to_array(watch_providers, ','));
