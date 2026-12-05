package assistant

import (
	"context"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// RankedEvidence is an offline retrieval diagnostic, not a citation or calibrated confidence.
type RankedEvidence struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

type rankedRetriever interface {
	RetrieveRanked(context.Context, string) ([]knowledge.Chunk, []RankedEvidence, error)
}

// ConflictGroups maps every conflict-linked ID to its component. Components
// must travel together even when two distinct issue records share a passage.
func ConflictGroups(issues []knowledge.Issue) map[string]string {
	var parent map[string]string
	root := func(id string) string {
		for parent[id] != id {
			parent[id] = parent[parent[id]]
			id = parent[id]
		}
		return id
	}
	for _, issue := range issues {
		if issue.Type != "conflict" {
			continue
		}
		if parent == nil {
			parent = make(map[string]string)
		}
		var first string
		for _, id := range issue.EvidenceIDs {
			if _, ok := parent[id]; !ok {
				parent[id] = id
			}
			r := root(id)
			if first == "" {
				first = r
			} else {
				parent[r] = first
			}
		}
	}
	for id := range parent {
		parent[id] = root(id)
	}
	return parent
}

// Ranked retrieval orders components contiguously by their best member.
func lastGroupStart(chunks []knowledge.Chunk, groups map[string]string) int {
	i := len(chunks) - 1
	group := groups[chunks[i].ID]
	for group != "" && i > 0 && groups[chunks[i-1].ID] == group {
		i--
	}
	return i
}
