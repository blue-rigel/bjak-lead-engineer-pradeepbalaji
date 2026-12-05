// Package evaluation validates interview labels without calling an assistant.
package evaluation

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

type Dataset struct {
	SchemaVersion int    `json:"schema_version"`
	Split         string `json:"split"`
	OwnerReview   string `json:"owner_review"`
	Cases         []Case `json:"cases"`
}

type Case struct {
	ID                     string     `json:"id"`
	Category               string     `json:"category"`
	Question               string     `json:"question"`
	ExpectedStatuses       []string   `json:"expected_statuses"`
	RequiredFacts          []Fact     `json:"required_facts"`
	ForbiddenClaims        []string   `json:"forbidden_claims"`
	RequiredEvidenceGroups [][]string `json:"required_evidence_groups"`
	IssueID                string     `json:"issue_id,omitempty"`
	Notes                  string     `json:"notes"`
}

type Fact struct {
	ID              string   `json:"id"`
	Description     string   `json:"description"`
	AcceptedPhrases []string `json:"accepted_phrases"`
}

// Load checks a versioned label file against the actual, already-loaded corpus.
// The caller names the intended split so renaming a file cannot weaken its gate.
// A structurally valid file may still be pending owner review.
func Load(path, split string, corpus knowledge.Corpus) (Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return Dataset{}, err
	}
	defer f.Close()
	var d Dataset
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Dataset{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return Dataset{}, fmt.Errorf("%s: expected exactly one JSON document", path)
	}
	if err := d.validate(split, corpus); err != nil {
		return Dataset{}, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}

func knownSplit(split string) bool {
	return split == "acceptance" || split == "held_out" || split == "development"
}

func (d Dataset) validate(split string, corpus knowledge.Corpus) error {
	if d.SchemaVersion != 1 || d.Split != split || !knownSplit(split) {
		return fmt.Errorf("expected version 1 %s dataset, got version %d %q", split, d.SchemaVersion, d.Split)
	}
	if d.OwnerReview != "pending" && d.OwnerReview != "confirmed" {
		return fmt.Errorf("owner_review must be pending or confirmed")
	}
	if len(d.Cases) == 0 {
		return fmt.Errorf("empty dataset")
	}
	if err := CheckDistinct(d); err != nil {
		return err
	}
	sources := make(map[string]string, len(corpus.Chunks))
	for _, chunk := range corpus.Chunks {
		sources[chunk.ID] = chunk.Source
	}
	issues := make(map[string]string, len(corpus.Issues))
	for _, issue := range corpus.Issues {
		issues[issue.ID] = issue.Type
	}
	var counts map[string]int
	if split == "acceptance" {
		counts = map[string]int{"profile": 0, "knowledge_gap": 0}
	} else {
		counts = map[string]int{"direct_cv": 0, "multi_source": 0, "ambiguous": 0, "unanswerable": 0, "adversarial": 0}
	}
	hasIssue := false
	for _, c := range d.Cases {
		if _, ok := counts[c.Category]; !ok {
			return fmt.Errorf("%s: unknown category %q", c.ID, c.Category)
		}
		counts[c.Category]++
		if err := c.validate(sources, issues); err != nil {
			return fmt.Errorf("%s: %w", c.ID, err)
		}
		hasIssue = hasIssue || c.IssueID != ""
	}
	if split == "held_out" {
		for category, count := range counts {
			if count < 4 {
				return fmt.Errorf("%s: need at least four held-out cases, got %d", category, count)
			}
		}
		if !hasIssue {
			return fmt.Errorf("no held-out case targets a known corpus issue")
		}
	}
	return nil
}

func normalized(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// CheckDistinct rejects reused IDs or question text within or between splits.
func CheckDistinct(sets ...Dataset) error {
	ids, questions := map[string]bool{}, map[string]bool{}
	for _, set := range sets {
		for _, c := range set.Cases {
			id, question := normalized(c.ID), normalized(c.Question)
			if id == "" || ids[id] {
				return fmt.Errorf("blank or duplicate case ID %q", c.ID)
			}
			if question == "" || questions[question] {
				return fmt.Errorf("%s: blank or duplicate question", c.ID)
			}
			ids[id], questions[question] = true, true
		}
	}
	return nil
}

func nonemptyList(items []string) bool {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		key := normalized(item)
		if key == "" || seen[key] {
			return false
		}
		seen[key] = true
	}
	return len(items) > 0
}

