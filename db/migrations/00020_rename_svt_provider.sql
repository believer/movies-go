-- +goose Up
-- The watch provider SVT is SVT Play on TMDB and JustWatch, so a saved SVT
-- never matched a movie's providers (#383). array_replace renames the whole
-- name in each saved list and keeps its place.
UPDATE
    "user"
SET
    watch_providers = array_to_string(array_replace(string_to_array(watch_providers, ','), 'SVT', 'SVT Play'), ',')
WHERE
    'SVT' = ANY (string_to_array(watch_providers, ','));
