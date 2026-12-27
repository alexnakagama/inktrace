-- Columns follow docs/decisions/0003-budgeted-curated-memory.md. Every
-- statement must be safe to run on each open.

CREATE TABLE IF NOT EXISTS projects (
    id INTEGER PRIMARY KEY AUTOINCREMENT
);

-- Paths, git common directories and origin URLs that identify a project.
CREATE TABLE IF NOT EXISTS project_aliases (
    kind       TEXT NOT NULL,
    value      TEXT NOT NULL,
    project_id INTEGER NOT NULL REFERENCES projects (id),
    PRIMARY KEY (kind, value)
);

CREATE TABLE IF NOT EXISTS memories (
    -- AUTOINCREMENT so a deleted id is never reused for another memory.
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    uid           TEXT NOT NULL UNIQUE,
    scope         TEXT NOT NULL CHECK (scope IN ('global', 'project')),
    project_id    INTEGER REFERENCES projects (id),
    kind          TEXT NOT NULL CHECK (kind IN ('decision', 'fact', 'preference', 'gotcha')),
    content       TEXT NOT NULL,
    agent         TEXT NOT NULL DEFAULT '',
    session       TEXT NOT NULL DEFAULT '',
    "commit"      TEXT NOT NULL DEFAULT '',
    files         TEXT NOT NULL DEFAULT '[]',
    created_at    INTEGER NOT NULL,
    -- No foreign key: deleting the replacement must not revive this entry.
    superseded_by INTEGER,
    -- Unix seconds. NULL while current, or if an older binary superseded it.
    superseded_at INTEGER,
    -- SHA-256 of each entry of files, in the same order. files stays a list of
    -- paths, which older binaries read.
    file_hashes   TEXT NOT NULL DEFAULT '[]',
    CHECK ((scope = 'project') = (project_id IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS memories_project ON memories (project_id);

-- The size of each digest and agent recall, and the outcome of each agent
-- save. No text, project or agent.
CREATE TABLE IF NOT EXISTS usage (
    id    INTEGER PRIMARY KEY,
    -- Unix seconds.
    at    INTEGER NOT NULL,
    path  TEXT NOT NULL,
    chars INTEGER NOT NULL,
    cut   INTEGER NOT NULL
);

CREATE VIRTUAL TABLE IF NOT EXISTS memories_fts USING fts5 (
    content, content = 'memories', content_rowid = 'id',
    -- Matches English word forms. Stored in the table definition.
    tokenize = 'porter unicode61'
);

CREATE TRIGGER IF NOT EXISTS memories_fts_insert AFTER INSERT ON memories BEGIN
    INSERT INTO memories_fts (rowid, content) VALUES (new.id, new.content);
END;

CREATE TRIGGER IF NOT EXISTS memories_fts_delete AFTER DELETE ON memories BEGIN
    INSERT INTO memories_fts (memories_fts, rowid, content) VALUES ('delete', old.id, old.content);
END;

CREATE TRIGGER IF NOT EXISTS memories_fts_update AFTER UPDATE OF content ON memories BEGIN
    INSERT INTO memories_fts (memories_fts, rowid, content) VALUES ('delete', old.id, old.content);
    INSERT INTO memories_fts (rowid, content) VALUES (new.id, new.content);
END;
