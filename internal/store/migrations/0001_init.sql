-- All times are Unix milliseconds in UTC. AUTOINCREMENT keeps the ID of a
-- deleted row from being used again.

CREATE TABLE videos (
    id       TEXT PRIMARY KEY CHECK (id <> ''),
    source   TEXT NOT NULL CHECK (source IN ('youtube', 'file')),
    title    TEXT NOT NULL,
    channel  TEXT NOT NULL,
    duration REAL NOT NULL CHECK (duration >= 0)
) STRICT;

CREATE TABLE transcripts (
    video_id TEXT PRIMARY KEY REFERENCES videos (id),
    language TEXT NOT NULL,
    source   TEXT NOT NULL CHECK (source IN ('human subtitles', 'auto captions', 'whisper')),
    segments TEXT NOT NULL -- JSON
) STRICT;

CREATE TABLE notes (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    video_id      TEXT    NOT NULL REFERENCES videos (id),
    language      TEXT    NOT NULL,
    detail        TEXT    NOT NULL CHECK (detail IN ('short', 'normal', 'detailed')),
    model         TEXT    NOT NULL,
    markdown      TEXT    NOT NULL,
    path          TEXT    NOT NULL, -- not unique: the name of a removed file is used again
    input_tokens  INTEGER NOT NULL CHECK (input_tokens >= 0),
    output_tokens INTEGER NOT NULL CHECK (output_tokens >= 0),
    cost_usd      REAL    NOT NULL CHECK (cost_usd >= 0),
    created_at    INTEGER NOT NULL
) STRICT;

CREATE INDEX notes_video ON notes (video_id);
CREATE INDEX notes_newest ON notes (created_at DESC, id DESC);

-- Names of the .md files that are or were in notes. A row outlives its note,
-- so that the import does not bring a deleted note back.
CREATE TABLE note_files (
    name TEXT PRIMARY KEY -- lower case, without the folder
) STRICT;

CREATE TABLE jobs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    video_id    TEXT    NOT NULL CHECK (video_id <> ''), -- the video may not be saved yet
    source      TEXT    NOT NULL CHECK (source IN ('youtube', 'file')),
    input       TEXT    NOT NULL,
    upload_path TEXT    NOT NULL,
    language    TEXT    NOT NULL,
    detail      TEXT    NOT NULL CHECK (detail IN ('short', 'normal', 'detailed')),
    status      TEXT    NOT NULL DEFAULT 'queued'
                CHECK (status IN ('queued', 'running', 'done', 'failed', 'cancelled', 'interrupted')),
    stage       TEXT    NOT NULL DEFAULT ''
                CHECK (stage IN ('', 'waiting', 'metadata', 'subtitles', 'audio', 'loading_model', 'transcribing', 'writing')),
    percent     INTEGER CHECK (percent BETWEEN 0 AND 100),
    error       TEXT    NOT NULL DEFAULT '',
    note_id     INTEGER REFERENCES notes (id) ON DELETE SET NULL,
    queue_pos   INTEGER NOT NULL, -- a retry gets a new one
    created_at  INTEGER NOT NULL,
    started_at  INTEGER,
    finished_at INTEGER,
    CHECK (status = 'running' OR (stage = '' AND percent IS NULL))
) STRICT;

CREATE UNIQUE INDEX jobs_active ON jobs (video_id, language, detail) WHERE status IN ('queued', 'running');
CREATE INDEX jobs_status ON jobs (status, queue_pos);
CREATE INDEX jobs_queue_pos ON jobs (queue_pos);
CREATE INDEX jobs_note ON jobs (note_id);

CREATE TABLE usage (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    time          INTEGER NOT NULL,
    label         TEXT    NOT NULL,
    model         TEXT    NOT NULL,
    input_tokens  INTEGER NOT NULL CHECK (input_tokens >= 0),
    output_tokens INTEGER NOT NULL CHECK (output_tokens >= 0),
    cost_usd      REAL    NOT NULL CHECK (cost_usd >= 0), -- the highest possible cost until settled
    error         TEXT    NOT NULL,
    settled       INTEGER NOT NULL CHECK (settled IN (0, 1)),
    import_key    TEXT    UNIQUE -- only for lines of usage.jsonl
) STRICT;

CREATE INDEX usage_time ON usage (time);
