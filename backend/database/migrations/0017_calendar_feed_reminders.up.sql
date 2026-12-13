ALTER TABLE calendar_events ADD COLUMN feed_uid TEXT;
ALTER TABLE calendar_events ADD COLUMN reminders_overridden INTEGER NOT NULL DEFAULT 0 CHECK (reminders_overridden IN (0, 1));
CREATE UNIQUE INDEX calendar_events_feed_uid ON calendar_events(import_id, feed_uid) WHERE feed_uid IS NOT NULL;
