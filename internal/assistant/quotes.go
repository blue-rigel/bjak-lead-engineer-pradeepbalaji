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
	return claimGrammar(chunks, nil)
}

// When one excerpt covers the question, prefer such excerpts over unrelated
// alternatives. If none does, keep the full grammar for multi-source answers.
// The question selects among source strings; it never becomes grammar text.
func claimGrammar(chunks []knowledge.Chunk, wanted map[string]bool) string {
	var b strings.Builder
	for _, chunk := range chunks {
		for line := range strings.SplitSeq(chunk.Text, "\n") {
			if strings.HasPrefix(line, topicMark) {
				continue
			}
			line = strings.TrimPrefix(line, summaryMark)
			for line = strings.TrimSpace(line); line != ""; {
				n := excerptEnd(line)
				excerpt := line[:n]
				line = strings.TrimSpace(line[n:])
				if wanted != nil {
					words := terms(excerpt)
					matches := true
					for term := range wanted {
						if !words[term] {
							matches = false
							break
						}
					}
					if !matches {
						continue
					}
				}
				claim := Claim{Text: extractText(excerpt), Evidence: []Reference{{ID: chunk.ID, Quote: excerpt}}}
				encoded, _ := json.Marshal(claim) // string-only record
				if b.Len() == 0 {
					b.WriteString(Grammar)
					b.WriteString("\nclaim ::= ")
				} else {
					b.WriteString(" | ")
				}
				b.WriteString(strconv.Quote(string(encoded)))
			}
		}
	}
	if b.Len() == 0 {
		return ""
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
