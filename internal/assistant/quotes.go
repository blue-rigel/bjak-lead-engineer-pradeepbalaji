package assistant

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// Let the model choose claims, not retype or embellish them. Every alternative
// is an exact excerpt (or value of a labelled field) paired with its own source.
// JSON encoding followed by GBNF literal quoting keeps source text inert.
func groundedGrammar(chunks []knowledge.Chunk) string {
	var b strings.Builder
	b.WriteString(Grammar)
	b.WriteString("\nclaim ::= ")
	first := true
	for _, chunk := range chunks {
		for line := range strings.SplitSeq(chunk.Text, "\n") {
			for line = strings.TrimSpace(line); line != ""; {
				n := excerptEnd(line)
				excerpt := line[:n]
				claim := Claim{Text: extractText(excerpt), Evidence: []Reference{{ID: chunk.ID, Quote: excerpt}}}
				encoded, _ := json.Marshal(claim) // string-only record
				if !first {
					b.WriteString(" | ")
				}
				b.WriteString(strconv.Quote(string(encoded)))
				first = false
				line = strings.TrimSpace(line[n:])
			}
		}
	}
	b.WriteByte('\n')
	return b.String()
}

// The wire text is an extract, not a second independently generated claim.
func extractText(excerpt string) string {
	text := strings.TrimPrefix(excerpt, "- ")
	if key, value, ok := strings.Cut(text, ": "); ok && len(key) <= 32 && strings.TrimSpace(value) != "" {
		return value
	}
	return text
}

// Prefer one sentence, then a whole-word boundary; cap even an unbroken word.
// Return a byte index in the original UTF-8 text, never a normalized paraphrase.
func excerptEnd(s string) int {
	lastSpace, runes := 0, 0
	for i, r := range s {
		if runes == maxTextRunes {
			if lastSpace > 0 {
				return lastSpace
			}
			return i
		}
		runes++
		if unicode.IsSpace(r) {
			lastSpace = i
		}
		if r == '.' || r == '!' || r == '?' || r == ';' {
			n := i + utf8.RuneLen(r)
			if n == len(s) {
				return n
			}
			next, _ := utf8.DecodeRuneInString(s[n:])
			if unicode.IsSpace(next) {
				return n
			}
		}
	}
	return len(s)
}
