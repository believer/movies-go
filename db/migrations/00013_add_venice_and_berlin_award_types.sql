-- +goose Up
-- The Venice Film Festival's Golden Lion (#319) and the Berlin International
-- Film Festival's Golden Bear (#320), beside Cannes
ALTER TYPE award_type ADD VALUE 'venice';
ALTER TYPE award_type ADD VALUE 'berlin';
