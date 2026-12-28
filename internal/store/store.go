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
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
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

// similarWordChars is the shortest word Similar looks for.
const similarWordChars = 4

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
			// Overwrite deleted content, so that forgetting erases it.
			"secure_delete(1)",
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
		if err == nil {
			err = stemIndex(ctx, db)
		}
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
	if err := addSupersededAt(ctx, tx); err != nil {
		return err
	}
	if err := addFileHashes(ctx, tx); err != nil {
		return err
	}
	// Not in schema.sql, which runs before an old database has the column.
	if _, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS memories_superseded ON memories (superseded_at)
		WHERE superseded_by IS NOT NULL`); err != nil {
		return err
	}
	return tx.Commit()
}

// stemIndex rebuilds a search index created without stemming. It has its own
// transaction because SQLITE_FULL ends the whole one, which must not undo
// migrate. A database too full for the rebuild keeps its old index, which still
// works.
func stemIndex(ctx context.Context, db *sql.DB) error {
	// Checked first without a transaction, which would take the write lock on
	// every open.
	if done, err := stemmed(ctx, db); err != nil || done {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Another process may have rebuilt it while this one waited for the lock.
	if done, err := stemmed(ctx, tx); err != nil || done {
		return err
	}
	var pages, free, limit int
	for pragma, dest := range map[string]*int{
		"page_count": &pages, "freelist_count": &free, "max_page_count": &limit,
	} {
		if err := tx.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(dest); err != nil {
			return err
		}
	}
	// A rebuild that runs out of room takes seconds, on every open.
	if limit-pages+free < limit/4 {
		return nil
	}
	// The schema creates the dropped table again, and nothing else.
	for _, statement := range []string{
		`DROP TABLE memories_fts`,
		schema,
		`INSERT INTO memories_fts (memories_fts) VALUES ('rebuild')`,
	} {
		if _, err = tx.ExecContext(ctx, statement); err != nil {
			break
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if isCode(err, sqlite3.SQLITE_FULL) {
		return nil
	}
	return err
}

// stemmed reports whether the search index matches English word forms.
func stemmed(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) (bool, error) {
	var definition string
	err := q.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE name = 'memories_fts'`).Scan(&definition)
	return strings.Contains(definition, "porter"), err
}

