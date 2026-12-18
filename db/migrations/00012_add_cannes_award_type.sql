-- +goose Up
-- The Cannes Film Festival's top prize (#315), beside the other ceremonies
ALTER TYPE award_type ADD VALUE 'cannes';
