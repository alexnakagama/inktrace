package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/alexnakagama/inktrace/internal/project"
)

// ResolveProject returns the id of the project known by any of aliases,
// creating it if none is known, and records the new aliases. It fails when the
// aliases belong to different projects, or when the project has another origin.
func (d *DB) ResolveProject(ctx context.Context, aliases []project.Alias) (int64, error) {
	id, err := d.resolveProject(ctx, aliases)
	if err != nil {
		return 0, fmt.Errorf("resolve project: %w", err)
	}
	return id, nil
}

// FindProject returns the id of the project known by any of aliases, or 0 if
// none is known. It writes nothing, and fails in the same cases as
// ResolveProject.
func (d *DB) FindProject(ctx context.Context, aliases []project.Alias) (int64, error) {
	if len(aliases) == 0 {
		return 0, errors.New("find project: no aliases given")
	}
	id, _, err := lookupProject(ctx, d.db, aliases)
	if err != nil {
		return 0, fmt.Errorf("find project: %w", err)
	}
	return id, nil
}

func (d *DB) resolveProject(ctx context.Context, aliases []project.Alias) (int64, error) {
	if len(aliases) == 0 {
		return 0, errors.New("no aliases given")
	}
	// Transactions are immediate, so two processes cannot both create it.
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	id, unknown, err := lookupProject(ctx, tx, aliases)
	if err != nil {
		return 0, err
	}
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO projects DEFAULT VALUES`)
		if err != nil {
			return 0, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	}

	for _, a := range unknown {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO project_aliases (kind, value, project_id) VALUES (?, ?, ?)`,
			a.Kind, a.Value, id); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// LinkProject gives the project once found at oldPath, which must be absolute and
// clean, to the folder known by aliases. A project that folder already has is
// replaced if it has no memories; with merge they are moved and counted, without
// it the call fails. Projects with different origins are never linked.
func (d *DB) LinkProject(ctx context.Context, oldPath string, aliases []project.Alias, merge bool) (int, error) {
	moved, err := d.linkProject(ctx, oldPath, aliases, merge)
	if err != nil {
		return 0, fmt.Errorf("link project: %w", err)
	}
	return moved, nil
}

func (d *DB) linkProject(ctx context.Context, oldPath string, aliases []project.Alias, merge bool) (int, error) {
	if len(aliases) == 0 {
		return 0, errors.New("no aliases given")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	found, err := queryColumn[int64](ctx, tx,
		`SELECT DISTINCT project_id FROM project_aliases
		WHERE (kind = ? AND value = ?) OR (kind = ? AND value IN (?, ?))`,
		project.KindPath, oldPath, project.KindGitDir, oldPath, filepath.Join(oldPath, ".git"))
	if err != nil {
		return 0, err
	}
	if len(found) == 0 {
		return 0, fmt.Errorf("no project known at %q", oldPath)
	}
	if len(found) > 1 {
		return 0, fmt.Errorf("more than one project known at %q", oldPath)
	}
	old := found[0]

	// The projects the folder has now. lookupProject would fail on them.
	var others []int64
	var origins []string
	for _, a := range aliases {
		if a.Kind == project.KindOrigin {
			origins = append(origins, a.Value)
		}
		ids, err := queryColumn[int64](ctx, tx,
			`SELECT project_id FROM project_aliases WHERE kind = ? AND value = ?`, a.Kind, a.Value)
		if err != nil {
			return 0, err
		}
		for _, id := range ids {
			if id != old && !slices.Contains(others, id) {
				others = append(others, id)
			}
		}
	}

	for _, id := range append([]int64{old}, others...) {
		recorded, err := queryColumn[string](ctx, tx,
			`SELECT value FROM project_aliases WHERE project_id = ? AND kind = ?`, id, project.KindOrigin)
		if err != nil {
			return 0, err
		}
		origins = append(origins, recorded...)
	}
	slices.Sort(origins)
	if origins = slices.Compact(origins); len(origins) > 1 {
		return 0, fmt.Errorf("different origins %q and %q: not the same repository", origins[0], origins[1])
	}

	moved := 0
	for _, id := range others {
		res, err := tx.ExecContext(ctx, `UPDATE memories SET project_id = ? WHERE project_id = ?`, old, id)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		moved += int(n)
	}
	// Returning here rolls the move back.
	if moved > 0 && !merge {
		return 0, fmt.Errorf("this folder already has its own memories (%d); use --merge to move them to the project of %q",
			moved, oldPath)
	}

	for _, id := range others {
		if _, err := tx.ExecContext(ctx,
			`UPDATE project_aliases SET project_id = ? WHERE project_id = ?`, old, id); err != nil {
			return 0, err
		}
	}
	// A different repository created at the old path must not see these memories.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM project_aliases WHERE project_id = ?1 AND kind IN (?2, ?3)
		AND (value = ?4 OR substr(value, 1, length(?5)) = ?5)`,
		old, project.KindPath, project.KindGitDir, oldPath, oldPath+string(filepath.Separator)); err != nil {
		return 0, err
	}
	for _, a := range aliases {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO project_aliases (kind, value, project_id) VALUES (?, ?, ?)`,
			a.Kind, a.Value, old); err != nil {
			return 0, err
		}
	}
	for _, id := range others {
		if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id); err != nil {
			return 0, err
		}
	}
	return moved, tx.Commit()
}