// hasColumn reports whether the memories table has the column.
func hasColumn(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM pragma_table_info('memories') WHERE name = ?`, name).Scan(&n)
	return n > 0, err
}

// addFileHashes adds the column to a database created without it.
func addFileHashes(ctx context.Context, tx *sql.Tx) error {
	found, err := hasColumn(ctx, tx, "file_hashes")
	if err != nil || found {
		return err
	}
	_, err = tx.ExecContext(ctx, `ALTER TABLE memories ADD COLUMN file_hashes TEXT NOT NULL DEFAULT '[]'`)
	return err
}

// addSupersededAt adds the column to a database created without it. Entries
// already superseded get the current time, as the real one is unknown.
func addSupersededAt(ctx context.Context, tx *sql.Tx) error {
	found, err := hasColumn(ctx, tx, "superseded_at")
	if err != nil || found {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE memories ADD COLUMN superseded_at INTEGER`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE memories SET superseded_at = unixepoch() WHERE superseded_by IS NOT NULL`)
	return err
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

// execer is what *sql.DB and *sql.Tx share for writing.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Add saves m and returns its new id.
func (d *DB) Add(ctx context.Context, m memory.Memory) (int64, error) {
	id, err := insert(ctx, d.db, m)
	if err != nil {
		return 0, fmt.Errorf("add memory: %w", fullError(err))
	}
	return id, nil
}

// Replace saves m and marks the entry oldID as superseded by it. It saves
// nothing and returns memory.ErrNotFound unless oldID is a current memory that m
// may supersede: one of m's project, or a global one if m is global.
func (d *DB) Replace(ctx context.Context, m memory.Memory, oldID int64) (int64, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("replace memory: %w", err)
	}
	defer tx.Rollback()
	id, err := insert(ctx, tx, m)
	if err != nil {
		return 0, fmt.Errorf("replace memory: %w", fullError(err))
	}
	if err := supersede(ctx, tx, m.ProjectID, oldID, id); err != nil {
		return 0, fmt.Errorf("replace memory: %w", fullError(err))
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("replace memory: %w", fullError(err))
	}
	return id, nil
}

// Supersede marks the entry oldID as superseded by newID. It returns
// memory.ErrNotFound unless oldID is a current memory of the project, or a
// global one and newID is global too.
func (d *DB) Supersede(ctx context.Context, projectID, oldID, newID int64) error {
	if err := supersede(ctx, d.db, projectID, oldID, newID); err != nil {
		return fmt.Errorf("supersede memory: %w", fullError(err))
	}
	return nil
}

func insert(ctx context.Context, e execer, m memory.Memory) (int64, error) {
	paths, hashes, err := encodeFiles(m.Files)
	if err != nil {
		return 0, err
	}
	// A global memory belongs to no project: NULL.
	project := sql.NullInt64{Int64: m.ProjectID, Valid: m.Scope != memory.ScopeGlobal}
	res, err := e.ExecContext(ctx, `
		INSERT INTO memories
			(uid, scope, project_id, kind, content, agent, session, "commit", files, file_hashes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.UID, m.Scope, project, m.Kind, m.Content, m.Agent, m.Session, m.Commit,
		paths, hashes, m.CreatedAt.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// encodeFiles returns the values of the files and file_hashes columns.
func encodeFiles(files []memory.File) (paths, hashes string, err error) {
	p, h := make([]string, len(files)), make([]string, len(files))
	for i, f := range files {
		p[i], h[i] = f.Path, f.Hash
	}
	encodedPaths, err := json.Marshal(p)
	if err != nil {
		return "", "", err
	}
	encodedHashes, err := json.Marshal(h)
	if err != nil {
		return "", "", err
	}
	return string(encodedPaths), string(encodedHashes), nil
}

func decodeFiles(paths, hashes string) ([]memory.File, error) {
	var p, h []string
	if err := json.Unmarshal([]byte(paths), &p); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(hashes), &h); err != nil {
		return nil, err
	}
	var files []memory.File
	for i, path := range p {
		f := memory.File{Path: path}
		if i < len(h) {
			f.Hash = h[i]
		}
		files = append(files, f)
	}
	return files, nil
}

// SetFiles replaces the files of the entry id. It reports false if the project
// has no current memory with that id; a global one belongs to no project.
func (d *DB) SetFiles(ctx context.Context, projectID, id int64, files []memory.File) (bool, error) {
	paths, hashes, err := encodeFiles(files)
	if err != nil {
		return false, fmt.Errorf("set files: %w", err)
	}
	res, err := d.db.ExecContext(ctx, `
		UPDATE memories SET files = ?, file_hashes = ?
		WHERE id = ? AND project_id = ? AND superseded_by IS NULL`,
		paths, hashes, id, projectID)
	if err != nil {
		return false, fmt.Errorf("set files: %w", fullError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set files: %w", err)
	}
	return n > 0, nil
}

func supersede(ctx context.Context, e execer, projectID, oldID, newID int64) error {
	// An entry never supersedes itself, which would only hide it. That can
	// happen in Replace when oldID did not exist before the insert.
	res, err := e.ExecContext(ctx, `
		UPDATE memories SET superseded_by = ?, superseded_at = unixepoch()
		WHERE id = ? AND id <> ? AND superseded_by IS NULL
			AND (project_id = ? OR (project_id IS NULL
				AND EXISTS (SELECT 1 FROM memories WHERE id = ? AND project_id IS NULL)))`,
		newID, oldID, newID, projectID, newID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return memory.ErrNotFound
	}
	return nil
}

func fullError(err error) error {
	if isCode(err, sqlite3.SQLITE_FULL) {
		return fmt.Errorf("database is full (cap %d MB) or the disk is; `inktrace prune` erases superseded entries: %w", maxBytes>>20, err)
	}
	return err
}

// FindSame returns the id of a current memory of the project, or a global one,
// with this kind and content, or 0 if there is none. A global one comes first.
func (d *DB) FindSame(ctx context.Context, projectID int64, kind, content string) (int64, error) {
	var id int64
	err := d.db.QueryRowContext(ctx, `
		SELECT id FROM memories
		WHERE (project_id = ? OR project_id IS NULL)
			AND kind = ? AND content = ? AND superseded_by IS NULL
		ORDER BY project_id IS NULL DESC, id DESC
		LIMIT 1`, projectID, kind, content).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find memory: %w", err)
	}
	return id, nil
}

// Delete erases one memory of the project or a global one, returning
// memory.ErrNotFound if neither has that id.
func (d *DB) Delete(ctx context.Context, projectID, id int64) error {
	n, err := d.erase(ctx, `DELETE FROM memories WHERE id = ? AND (project_id = ? OR project_id IS NULL)`, id, projectID)
	if err != nil {
		return fmt.Errorf("delete memory: %w", err)
	}
	if n == 0 {
		return memory.ErrNotFound
	}
	return nil
}

// Purge erases the superseded entries of every project, and the global ones,
// that were superseded before the given time, and returns how many. A zero time
// means any age, including entries with no date. With dryRun it only counts them.
func (d *DB) Purge(ctx context.Context, before time.Time, dryRun bool) (int, error) {
	where := "superseded_by IS NOT NULL"
	var args []any
	if !before.IsZero() {
		where += " AND superseded_at < ?"
		args = append(args, before.Unix())
	}
	// Counted first, so that nothing is written when there is nothing to erase.
	var n int
	err := d.db.QueryRowContext(ctx, `SELECT count(*) FROM memories WHERE `+where, args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("purge memories: %w", err)
	}
	if n == 0 || dryRun {
		return n, nil
	}
	if n, err = d.erase(ctx, `DELETE FROM memories WHERE `+where, args...); err != nil {
		return 0, fmt.Errorf("purge memories: %w", fullError(err))
	}
	return n, nil
}

// erase runs a DELETE on memories so that no text is left in the files, and
// returns how many entries it erased.
func (d *DB) erase(ctx context.Context, query string, args ...any) (int, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := secureDelete(ctx, tx); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	d.truncateWAL(ctx)
	return int(n), nil
}

// secureDelete makes the deletes that follow remove words from the search index.
func secureDelete(ctx context.Context, e execer) error {
	// Without this, FTS5 keeps the words of a deleted entry in its index.
	_, err := e.ExecContext(ctx,
		`INSERT INTO memories_fts (memories_fts, rank) VALUES ('secure-delete', 1)`)
	return err
}

// truncateWAL drops the old pages the WAL still holds after a delete.
func (d *DB) truncateWAL(ctx context.Context) {
	// The delete is already committed, so a checkpoint blocked by another
	// process is not an error: a later one will clear them.
	_, _ = d.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
}

// Get returns one current memory of the project or a global one, returning
// memory.ErrNotFound if neither has that id.
func (d *DB) Get(ctx context.Context, projectID, id int64) (memory.Memory, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT `+memoryColumns+`
		FROM memories m
		WHERE m.id = ? AND (m.project_id = ? OR m.project_id IS NULL) AND m.superseded_by IS NULL`,
		id, projectID)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("get memory: %w", err)
	}
	found, err := scanMemories(rows)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("get memory: %w", err)
	}
	if len(found) == 0 {
		return memory.Memory{}, memory.ErrNotFound
	}
	return found[0], nil
}

// Search returns up to limit current memories of one project, global ones
// included, that contain every word of query, best matches first.
func (d *DB) Search(ctx context.Context, projectID int64, query string, limit int) ([]memory.Memory, error) {
	found, err := d.match(ctx, projectID, strings.Join(quotedWords(query, 1), " "), limit)
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}
	return found, nil
}

// SearchAny is Search for entries that contain any word of query of two or more
// characters.
func (d *DB) SearchAny(ctx context.Context, projectID int64, query string, limit int) ([]memory.Memory, error) {
	found, err := d.match(ctx, projectID, anyWord(query), limit)
	if err != nil {
		return nil, fmt.Errorf("search any word: %w", err)
	}
	return found, nil
}

func anyWord(query string) string {
	return strings.Join(quotedWords(query, 2), " OR ")
}

// Similar returns up to limit current memories of one project, global ones
// included, that share any word with content, best matches first. Short words are ignored: they are too
// common to tell entries apart.
func (d *DB) Similar(ctx context.Context, projectID int64, content string, limit int) ([]memory.Memory, error) {
	found, err := d.match(ctx, projectID, strings.Join(quotedWords(content, similarWordChars), " OR "), limit)
	if err != nil {
		return nil, fmt.Errorf("similar memories: %w", err)
	}
	return found, nil
}

func (d *DB) match(ctx context.Context, projectID int64, expression string, limit int) ([]memory.Memory, error) {
	if expression == "" || limit <= 0 {
		return nil, nil
	}
	rows, err := d.db.QueryContext(ctx, `
		SELECT `+memoryColumns+`
		FROM memories_fts
		JOIN memories m ON m.id = memories_fts.rowid
		WHERE memories_fts MATCH ? AND (m.project_id = ? OR m.project_id IS NULL)
			AND m.superseded_by IS NULL
		ORDER BY memories_fts.rank, m.id DESC
		LIMIT ?`, expression, projectID, limit)
	if err != nil {
		return nil, err
	}
	return scanMemories(rows)
}

// Recent returns up to limit current memories of one project, global ones
// included, newest first. Empty kinds means every kind.
func (d *DB) Recent(ctx context.Context, projectID int64, kinds []string, limit int) ([]memory.Memory, error) {
	if limit <= 0 {
		return nil, nil
	}
	filter := ""
	args := []any{projectID}
	if len(kinds) > 0 {
		filter = "AND m.kind IN (?" + strings.Repeat(", ?", len(kinds)-1) + ")"
		for _, k := range kinds {
			args = append(args, k)
		}
	}
	rows, err := d.db.QueryContext(ctx, `
		SELECT `+memoryColumns+`
		FROM memories m
		WHERE (m.project_id = ? OR m.project_id IS NULL) AND m.superseded_by IS NULL `+filter+`
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("recent memories: %w", err)
	}
	found, err := scanMemories(rows)
	if err != nil {
		return nil, fmt.Errorf("recent memories: %w", err)
	}
	return found, nil
}

