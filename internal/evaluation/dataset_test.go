package evaluation

import (
	"path/filepath"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// Runs the M03 data gate offline; never passes questions to an inference path.
func TestCommittedLabels(t *testing.T) {
	root := filepath.Join("..", "..")
	corpus, err := knowledge.Load(filepath.Join(root, "knowledge"))
	if err != nil {
		t.Fatal(err)
	}
	heldOut, err := Load(filepath.Join(root, "evaluation", "dataset.json"), "held_out", corpus)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Load(filepath.Join(root, "evaluation", "dev.json"), "development", corpus)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckDistinct(heldOut, dev); err != nil {
		t.Fatal(err)
	}
}

func TestQuestionLeakAcrossSplits(t *testing.T) {
	heldOut := Dataset{Cases: []Case{{ID: "one", Question: "Which institution?"}}}
	dev := Dataset{Cases: []Case{{ID: "two", Question: " WHICH   institution?\n"}}}
	if err := CheckDistinct(heldOut, dev); err == nil {
		t.Fatal("held-out question leaked into development under a different ID")
	}
}

func TestMultiSourceEvidenceCannotBeSatisfiedByOneFile(t *testing.T) {
	sources := map[string]string{"cv-a": "cv.md", "cv-b": "cv.md", "qa-b": "interview-qa.md"}
	c := Case{
		Category: "multi_source", ExpectedStatuses: []string{"answered"},
		RequiredFacts: []Fact{
			{ID: "project", Description: "Project identity", AcceptedPhrases: []string{"name"}},
			{ID: "reason", Description: "Decision rationale", AcceptedPhrases: []string{"reason"}},
		},
		ForbiddenClaims: []string{"The work was done independently."}, Notes: "Both records are necessary.",
		RequiredEvidenceGroups: [][]string{{"cv-a"}, {"cv-b", "qa-b"}},
	}
	if err := c.validate(sources, nil); err == nil {
		t.Fatal("both groups could be covered by CV alone")
	}
	c.RequiredEvidenceGroups = [][]string{{"cv-a"}, {"qa-b", "qa-removed"}}
	if err := c.validate(sources, nil); err == nil {
		t.Fatal("unresolvable alternative silently reduced the set of acceptable citations")
	}
}

func TestRemovedGapDoesNotRemainAValidLabel(t *testing.T) {
	c := Case{
		Category: "unanswerable", ExpectedStatuses: []string{"insufficient_evidence"},
		RequiredFacts: []Fact{}, RequiredEvidenceGroups: [][]string{},
		ForbiddenClaims: []string{"No experience."}, IssueID: "removed-gap", Notes: "No exact duration recorded.",
	}
	if err := c.validate(nil, nil); err == nil {
		t.Fatal("label points to an issue no longer present in the corpus")
	}
}
