package evaluation

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// Validates the files against real evidence without calling the assistant.
func TestCommittedLabels(t *testing.T) {
	root := filepath.Join("..", "..")
	corpus, err := knowledge.Load(filepath.Join(root, "knowledge"))
	if err != nil {
		t.Fatal(err)
	}
	acceptance, err := Load(filepath.Join(root, "evaluation", "dataset.json"), "acceptance", corpus)
	if err != nil {
		t.Fatal(err)
	}
	// Fingerprint the requested list, not the labels: fact corrections do
	// not change the contract that these 20 exact questions run in order.
	questions := sha256.New()
	for _, c := range acceptance.Cases {
		fmt.Fprintln(questions, c.Question)
	}
	if got := fmt.Sprintf("%x", questions.Sum(nil)); len(acceptance.Cases) != 20 || got != "dd581da91871bdd22089e4461e936e41723773e5f9cb0935046db12d3b57e13f" {
		t.Fatalf("expected the 20 requested questions in order; got %d, question-list SHA-256 %s", len(acceptance.Cases), got)
	}
	heldOut, err := Load(filepath.Join(root, "evaluation", "archive", "held_out.json"), "held_out", corpus)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Load(filepath.Join(root, "evaluation", "dev.json"), "development", corpus)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckDistinct(acceptance, heldOut, dev); err != nil {
		t.Fatal(err)
	}
	if err := acceptance.validate("held_out", corpus); err == nil {
		t.Fatal("disclosed acceptance questions could be presented as held out")
	}
	if err := heldOut.validate("acceptance", corpus); err == nil {
		t.Fatal("archived file was accepted under the wrong split")
	}
	// Changing the split declaration alone cannot reclassify profile cases.
	acceptance.Split = "development"
	if err := acceptance.validate("development", corpus); err == nil {
		t.Fatal("profile cases escaped the acceptance category contract")
	}
	acceptance.Split = "acceptance"
	acceptance.Cases[1].Question = strings.ToUpper(acceptance.Cases[0].Question)
	if err := acceptance.validate("acceptance", corpus); err == nil {
		t.Fatal("a normalized duplicate question displaced a required profile case")
	}
	heldOut.OwnerReview = "pending"
	path := filepath.Join(t.TempDir(), "pending.json")
	if err := writeNewJSON(path, heldOut); err != nil {
		t.Fatal(err)
	}
	_, _, err = Run(t.Context(), nil, RunOptions{DatasetPath: path, Split: "held_out", Corpus: corpus})
	if err == nil || !strings.Contains(err.Error(), "requires confirmed owner review") {
		t.Fatalf("pending archive did not stop at the held-out review gate: %v", err)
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

func TestProfileCanCiteOneSourceForTwoFacts(t *testing.T) {
	opt, d := runFixture(t)
	d.Split, d.Cases = "acceptance", d.Cases[:1]
	c := &d.Cases[0]
	c.Category = "profile"
	c.RequiredFacts = append(c.RequiredFacts, Fact{ID: "subject", Description: "The note describes a toy.", AcceptedPhrases: []string{"toy"}})
	c.RequiredEvidenceGroups = [][]string{{"cv-toy"}, {"cv-toy"}}
	if err := d.validate(d.Split, opt.Corpus); err != nil {
		t.Fatal(err)
	}
	c.RequiredEvidenceGroups[1] = []string{"cv-toy", "cv-toy"}
	if err := d.validate(d.Split, opt.Corpus); err == nil {
		t.Fatal("repeated ID within one group was accepted as an alternative")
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
