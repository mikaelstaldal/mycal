-- Generated from a freshly migrated database. Do not edit by hand.
-- Regenerate with:
-- go test ./internal/repository -run TestSchemaSnapshotMatchesFreshDatabase -update-schema

CREATE TABLE events (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		title            TEXT NOT NULL,
		description      TEXT NOT NULL DEFAULT '',
		start_time       TEXT NOT NULL,
		end_time         TEXT NOT NULL,
		all_day          INTEGER NOT NULL DEFAULT 0,
		color            TEXT NOT NULL DEFAULT '',
		recurrence_freq  TEXT NOT NULL DEFAULT '',
		recurrence_count INTEGER NOT NULL DEFAULT 0,
		recurrence_until TEXT NOT NULL DEFAULT '',
		recurrence_interval INTEGER NOT NULL DEFAULT 0,
		recurrence_by_day TEXT NOT NULL DEFAULT '',
		recurrence_by_monthday TEXT NOT NULL DEFAULT '',
		recurrence_by_month TEXT NOT NULL DEFAULT '',
		exdates TEXT NOT NULL DEFAULT '',
		rdates TEXT NOT NULL DEFAULT '',
		recurrence_parent_id INTEGER,
		recurrence_original_start TEXT NOT NULL DEFAULT '',
		duration         TEXT NOT NULL DEFAULT '',
		categories       TEXT NOT NULL DEFAULT '',
		url              TEXT NOT NULL DEFAULT '',
		reminder_minutes INTEGER NOT NULL DEFAULT 0,
		location         TEXT NOT NULL DEFAULT '',
		latitude         REAL,
		longitude        REAL,
		ics_uid          TEXT NOT NULL DEFAULT '',
		calendar_id      INTEGER NOT NULL DEFAULT 0,
		created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
		updated_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	, note_slug TEXT NOT NULL DEFAULT '', feed_id INTEGER REFERENCES feeds(id) ON DELETE SET NULL);

CREATE INDEX idx_events_start_time ON events(start_time);

CREATE INDEX idx_events_end_time ON events(end_time);

CREATE INDEX idx_events_recurrence_parent_id ON events(recurrence_parent_id);

CREATE INDEX idx_events_time_range ON events(start_time, end_time);

CREATE VIRTUAL TABLE events_fts USING fts5(
		title, description, content='events', content_rowid='id'
	);

CREATE TRIGGER events_ai AFTER INSERT ON events BEGIN
		INSERT INTO events_fts(rowid, title, description) VALUES (new.id, new.title, new.description);
	END;

CREATE TRIGGER events_ad AFTER DELETE ON events BEGIN
		INSERT INTO events_fts(events_fts, rowid, title, description) VALUES('delete', old.id, old.title, old.description);
	END;

CREATE TRIGGER events_au AFTER UPDATE ON events BEGIN
		INSERT INTO events_fts(events_fts, rowid, title, description) VALUES('delete', old.id, old.title, old.description);
		INSERT INTO events_fts(rowid, title, description) VALUES (new.id, new.title, new.description);
	END;

CREATE TABLE preferences (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT ''
	);

CREATE TABLE feeds (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		url TEXT NOT NULL,
		refresh_interval_minutes INTEGER NOT NULL DEFAULT 60,
		last_refreshed_at TEXT NOT NULL DEFAULT '',
		last_error TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		calendar_id INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
		updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	);

CREATE TABLE calendars (
		id    INTEGER PRIMARY KEY AUTOINCREMENT,
		name  TEXT NOT NULL UNIQUE,
		color TEXT NOT NULL DEFAULT 'dodgerblue'
	);

CREATE INDEX idx_events_ics_uid ON events(ics_uid);

CREATE INDEX idx_events_calendar_id ON events(calendar_id);

CREATE INDEX idx_feeds_calendar_id ON feeds(calendar_id);

CREATE TABLE api_tokens (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 slug TEXT NOT NULL UNIQUE,
 name TEXT NOT NULL,
 token_hash BLOB NOT NULL UNIQUE,
 created_at TEXT NOT NULL,
 expires_at TEXT NOT NULL
 );

CREATE TABLE api_token_calendars (
 token_id INTEGER NOT NULL REFERENCES api_tokens(id) ON DELETE CASCADE,
 calendar_id INTEGER NOT NULL REFERENCES calendars(id) ON DELETE CASCADE,
 PRIMARY KEY(token_id, calendar_id)
 );

CREATE TABLE device_authorizations (
 device_code_hash BLOB PRIMARY KEY NOT NULL,
 user_code TEXT UNIQUE NOT NULL,
 client_id TEXT NOT NULL,
 name TEXT NOT NULL,
 requested_scope TEXT NOT NULL,
 requested_lifetime TEXT NOT NULL,
 requester TEXT NOT NULL,
 created_at TEXT NOT NULL,
 expires_at TEXT NOT NULL,
 last_poll_at TEXT NOT NULL DEFAULT '',
 interval INTEGER NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','denied')),
 granted_scope TEXT NOT NULL DEFAULT '',
 granted_expiry TEXT NOT NULL DEFAULT ''
);

CREATE TRIGGER device_authorizations_resource_deleted
AFTER DELETE ON calendars BEGIN
 DELETE FROM device_authorizations
 WHERE status='approved'
 AND instr(' ' || granted_scope || ' ', ' calendar:' || OLD.id || ' ') > 0;
END;

CREATE INDEX idx_events_feed_id ON events(feed_id);

CREATE TABLE device_authorization_rates (
 requester TEXT PRIMARY KEY NOT NULL,
 window_start TEXT NOT NULL,
 issued INTEGER NOT NULL
);

PRAGMA user_version = 8;
