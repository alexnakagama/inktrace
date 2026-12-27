package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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
