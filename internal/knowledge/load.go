// Package knowledge reads reviewed Markdown evidence and its known issues.
package knowledge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Chunk identifies an exact passage in the LF-normalized version of Source.
// StartLine and EndLine are one-based, inclusive body lines (not headings).
type Chunk struct {
	ID, Source, Section, Text, SourceSHA256 string
	StartLine, EndLine                      int
}

type Issue struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	EvidenceIDs []string `json:"evidence_ids"`
	Topic       string   `json:"topic"`
	Policy      string   `json:"policy"`
	Note        string   `json:"note,omitempty"`
	// MatchGroups is AND across groups and OR across bounded phrases in each group.
	// Without groups, only the literal issue topic can trigger deterministic handling.
	MatchGroups [][]string `json:"match_groups,omitempty"`
}

type Corpus struct {
	Chunks []Chunk
	Issues []Issue
}

// Load reads top-level, non-hidden Markdown files in filename order. Only put
// approved sources in dir: a valid file format does not establish factuality.
func Load(dir string) (Corpus, error) {
	entries, err := os.ReadDir(dir) // sorted by filename
	if err != nil {
		return Corpus{}, err
	}
	var corpus Corpus
	ids := make(map[string]struct{})
	var cv, qa, issues bool
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || (filepath.Ext(name) != ".md" && name != "issues.json") {
			continue
		}
		if !entry.Type().IsRegular() {
			return Corpus{}, fmt.Errorf("%s: expected a regular file", name)
		}
		switch name {
		case "issues.json":
			issues = true
			continue // validate only after every evidence ID is known
		case "cv.md":
			cv = true
		case "interview-qa.md":
			qa = true
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return Corpus{}, err
		}
		chunks, err := parseMarkdown(name, raw)
		if err != nil {
			return Corpus{}, err
		}
		for _, chunk := range chunks {
			if _, found := ids[chunk.ID]; found {
				return Corpus{}, fmt.Errorf("%s:%d: duplicate evidence ID %q", name, chunk.StartLine, chunk.ID)
			}
			ids[chunk.ID] = struct{}{}
		}
		corpus.Chunks = append(corpus.Chunks, chunks...)
	}
	if !cv || !qa || !issues {
		return Corpus{}, fmt.Errorf("reviewed corpus requires cv.md, interview-qa.md and issues.json")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "issues.json"))
	if err != nil {
		return Corpus{}, err
	}
	corpus.Issues, err = parseIssues(raw, ids)
	if err != nil {
		return Corpus{}, fmt.Errorf("issues.json: %w", err)
	}
	return corpus, nil
}
