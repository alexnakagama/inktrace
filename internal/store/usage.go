package store

import (
	"context"
	"fmt"
	"time"

	"github.com/alexnakagama/inktrace/internal/memory"
)

// AddUsage saves u and deletes the rows older than before.
func (d *DB) AddUsage(ctx context.Context, u memory.Usage, before time.Time) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("add usage: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM usage WHERE at < ?`, before.Unix()); err != nil {
		return fmt.Errorf("add usage: %w", fullError(err))
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO usage (at, path, chars, cut) VALUES (?, ?, ?, ?)`,
		u.At.Unix(), u.Path, u.Chars, u.Cut); err != nil {
		return fmt.Errorf("add usage: %w", fullError(err))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add usage: %w", fullError(err))
	}
	return nil
}

// UsageSince returns the rows from since on, oldest first.
func (d *DB) UsageSince(ctx context.Context, since time.Time) ([]memory.Usage, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT at, path, chars, cut FROM usage WHERE at >= ? ORDER BY at, id`, since.Unix())
	if err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}
	defer rows.Close()

	var found []memory.Usage
	for rows.Next() {
		var u memory.Usage
		var at int64
		if err := rows.Scan(&at, &u.Path, &u.Chars, &u.Cut); err != nil {
			return nil, fmt.Errorf("usage: %w", err)
		}
		u.At = time.Unix(at, 0).UTC()
		found = append(found, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}
	return found, nil
}
