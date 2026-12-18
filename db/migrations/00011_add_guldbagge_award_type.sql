-- +goose Up
-- Sweden's Guldbagge Awards (#314), beside the Academy Awards and BAFTAs
ALTER TYPE award_type ADD VALUE 'guldbagge';
