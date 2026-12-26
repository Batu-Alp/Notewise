-- The spoken version of a note. The MP3 is a file that can be made again from
-- the script, so only the script is kept here.
CREATE TABLE listening (
    note_id       INTEGER PRIMARY KEY REFERENCES notes (id) ON DELETE CASCADE,
    script        TEXT    NOT NULL CHECK (script <> ''),
    model         TEXT    NOT NULL,
    input_tokens  INTEGER NOT NULL CHECK (input_tokens >= 0),
    output_tokens INTEGER NOT NULL CHECK (output_tokens >= 0),
    cost_usd      REAL    NOT NULL CHECK (cost_usd >= 0),
    created_at    INTEGER NOT NULL
) STRICT;
