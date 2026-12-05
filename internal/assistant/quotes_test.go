package assistant

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func TestCitationExcerptsRemainExactAndBounded(t *testing.T) {
	for _, tc := range []struct{ source, first string }{
		{"Release 2.5 was shipped. More work followed.", "Release 2.5 was shipped."},
		{strings.Repeat("界", maxTextRunes-4) + " café later", strings.Repeat("界", maxTextRunes-4)},
		{strings.Repeat("界", maxTextRunes+10), strings.Repeat("界", maxTextRunes)},
	} {
		if got := tc.source[:excerptEnd(tc.source)]; got != tc.first {
			t.Fatalf("unexpected first citation excerpt: %q", got)
		}
		for rest := tc.source; rest != ""; {
			n := excerptEnd(rest)
			if n < 1 || !utf8.ValidString(rest[:n]) || utf8.RuneCountInString(rest[:n]) > maxTextRunes {
				t.Fatalf("invalid excerpt boundary %d", n)
			}
			rest = strings.TrimSpace(rest[n:])
		}
	}
}

func TestFocusedClaimsUseOnlyCompleteEvidence(t *testing.T) {
	chunks := []knowledge.Chunk{{ID: "ops", Text: "My primary platform is Alpine. My previous platform was Debian."}}
	grammar := claimGrammar(chunks, terms("What is your primary platform?"))
	if !strings.Contains(grammar, "Alpine") || strings.Contains(grammar, "Debian") {
		t.Fatal("allowed an unrelated platform, or omitted the supported one")
	}
	if claimGrammar(chunks, terms("What is your primary platform version?")) != "" {
		t.Fatal("a platform name alone cannot establish its version")
	}
}