// SearchAll is Search across every project, naming the project of each entry.
func (d *DB) SearchAll(ctx context.Context, query string, limit int) ([]memory.Memory, error) {
	found, err := d.matchAll(ctx, strings.Join(quotedWords(query, 1), " "), limit)
	if err != nil {
		return nil, fmt.Errorf("search all memories: %w", err)
	}
	return found, nil
}

// SearchAllAny is SearchAny across every project, naming the project of each
// entry.
func (d *DB) SearchAllAny(ctx context.Context, query string, limit int) ([]memory.Memory, error) {
	found, err := d.matchAll(ctx, anyWord(query), limit)
	if err != nil {
		return nil, fmt.Errorf("search any word in all memories: %w", err)
	}
	return found, nil
}

func (d *DB) matchAll(ctx context.Context, expression string, limit int) ([]memory.Memory, error) {
	if expression == "" || limit <= 0 {
		return nil, nil
	}
	return d.queryAny(ctx, `
		FROM memories_fts
		JOIN memories m ON m.id = memories_fts.rowid
		WHERE memories_fts MATCH ? AND m.superseded_by IS NULL
		ORDER BY memories_fts.rank, m.id DESC
		LIMIT ?`, expression, limit)
}

// GetAny is Get across every project, returning memory.ErrNotFound if no current
// memory has that id.
func (d *DB) GetAny(ctx context.Context, id int64) (memory.Memory, error) {
	found, err := d.queryAny(ctx, `
		FROM memories m
		WHERE m.id = ? AND m.superseded_by IS NULL`, id)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("get memory: %w", err)
	}
	if len(found) == 0 {
		return memory.Memory{}, memory.ErrNotFound
	}
	return found[0], nil
}

