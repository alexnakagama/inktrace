// Package store keeps memories in a single SQLite file.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/alexnakagama/inktrace/internal/memory"
)

//go:embed schema.sql
var schema string

// Disk budget from docs/decisions/0003-budgeted-curated-memory.md.
const (
	pageSize     = 4096
	maxBytes     = 100 << 20
	maxWALBytes  = 4 << 20
	busyTimeout  = 5 * time.Second
	retryBackoff = 10 * time.Millisecond
)

// DB is a memory.Store backed by SQLite.
type DB struct {
	db *sql.DB
}

var _ memory.Store = (*DB)(nil)

// Open opens the database at path, creating it if needed. The file and any
// directory it creates are readable only by the current user.
func Open(ctx context.Context, path string) (*DB, error) {
	return open(ctx, path, maxBytes)
}

func open(ctx context.Context, path string, limit int) (*DB, error) {
	if path == "" {
		return nil, errors.New("open store: no database path")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	if err := createPrivate(path); err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	// The driver runs these pragmas on every new connection, which
	// max_page_count needs. busy_timeout comes first so the rest can wait.
	query := url.Values{
		"_txlock": {"immediate"},
		"_pragma": {
			fmt.Sprintf("busy_timeout(%d)", busyTimeout.Milliseconds()),
			fmt.Sprintf("page_size(%d)", pageSize),
			"journal_mode(WAL)",
			fmt.Sprintf("journal_size_limit(%d)", maxWALBytes),
			fmt.Sprintf("max_page_count(%d)", limit/pageSize),
			"foreign_keys(1)",
		},
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	db.SetMaxOpenConns(1)

	// Switching a new file to WAL can report "busy" without waiting when
	// several processes do it at once, so retry here.
	deadline := time.Now().Add(busyTimeout)
	for {
		err = migrate(ctx, db)
		if err == nil || !isCode(err, sqlite3.SQLITE_BUSY) || time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(retryBackoff):
			continue
		}
		break
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open store %s: %w", path, err)
	}
	return &DB{db: db}, nil
}

func createPrivate(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// SQLite gives the -wal and -shm files the same mode as this one.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	return tx.Commit()
}

func isCode(err error, code int) bool {
	var e *sqlite.Error
	// The low byte is the primary result code.
	return errors.As(err, &e) && e.Code()&0xff == code
}

// Close closes the database.
func (d *DB) Close() error {
	return d.db.Close()
}

// Add saves m and returns its new id.
func (d *DB) Add(ctx context.Context, m memory.Memory) (int64, error) {
	files := m.Files
	if files == nil {
		files = []string{}
	}
	encoded, err := json.Marshal(files)
	if err != nil {
		return 0, fmt.Errorf("add memory: %w", err)
	}
	res, err := d.db.ExecContext(ctx, `
		INSERT INTO memories
			(uid, scope, project_id, kind, content, agent, session, "commit", files, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.UID, m.Scope, m.ProjectID, m.Kind, m.Content, m.Agent, m.Session, m.Commit,
		string(encoded), m.CreatedAt.Unix())
	if isCode(err, sqlite3.SQLITE_FULL) {
		return 0, fmt.Errorf("add memory: database is full (cap %d MB) or the disk is: %w", maxBytes>>20, err)
	}
	if err != nil {
		return 0, fmt.Errorf("add memory: %w", err)
	}
	return res.LastInsertId()
}

// Search returns up to limit current memories of one project that contain
// every word of query, best matches first.
func (d *DB) Search(ctx context.Context, projectID int64, query string, limit int) ([]memory.Memory, error) {
	match := matchExpression(query)
	if match == "" || limit <= 0 {
		return nil, nil
	}
	rows, err := d.db.QueryContext(ctx, `
		SELECT m.id, m.uid, m.scope, m.project_id, m.kind, m.content,
		       m.agent, m.session, m."commit", m.files, m.created_at
		FROM memories_fts
		JOIN memories m ON m.id = memories_fts.rowid
		WHERE memories_fts MATCH ? AND m.project_id = ? AND m.superseded_by IS NULL
		ORDER BY memories_fts.rank, m.id DESC
		LIMIT ?`, match, projectID, limit)
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}
	defer rows.Close()

	var found []memory.Memory
	for rows.Next() {
		var m memory.Memory
		var files string
		var created int64
		if err := rows.Scan(&m.ID, &m.UID, &m.Scope, &m.ProjectID, &m.Kind, &m.Content,
			&m.Agent, &m.Session, &m.Commit, &files, &created); err != nil {
			return nil, fmt.Errorf("search memories: %w", err)
		}
		if err := json.Unmarshal([]byte(files), &m.Files); err != nil {
			return nil, fmt.Errorf("search memories: files of #%d: %w", m.ID, err)
		}
		m.CreatedAt = time.Unix(created, 0).UTC()
		found = append(found, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}
	return found, nil
}

// matchExpression quotes every word so that none is read as FTS5 syntax. Words
// without a letter or digit are dropped: they would match nothing.
func matchExpression(query string) string {
	words := strings.FieldsFunc(query, func(r rune) bool { return unicode.IsSpace(r) || r == 0 })
	var quoted []string
	for _, w := range words {
		if strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) < 0 {
			continue
		}
		quoted = append(quoted, `"`+strings.ReplaceAll(w, `"`, `""`)+`"`)
	}
	return strings.Join(quoted, " ")
}
