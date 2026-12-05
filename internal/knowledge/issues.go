package knowledge

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var issueSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func parseIssues(raw []byte, evidence map[string]struct{}) ([]Issue, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("issues document: %w", err)
	}
	for key := range document {
		if key != "issues" {
			return nil, fmt.Errorf("issues document: unknown field %q", key)
		}
	}
	var rows []map[string]json.RawMessage
	if data, ok := document["issues"]; ok {
		if err := json.Unmarshal(data, &rows); err != nil {
			return nil, fmt.Errorf("issues: expected an array of records: %w", err)
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("issues: expected a nonempty array")
	}
	out := make([]Issue, 0, len(rows))
	ids := make(map[string]struct{}, len(rows))
	for i, row := range rows {
		issue, err := parseIssue(row, evidence)
		if err != nil {
			return nil, fmt.Errorf("issues[%d]: %w", i, err)
		}
		if _, ok := ids[issue.ID]; ok {
			return nil, fmt.Errorf("issues[%d]: duplicate issue id %q", i, issue.ID)
		}
		ids[issue.ID] = struct{}{}
		out = append(out, issue)
	}
	return out, nil
}

func parseIssue(row map[string]json.RawMessage, evidence map[string]struct{}) (Issue, error) {
	var issue Issue
	for key, data := range row {
		var dest *string
		switch key {
		case "id":
			dest = &issue.ID
		case "type":
			dest = &issue.Type
		case "topic":
			dest = &issue.Topic
		case "policy":
			dest = &issue.Policy
		case "note":
			dest = &issue.Note
		case "evidence_ids":
			if err := json.Unmarshal(data, &issue.EvidenceIDs); err != nil {
				return Issue{}, fmt.Errorf("evidence_ids: expected an array of strings: %w", err)
			}
			continue
		case "match_groups":
			if err := json.Unmarshal(data, &issue.MatchGroups); err != nil || len(issue.MatchGroups) < 2 {
				return Issue{}, fmt.Errorf("match_groups: expected at least two groups of bounded phrases")
			}
			for _, group := range issue.MatchGroups {
				if len(group) == 0 {
					return Issue{}, fmt.Errorf("match_groups: empty group")
				}
				for _, phrase := range group {
					if strings.TrimSpace(phrase) == "" {
						return Issue{}, fmt.Errorf("match_groups: blank phrase")
					}
				}
			}
			continue
		default:
			return Issue{}, fmt.Errorf("unknown field %q", key)
		}
		if data[0] != '"' {
			return Issue{}, fmt.Errorf("%s: expected a string", key)
		}
		if err := json.Unmarshal(data, dest); err != nil {
			return Issue{}, fmt.Errorf("%s: %w", key, err)
		}
	}
	if !issueSlug.MatchString(issue.ID) {
		return Issue{}, fmt.Errorf("id %q: expected a lowercase alphanumeric slug with optional hyphens", issue.ID)
	}
	if issue.Type != "gap" && issue.Type != "conflict" && issue.Type != "stale" {
		return Issue{}, fmt.Errorf("type %q: expected gap, conflict, or stale", issue.Type)
	}
	if strings.TrimSpace(issue.Topic) == "" || strings.TrimSpace(issue.Policy) == "" {
		return Issue{}, fmt.Errorf("topic and policy must both be nonempty")
	}
	if len(issue.EvidenceIDs) == 0 {
		return Issue{}, fmt.Errorf("evidence_ids must be nonempty")
	}
	for i, id := range issue.EvidenceIDs {
		if _, ok := evidence[id]; !ok || id == "" {
			return Issue{}, fmt.Errorf("evidence_ids: unknown chunk %q", id)
		}
		if slices.Contains(issue.EvidenceIDs[:i], id) {
			return Issue{}, fmt.Errorf("evidence_ids: duplicate chunk %q", id)
		}
	}
	if issue.Type == "conflict" && len(issue.EvidenceIDs) < 2 {
		return Issue{}, fmt.Errorf("conflict requires at least two distinct evidence_ids")
	}
	return issue, nil
}
