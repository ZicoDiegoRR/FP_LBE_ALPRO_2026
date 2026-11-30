-- Migrasi Manual: 003_profile_photo.sql
PRAGMA foreign_keys = ON;

ALTER TABLE profiles ADD COLUMN photo_key TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN photo_mime TEXT NOT NULL DEFAULT '';
