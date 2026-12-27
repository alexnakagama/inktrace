package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/alexnakagama/inktrace/internal/memory"
	"github.com/alexnakagama/inktrace/internal/project"
)

// Export returns the memories of every project and the global ones, superseded
// ones included, oldest id first. Projects without memories are left out.
func (d *DB) Export(ctx context.Context) (memory.Export, error) {
	e, err := d.export(ctx)
	if err != nil {
		return memory.Export{}, fmt.Errorf("export memories: %w", err)
	}
	return e, nil
}

func (d *DB) export(ctx context.Context) (memory.Export, error) {
	e := memory.Export{Format: memory.ExportFormat, Version: memory.ExportVersion}
	// One transaction, so that every link and project agrees.
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT COALESCE(m.project_id, 0), m.uid, m.kind, m.content, m.agent, m.session, m."commit",
			m.files, m.file_hashes, m.created_at, m.superseded_by IS NOT NULL,
			COALESCE(r.uid, ''), COALESCE(m.superseded_at, 0)
		FROM memories m
		LEFT JOIN memories r ON r.id = m.superseded_by
		ORDER BY m.id`)
	if err != nil {
		return e, err
	}
	defer rows.Close()

	// The place in e.Projects of each project id.
	places := map[int64]int{}
	var ids []int64
	for rows.Next() {
		var m memory.ExportedMemory
		var projectID int64
		var files, hashes string
		if err := rows.Scan(&projectID, &m.UID, &m.Kind, &m.Content, &m.Agent, &m.Session, &m.Commit,
			&files, &hashes, &m.CreatedAt, &m.Superseded, &m.SupersededBy, &m.SupersededAt); err != nil {
			return e, err
		}
		if m.Files, err = decodeFiles(files, hashes); err != nil {
			return e, fmt.Errorf("files of uid %q: %w", m.UID, err)
		}
		if projectID == 0 {
			e.Global = append(e.Global, m)
			continue
		}
		i, ok := places[projectID]
		if !ok {
			i = len(e.Projects)
			places[projectID] = i
			ids = append(ids, projectID)
			e.Projects = append(e.Projects, memory.ExportedProject{})
		}
		e.Projects[i].Memories = append(e.Projects[i].Memories, m)
	}
	if err := rows.Err(); err != nil {
		return e, err
	}
	// The transaction has one connection, which must be free for the next query.
	if err := rows.Close(); err != nil {
		return e, err
	}

	for i, id := range ids {
		if e.Projects[i].Aliases, err = projectAliases(ctx, tx, id); err != nil {
			return e, err
		}
	}
	return e, nil
}

func projectAliases(ctx context.Context, tx *sql.Tx, id int64) ([]project.Alias, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT kind, value FROM project_aliases WHERE project_id = ? ORDER BY rowid`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var aliases []project.Alias
	for rows.Next() {
		var a project.Alias
		if err := rows.Scan(&a.Kind, &a.Value); err != nil {
			return nil, err
		}
		aliases = append(aliases, a)
	}
	return aliases, rows.Err()
}
