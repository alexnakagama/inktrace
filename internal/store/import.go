package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
)

// importEntry is one entry of the file and where it goes. projectID is 0 for a
// global one.
type importEntry struct {
	memory.ExportedMemory
	scope     string
	projectID int64
}

// Import merges e, which must come from memory.DecodeExport, into the database,
// all or nothing. It only adds entries and supersedes current ones: an entry
// with a known uid keeps its local text and project, and a current one with the
// kind and text of a current local one is not added. With dryRun nothing is
// saved, and the result is what would happen.
func (d *DB) Import(ctx context.Context, e memory.Export, dryRun bool) (memory.ImportResult, error) {
	result, err := d.importAll(ctx, e, dryRun)
	if err != nil {
		return memory.ImportResult{}, fmt.Errorf("import memories: %w", fullError(err))
	}
	return result, nil
}

func (d *DB) importAll(ctx context.Context, e memory.Export, dryRun bool) (memory.ImportResult, error) {
	var result memory.ImportResult
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	// Ids are never reused, so the entries that were here are those up to this.
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(id), 0) FROM memories`).Scan(&last); err != nil {
		return result, err
	}

	var entries []importEntry
	for _, m := range e.Global {
		entries = append(entries, importEntry{ExportedMemory: m, scope: memory.ScopeGlobal})
	}
	for _, p := range e.Projects {
		if len(p.Memories) == 0 {
			continue
		}
		id, unclear, err := importProject(ctx, tx, p)
		if err != nil {
			return result, err
		}
		if unclear {
			result.Skipped = append(result.Skipped,
				memory.SkippedProject{Name: exportedName(p), Memories: len(p.Memories)})
			continue
		}
		for _, m := range p.Memories {
			entries = append(entries, importEntry{ExportedMemory: m, scope: memory.ScopeProject, projectID: id})
		}
	}
	// New ids then follow the age of the entries.
	slices.SortStableFunc(entries, func(a, b importEntry) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })

	// An entry that the file supersedes must not stand for a current one, which
	// could end up superseded by itself.
	replaced := map[string]bool{}
	for _, m := range entries {
		if m.Superseded {
			replaced[m.UID] = true
		}
	}

	// The local id of each uid of the file.
	ids := map[string]int64{}
	for _, m := range entries {
		id, err := localID(ctx, tx, m, last, replaced)
		if err != nil {
			return result, err
		}
		if id != 0 {
			result.Known++
		} else {
			id, err = insert(ctx, tx, memory.Memory{
				UID: m.UID, Scope: m.scope, ProjectID: m.projectID, Kind: m.Kind, Content: m.Content,
				Agent: m.Agent, Session: m.Session, Commit: m.Commit, Files: m.Files,
				CreatedAt: time.Unix(m.CreatedAt, 0),
			})
			if err != nil {
				return result, err
			}
			result.Added++
		}
		ids[m.UID] = id
	}

	// Set once every uid has a local id.
	for _, m := range entries {
		if !m.Superseded {
			continue
		}
		id := ids[m.UID]
		// 0 if the replacement was erased.
		changed, err := importLink(ctx, tx, id, ids[m.SupersededBy], m.SupersededAt)
		if err != nil {
			return result, err
		}
		if changed && id <= last {
			result.Superseded++
		}
	}

	if dryRun {
		return result, nil
	}
	return result, tx.Commit()
}

// localID returns the id of the local entry that stands for m, or 0: the one
// with its uid, else, for a current m, a current one with its kind and text
// that was here before and that the file does not supersede.
func localID(ctx context.Context, tx *sql.Tx, m importEntry, last int64, replaced map[string]bool) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM memories WHERE uid = ?`, m.UID).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if m.Superseded {
		return 0, nil
	}
	project := sql.NullInt64{Int64: m.projectID, Valid: m.scope != memory.ScopeGlobal}
	uids, err := queryColumn[string](ctx, tx, `
		SELECT uid FROM memories
		WHERE project_id IS ? AND kind = ? AND content = ? AND superseded_by IS NULL AND id <= ?
		ORDER BY id DESC`, project, m.Kind, m.Content, last)
	if err != nil {
		return 0, err
	}
	for _, uid := range uids {
		if !replaced[uid] {
			err := tx.QueryRowContext(ctx, `SELECT id FROM memories WHERE uid = ?`, uid).Scan(&id)
			return id, err
		}
	}
	return 0, nil
}

