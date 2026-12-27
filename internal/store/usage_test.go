package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alexnakagama/inktrace/internal/memory"
)

func TestUsageRoundTripAndExpiry(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	old := memory.Usage{At: start, Path: memory.UsageDigest, Chars: 1, Cut: 0}
	kept := memory.Usage{At: start.Add(time.Hour), Path: memory.UsageRecall, Chars: 20, Cut: 3}
	last := memory.Usage{At: start.Add(2 * time.Hour), Path: memory.UsageRecallID, Chars: 300, Cut: 0}
	// Added out of order: the result is oldest first.
	for _, u := range []memory.Usage{kept, old} {
		if err := db.AddUsage(ctx, u, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.UsageSince(ctx, start)
	if err != nil {
		t.Fatal(err)
	}
	if want := []memory.Usage{old, kept}; !slices.Equal(got, want) {
		t.Errorf("UsageSince = %v, want %v", got, want)
	}

	// A row exactly at before stays.
	if err := db.AddUsage(ctx, last, kept.At); err != nil {
		t.Fatal(err)
	}
	got, err = db.UsageSince(ctx, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []memory.Usage{kept, last}; !slices.Equal(got, want) {
		t.Errorf("after expiry = %v, want %v", got, want)
	}

	got, err = db.UsageSince(ctx, last.At)
	if err != nil {
		t.Fatal(err)
	}
	if want := []memory.Usage{last}; !slices.Equal(got, want) {
		t.Errorf("since the last = %v, want %v", got, want)
	}
}

func TestAddUsageGivesUpOnDeadline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, holder := openTest(t, path), openTest(t, path)
	// Transactions are immediate, so this one holds the write lock.
	tx, err := holder.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = db.AddUsage(ctx, memory.Usage{At: start, Path: memory.UsageDigest, Chars: 1}, time.Time{})
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("AddUsage took %v, want under 2s", took)
	}
	if err == nil {
		t.Error("AddUsage succeeded while the database was locked")
	}
}