// ForgottenProject is what ForgetProject erased, or would erase.
type ForgottenProject struct {
	// Current and superseded entries.
	Memories, Superseded int
	Aliases              []project.Alias
}

// ForgetProject erases one project with its aliases and memories, leaving the
// global ones. The project is the one with an alias equal to name, or with the
// folder path, which must be absolute and clean, or empty. A project without
// aliases is named "project N". It fails unless exactly one project matches. With
// dryRun it erases nothing.
func (d *DB) ForgetProject(ctx context.Context, name, path string, dryRun bool) (ForgottenProject, error) {
	forgotten, err := d.forgetProject(ctx, name, path, dryRun)
	if err != nil {
		return ForgottenProject{}, fmt.Errorf("forget project: %w", fullError(err))
	}
	return forgotten, nil
}

func (d *DB) forgetProject(ctx context.Context, name, path string, dryRun bool) (ForgottenProject, error) {
	var f ForgottenProject
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return f, err
	}
	defer tx.Rollback()

	id, err := namedProject(ctx, tx, name, path)
	if err != nil {
		return f, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE superseded_by IS NULL),
			count(*) FILTER (WHERE superseded_by IS NOT NULL)
		FROM memories WHERE project_id = ?`, id).Scan(&f.Memories, &f.Superseded)
	if err != nil {
		return f, err
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT kind, value FROM project_aliases WHERE project_id = ? ORDER BY kind, value`, id)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	for rows.Next() {
		var a project.Alias
		if err := rows.Scan(&a.Kind, &a.Value); err != nil {
			return f, err
		}
		f.Aliases = append(f.Aliases, a)
	}
	if err := rows.Err(); err != nil {
		return f, err
	}
	if dryRun {
		return f, nil
	}

	// Also without memories: the aliases hold paths and URLs.
	if err := secureDelete(ctx, tx); err != nil {
		return f, err
	}
	for _, query := range []string{
		`DELETE FROM memories WHERE project_id = ?`,
		`DELETE FROM project_aliases WHERE project_id = ?`,
		`DELETE FROM projects WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return f, err
		}
	}
	if err := tx.Commit(); err != nil {
		return f, err
	}
	d.truncateWAL(ctx)
	return f, nil
}

// namedProject returns the id of the one project that name or path stands for.
func namedProject(ctx context.Context, tx *sql.Tx, name, path string) (int64, error) {
	// An empty path matches nothing: no alias is empty or relative.
	gitDir := ""
	if path != "" {
		gitDir = filepath.Join(path, ".git")
	}
	found, err := queryColumn[int64](ctx, tx,
		`SELECT project_id FROM project_aliases
		WHERE value = ?1 OR (kind = ?2 AND value = ?3) OR (kind = ?4 AND value IN (?3, ?5))
		UNION
		SELECT id FROM projects
		WHERE 'project ' || id = ?1
			AND NOT EXISTS (SELECT 1 FROM project_aliases WHERE project_id = projects.id)`,
		name, project.KindPath, path, project.KindGitDir, gitDir)
	if err != nil {
		return 0, err
	}
	if len(found) == 0 {
		return 0, fmt.Errorf("no project known as %q", name)
	}
	if len(found) > 1 {
		return 0, fmt.Errorf("more than one project known as %q", name)
	}
	return found[0], nil
}

func queryColumn[T any](ctx context.Context, tx *sql.Tx, query string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []T
	for rows.Next() {
		var v T
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	return values, rows.Err()
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// lookupProject returns the id of the project known by any of aliases, or 0,
// and the aliases not recorded yet. It fails when the aliases conflict.
func lookupProject(ctx context.Context, q rowQuerier, aliases []project.Alias) (int64, []project.Alias, error) {
	var id int64
	var known project.Alias
	var unknown []project.Alias
	for _, a := range aliases {
		var found int64
		err := q.QueryRowContext(ctx,
			`SELECT project_id FROM project_aliases WHERE kind = ? AND value = ?`,
			a.Kind, a.Value).Scan(&found)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			unknown = append(unknown, a)
		case err != nil:
			return 0, nil, err
		case id == 0:
			id, known = found, a
		case found != id:
			return 0, nil, fmt.Errorf("%s %q and %s %q belong to different projects",
				known.Kind, known.Value, a.Kind, a.Value)
		}
	}
	if id == 0 {
		return 0, unknown, nil
	}

	// A reused path or a changed remote must not join two repositories.
	for _, a := range unknown {
		if a.Kind != project.KindOrigin {
			continue
		}
		var other string
		err := q.QueryRowContext(ctx,
			`SELECT value FROM project_aliases WHERE project_id = ? AND kind = ?`,
			id, project.KindOrigin).Scan(&other)
		if err == nil {
			return 0, nil, fmt.Errorf("%s %q belongs to a project with origin %q, not %q",
				known.Kind, known.Value, other, a.Value)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, nil, err
		}
	}
	return id, unknown, nil
}