// importLink marks the current entry id as superseded by the entry by, or by an
// erased one if by is 0, and reports whether it did. It does nothing if the
// entry is superseded already, if by is in another project, or if the link
// would form a cycle, which would hide every entry in it.
func importLink(ctx context.Context, tx *sql.Tx, id, by, at int64) (bool, error) {
	if by != 0 {
		var allowed bool
		// UNION drops repeated rows, so this ends even on a cycle.
		err := tx.QueryRowContext(ctx, `
			WITH RECURSIVE chain (id) AS (
				VALUES (?2)
				UNION
				SELECT m.superseded_by FROM memories m JOIN chain c ON m.id = c.id
				WHERE m.superseded_by IS NOT NULL
			)
			SELECT NOT EXISTS (SELECT 1 FROM chain WHERE id = ?1)
				AND EXISTS (SELECT 1 FROM memories old JOIN memories new ON new.id = ?2
					WHERE old.id = ?1 AND (new.project_id IS NULL OR new.project_id IS old.project_id))`,
			id, by).Scan(&allowed)
		if err != nil || !allowed {
			return false, err
		}
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE memories SET superseded_by = ?, superseded_at = NULLIF(?, 0)
		WHERE id = ? AND superseded_by IS NULL`, by, at, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// exportedName names a project of the file for the user.
func exportedName(p memory.ExportedProject) string {
	for _, kind := range []string{project.KindPath, project.KindGitDir, project.KindOrigin} {
		for _, a := range p.Aliases {
			if a.Kind == kind {
				return a.Value
			}
		}
	}
	return ""
}

// importProject returns the id of the local project that the memories of p
// belong to, creating one if none matches. It matches by the uid of a memory,
// else by a portable origin, else, only without one, by path or git directory.
// unclear means that no project can be chosen safely. A matched project gets no
// new aliases.
func importProject(ctx context.Context, tx *sql.Tx, p memory.ExportedProject) (id int64, unclear bool, err error) {
	var holding []int64
	for _, m := range p.Memories {
		ids, err := queryColumn[int64](ctx, tx,
			`SELECT project_id FROM memories WHERE uid = ? AND project_id IS NOT NULL`, m.UID)
		if err != nil {
			return 0, false, err
		}
		holding = append(holding, ids...)
	}
	if id, unclear = onlyProject(holding); id != 0 || unclear {
		return id, unclear, nil
	}

	var origins, local []project.Alias
	for _, a := range p.Aliases {
		switch {
		case a.Kind != project.KindOrigin:
			local = append(local, a)
		case portable(a.Value):
			origins = append(origins, a)
		}
	}
	// A portable origin alone names the project: paths belong to one machine.
	aliases := local
	if len(origins) > 0 {
		aliases = origins
	}
	if len(aliases) == 0 {
		return 0, true, nil
	}

	var known []int64
	for _, a := range aliases {
		ids, err := queryColumn[int64](ctx, tx,
			`SELECT project_id FROM project_aliases WHERE kind = ? AND value = ?`, a.Kind, a.Value)
		if err != nil {
			return 0, false, err
		}
		known = append(known, ids...)
	}
	id, unclear = onlyProject(known)
	if unclear {
		return 0, true, nil
	}
	if id != 0 {
		if len(origins) == 0 {
			recorded, err := queryColumn[string](ctx, tx,
				`SELECT value FROM project_aliases WHERE project_id = ? AND kind = ?`, id, project.KindOrigin)
			if err != nil {
				return 0, false, err
			}
			// That repository is not the one of p, which has no such origin.
			if slices.ContainsFunc(recorded, portable) {
				return 0, true, nil
			}
		}
		return id, false, nil
	}

	res, err := tx.ExecContext(ctx, `INSERT INTO projects DEFAULT VALUES`)
	if err != nil {
		return 0, false, err
	}
	if id, err = res.LastInsertId(); err != nil {
		return 0, false, err
	}
	for _, a := range aliases {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO project_aliases (kind, value, project_id) VALUES (?, ?, ?)`,
			a.Kind, a.Value, id); err != nil {
			return 0, false, err
		}
	}
	return id, false, nil
}

// portable reports whether an origin means the same on every machine.
func portable(origin string) bool {
	return !filepath.IsAbs(origin)
}

// onlyProject returns the one id in ids, or 0 if there is none. unclear means
// there are several.
func onlyProject(ids []int64) (id int64, unclear bool) {
	for _, found := range ids {
		if id != 0 && found != id {
			return 0, true
		}
		id = found
	}
	return id, false
}
