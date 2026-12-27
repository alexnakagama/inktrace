package memory

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The outputs whose size is logged, and the outcomes of a save.
const (
	UsageDigest = "digest"
	UsageRecall = "recall"
	// UsageClosest is a recall that found no entry with every word.
	UsageClosest  = "recall, closest matches"
	UsageRecallID = "recall by id"
	// A save returns no output of its own, so its rows have 0 Chars and Cut.
	UsageSave            = "save"
	UsageSaveDuplicate   = "save, duplicate" // nothing was added
	UsageSaveSuperseding = "save, superseding"
)

const (
	// usageKept is how long a usage row is kept.
	usageKept = 90 * 24 * time.Hour
	// usageTimeout is the longest that logging may delay a digest, recall or save.
	usageTimeout = 500 * time.Millisecond
)

// Usage is the size of one digest or recall, or one save. It holds no text.
type Usage struct {
	At   time.Time
	Path string // one of the Usage constants
	// Chars is the length of the output, and Cut how many entries a cap hid or
	// shortened.
	Chars, Cut int
}

// logUsage records path and the size of text, if WithUsageLog asked for it. A failure
// is dropped: the log must never cost a digest, a
// recall or a save.
func (s *Service) logUsage(ctx context.Context, path, text string, cut int) {
	if !s.logged {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()
	now := time.Now().UTC()
	u := Usage{At: now, Path: path, Chars: utf8.RuneCountInString(text), Cut: cut}
	_ = s.store.AddUsage(ctx, u, now.Add(-usageKept))
}

// Usage summarizes what was logged in the last usageKept, over all projects, as
// one line per kind of output and one for the saves. It returns an empty string
// when nothing was logged.
func (s *Service) Usage(ctx context.Context) (string, error) {
	rows, err := s.store.UsageSince(ctx, time.Now().UTC().Add(-usageKept))
	if err != nil {
		return "", fmt.Errorf("usage: %w", err)
	}
	var out strings.Builder
	for _, path := range []string{UsageDigest, UsageRecall, UsageClosest, UsageRecallID} {
		out.WriteString(usageLine(path, rows))
	}
	// An unknown path, from a newer version, is not counted.
	saves := map[string]int{}
	for _, u := range rows {
		saves[u.Path]++
	}
	added, same, replaced := saves[UsageSave], saves[UsageSaveDuplicate], saves[UsageSaveSuperseding]
	if out.Len() == 0 && added+same+replaced == 0 {
		return "", nil
	}
	// Written even with no saves: that agents save nothing is worth seeing.
	fmt.Fprintf(&out, "saves by agents: %d new, %d duplicate, %d superseding\n", added, same, replaced)
	return fmt.Sprintf("last %d days, sizes in characters (about 4 per token)\n", usageKept/(24*time.Hour)) + out.String(), nil
}

// usageLine summarizes the rows of one path, or returns "" if it has none.
func usageLine(path string, rows []Usage) string {
	var sizes []int // of the non-empty outputs
	count, cut := 0, 0
	for _, u := range rows {
		if u.Path != path {
			continue
		}
		count++
		if u.Chars > 0 {
			sizes = append(sizes, u.Chars)
		}
		if u.Cut > 0 {
			cut++
		}
	}
	if count == 0 {
		return ""
	}
	line := fmt.Sprintf("%s: %d times", path, count)
	if len(sizes) > 0 {
		slices.Sort(sizes)
		limit := MaxRecallChars
		if path == UsageDigest {
			limit = MaxDigestChars
		}
		line += fmt.Sprintf(", median %d, p90 %d, max %d (cap %d), entries cut in %d",
			percentile(sizes, 50), percentile(sizes, 90), sizes[len(sizes)-1], limit, cut)
	}
	if empty := count - len(sizes); path == UsageDigest && empty > 0 {
		line += fmt.Sprintf(", without memories in %d", empty)
	}
	// Only a search can find nothing.
	if path == UsageRecall {
		line += fmt.Sprintf(", nothing found in %d", count-len(sizes))
	}
	return line + "\n"
}

// percentile is the nearest-rank pth percentile of sorted, which is not empty.
func percentile(sorted []int, p int) int {
	return sorted[(p*len(sorted)+99)/100-1]
}
