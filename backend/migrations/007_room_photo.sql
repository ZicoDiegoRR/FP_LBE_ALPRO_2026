-- Migrasi Manual: 007_room_photo.sql
PRAGMA foreign_keys = ON;

ALTER TABLE rooms ADD COLUMN photo_key TEXT NOT NULL DEFAULT '';
ALTER TABLE rooms ADD COLUMN photo_mime TEXT NOT NULL DEFAULT '';
