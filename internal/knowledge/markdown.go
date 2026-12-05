package knowledge

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxChunkWords = 300

var evidenceMarker = regexp.MustCompile(`^<!-- evidence-id: ([a-z0-9]+(-[a-z0-9]+)*) -->$`)

// Recognize the bracketed source templates and common standalone drafting notes.
// This does not establish whether prose has actually been reviewed by its owner.
var placeholderLine = regexp.MustCompile(`(?i)^(?:[-*+]\s+)?(?:(?:\[[^\]]*\]|\{[^}]*\})[[:space:].;,:-]*|(?:todo|tbd|placeholder|fixme|coming soon|to be (?:added|determined))[.! ]*|\.{3}|…)+$`)

// A span's byte offsets index the normalized source; line numbers are inclusive.
type bodySpan struct {
	start, end, firstLine, lastLine, words int
}

func parseMarkdown(source string, raw []byte) ([]Chunk, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%s: invalid UTF-8", source)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.ContainsAny(text, "\r\x00") {
		return nil, fmt.Errorf("%s: unexpected bare carriage return or NUL", source)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	var chunks []Chunk
	ids := make(map[string]bool)
	var titleSeen, hasContent bool
	var section, id string
	var sectionLine, offset int
	var paragraphs []bodySpan
	atBreak := true
	finish := func() error {
		if section == "" {
			return nil
		}
		if id == "" {
			return fmt.Errorf("%s:%d: section %q missing evidence-id", source, sectionLine, section)
		}
		if !hasContent {
			return fmt.Errorf("%s:%d: empty or placeholder-only section %q", source, sectionLine, section)
		}
		for part := 1; len(paragraphs) != 0; part++ {
			span := paragraphs[0]
			paragraphs = paragraphs[1:]
			for len(paragraphs) > 0 && span.words+paragraphs[0].words <= maxChunkWords {
				next := paragraphs[0]
				span.words += next.words
				span.end, span.lastLine = next.end, next.lastLine
				paragraphs = paragraphs[1:]
			}
			chunkID := id
			if part > 1 {
				chunkID += "-p" + strconv.Itoa(part)
			}
			if ids[chunkID] {
				return fmt.Errorf("%s:%d: duplicate evidence ID %q", source, sectionLine, chunkID)
			}
			ids[chunkID] = true
			chunks = append(chunks, Chunk{ID: chunkID, Source: source, Section: section, SourceSHA256: digest,
				Text: text[span.start:span.end], StartLine: span.firstLine, EndLine: span.lastLine})
		}
		return nil
	}
	lineNo := 0
	for line := range strings.SplitSeq(text, "\n") {
		lineNo++
		start := offset
		offset += len(line) + 1
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			atBreak = true
		case strings.HasPrefix(trimmed, "#"):
			if strings.Contains(line, "<!--") || strings.Contains(line, "-->") {
				return nil, fmt.Errorf("%s:%d: unexpected heading comment", source, lineNo)
			}
			switch {
			case strings.HasPrefix(line, "# ") && len(trimmed) > 1 && !titleSeen:
				titleSeen = true
			case strings.HasPrefix(line, "## ") && len(trimmed) > 2 && titleSeen:
				if err := finish(); err != nil {
					return nil, err
				}
				section, sectionLine, id = strings.TrimSpace(line[3:]), lineNo, ""
				hasContent, atBreak = false, true
			default:
				return nil, fmt.Errorf("%s:%d: expected one # title followed by named ## sections", source, lineNo)
			}
		case strings.Contains(line, "<!--") || strings.Contains(line, "-->"):
			m := evidenceMarker.FindStringSubmatch(line)
			if m == nil || section == "" || id != "" {
				return nil, fmt.Errorf("%s:%d: malformed, misplaced or duplicate evidence-id marker", source, lineNo)
			}
			id = m[1]
		default:
			if id == "" {
				return nil, fmt.Errorf("%s:%d: unexpected text before section evidence-id", source, lineNo)
			}
			if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") || strings.HasPrefix(trimmed, ">") || strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "<") || strings.Trim(trimmed, "=") == "" || strings.Trim(trimmed, "-") == "" {
				return nil, fmt.Errorf("%s:%d: unsupported Markdown block; use plain paragraphs", source, lineNo)
			}
			if atBreak {
				paragraphs = append(paragraphs, bodySpan{start: start, firstLine: lineNo})
				atBreak = false
			}
			p := &paragraphs[len(paragraphs)-1]
			p.end, p.lastLine = start+len(line), lineNo
			for range strings.FieldsSeq(line) {
				p.words++
				if p.words > maxChunkWords {
					return nil, fmt.Errorf("%s:%d: paragraph exceeds %d words; split at a paragraph boundary", source, p.firstLine, maxChunkWords)
				}
			}
			hasContent = hasContent || !placeholderLine.MatchString(trimmed)
		}
	}
	if section == "" {
		return nil, fmt.Errorf("%s: expected a # title and at least one ## section", source)
	}
	if err := finish(); err != nil {
		return nil, err
	}
	return chunks, nil
}