// Projects counts the current memories of every project that has any, newest
// save first, and then the global ones.
func (d *DB) Projects(ctx context.Context) ([]memory.ProjectCount, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT `+projectNameColumn+`, COUNT(*), MAX(m.created_at)
		FROM memories m
		WHERE m.superseded_by IS NULL
		GROUP BY m.project_id
		ORDER BY m.project_id IS NULL, MAX(m.created_at) DESC, m.project_id DESC`,
		project.KindPath, project.KindGitDir)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	var found []memory.ProjectCount
	for rows.Next() {
		var p memory.ProjectCount
		var latest int64
		if err := rows.Scan(&p.Name, &p.Count, &latest); err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		p.Latest = time.Unix(latest, 0).UTC()
		found = append(found, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return found, nil
}

// projectNameColumn names the project of a table named m: its latest path, else
// its git directory, else its origin, else its id, and "" for a global entry.
// Its two parameters are project.KindPath and project.KindGitDir.
const projectNameColumn = `CASE WHEN m.project_id IS NULL THEN '' ELSE COALESCE((
	SELECT a.value FROM project_aliases a
	WHERE a.project_id = m.project_id
	ORDER BY CASE a.kind WHEN ? THEN 0 WHEN ? THEN 1 ELSE 2 END, a.rowid DESC
	LIMIT 1), 'project ' || m.project_id) END`

// queryAny selects from a table named m, not limited to a project, and sets
// Project on each entry, named as by projectNameColumn.
func (d *DB) queryAny(ctx context.Context, from string, args ...any) ([]memory.Memory, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT `+memoryColumns+`, `+projectNameColumn+`
		`+from, append([]any{project.KindPath, project.KindGitDir}, args...)...)
	if err != nil {
		return nil, err
	}
	return scanMemories(rows, func(m *memory.Memory) any { return &m.Project })
}

