package memory

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSeedText(t *testing.T) {
	if n := utf8.RuneCountInString(SeedText); n > MaxSeedChars {
		t.Errorf("SeedText has %d characters, want at most %d", n, MaxSeedChars)
	}
	for _, want := range []string{"remember", "recall", "CLAUDE.md", "AGENTS.md", "inktrace setup"} {
		if !strings.Contains(SeedText, want) {
			t.Errorf("SeedText does not name %q", want)
		}
	}
	if !strings.HasSuffix(SeedText, ".\n") || strings.HasSuffix(SeedText, "\n\n") {
		t.Error("SeedText must end in one newline")
	}
}