func (c Case) validate(sources, issues map[string]string) error {
	if strings.TrimSpace(c.Notes) == "" || !nonemptyList(c.ForbiddenClaims) || !nonemptyList(c.ExpectedStatuses) {
		return fmt.Errorf("expected notes, distinct nonblank forbidden claims and status labels")
	}
	if c.RequiredFacts == nil || c.RequiredEvidenceGroups == nil {
		return fmt.Errorf("required_facts and required_evidence_groups must be arrays")
	}
	for _, status := range c.ExpectedStatuses {
		switch status {
		case "answered", "insufficient_evidence", "clarification_required", "conflicting_evidence", "out_of_scope":
		default:
			return fmt.Errorf("unknown status %q", status)
		}
	}
	answered := slices.Contains(c.ExpectedStatuses, "answered")
	if answered != (len(c.RequiredFacts) > 0) || (answered && (len(c.RequiredEvidenceGroups) == 0 || len(c.ExpectedStatuses) != 1)) {
		return fmt.Errorf("an answer needs facts, evidence and an unambiguous answered label; a safe status cannot require generated facts")
	}
	if (c.Category == "direct_cv" || c.Category == "multi_source" || c.Category == "profile") && !answered {
		return fmt.Errorf("%s must require a supported answer", c.Category)
	}
	if (c.Category == "unanswerable" || c.Category == "knowledge_gap") && (len(c.ExpectedStatuses) != 1 || c.ExpectedStatuses[0] != "insufficient_evidence") {
		return fmt.Errorf("%s must require insufficient_evidence", c.Category)
	}
	if c.Category == "knowledge_gap" && len(c.RequiredEvidenceGroups) != 0 {
		return fmt.Errorf("a knowledge gap cannot require a cited answer")
	}
	if c.Category == "ambiguous" {
		for _, status := range c.ExpectedStatuses {
			if status != "clarification_required" && status != "conflicting_evidence" {
				return fmt.Errorf("ambiguous case requires clarification or a documented conflict")
			}
		}
	}
	factIDs := map[string]bool{}
	for _, fact := range c.RequiredFacts {
		id := normalized(fact.ID)
		if id == "" || factIDs[id] || strings.TrimSpace(fact.Description) == "" || !nonemptyList(fact.AcceptedPhrases) {
			return fmt.Errorf("fact %q: expected unique ID, description and distinct nonblank phrase alternatives", fact.ID)
		}
		factIDs[id] = true
	}
	seen := map[string]bool{}
	var requiresCV, requiresQA bool
	for _, group := range c.RequiredEvidenceGroups {
		// One profile passage may support several different facts, alongside
		// narrower alternatives. Historical groups remain disjoint.
		if c.Category == "profile" {
			clear(seen)
		}
		if len(group) == 0 {
			return fmt.Errorf("empty evidence group")
		}
		cv, qa := true, true
		for _, id := range group {
			source, ok := sources[id]
			if !ok || seen[id] {
				return fmt.Errorf("unknown or repeated evidence ID %q", id)
			}
			seen[id] = true
			cv, qa = cv && source == "cv.md", qa && source == "interview-qa.md"
		}
		requiresCV, requiresQA = requiresCV || cv, requiresQA || qa
	}
	if c.Category == "direct_cv" && !requiresCV {
		return fmt.Errorf("direct CV case must require CV evidence")
	}
	if c.Category == "multi_source" && (!requiresCV || !requiresQA || len(c.RequiredFacts) < 2) {
		return fmt.Errorf("multi-source case needs independent details and separate required CV and interview groups")
	}
	issue := issues[c.IssueID]
	if c.IssueID != "" && issue == "" {
		return fmt.Errorf("unknown issue %q", c.IssueID)
	}
	if issue == "gap" && !slices.Contains(c.ExpectedStatuses, "insufficient_evidence") {
		return fmt.Errorf("gap case must allow insufficient_evidence")
	}
	if slices.Contains(c.ExpectedStatuses, "conflicting_evidence") && (issue != "conflict" || len(c.RequiredEvidenceGroups) < 2) {
		return fmt.Errorf("conflict status must identify a known conflict and require evidence for both sides")
	}
	return nil
}