// memoryColumns are the columns scanMemories reads, from a table named m.
const memoryColumns = `m.id, m.uid, m.scope, COALESCE(m.project_id, 0), m.kind, m.content,
	m.agent, m.session, m."commit", m.files, m.file_hashes, m.created_at`

// scanMemories reads every row and closes rows. Each extra names the field that
// receives one more column, after memoryColumns.
func scanMemories(rows *sql.Rows, extra ...func(*memory.Memory) any) ([]memory.Memory, error) {
	defer rows.Close()

	var found []memory.Memory
	for rows.Next() {
		var m memory.Memory
		var files, hashes string
		var created int64
		dest := []any{&m.ID, &m.UID, &m.Scope, &m.ProjectID, &m.Kind, &m.Content,
			&m.Agent, &m.Session, &m.Commit, &files, &hashes, &created}
		for _, field := range extra {
			dest = append(dest, field(&m))
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		var err error
		if m.Files, err = decodeFiles(files, hashes); err != nil {
			return nil, fmt.Errorf("files of #%d: %w", m.ID, err)
		}
		m.CreatedAt = time.Unix(created, 0).UTC()
		found = append(found, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return found, nil
}

// quotedWords quotes every word so that none is read as FTS5 syntax. Words with
// fewer than minChars characters, or without a letter or digit, are dropped: the
// latter would match nothing.
func quotedWords(text string, minChars int) []string {
	words := strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == 0 })
	var quoted []string
	// A repeated word changes no result but makes the query much slower.
	seen := map[string]bool{}
	for _, w := range words {
		if seen[w] || utf8.RuneCountInString(w) < minChars ||
			strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) < 0 {
			continue
		}
		seen[w] = true
		quoted = append(quoted, `"`+strings.ReplaceAll(w, `"`, `""`)+`"`)
	}
	return quoted
}
