package assistant

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func TestAbstractsKeepQualificationsAndRefuseMissingFields(t *testing.T) {
	const prose = "I lead the analytics group. The staffing estimate is for this group, not the entire company."
	source := knowledge.Chunk{ID: "analytics", Source: "cv.md", Text: topicMark + "analytics group staffing\n" + summaryMark + prose}
	idx := indexAbstracts([]knowledge.Chunk{source})
	a := idx.find("Describe your analytics group staffing.")
	if a == nil || a.id != source.ID {
		t.Fatal("missing source abstract")
	}
	for _, q := range []string{"What was the budget for the analytics group?", "What is my GPA?"} {
		if idx.find(q) != nil {
			t.Errorf("unsubstantiated field in %q", q)
		}
	}
	c, _ := json.Marshal(Claim{Text: prose, Evidence: []Reference{{ID: source.ID, Quote: prose}}})
	wire := `{"status":"answered","claims":[` + string(c) + `]}`
	resp, checks, err := validate(wire, []knowledge.Chunk{source})
	if err != nil || resp.Answer != prose || !a.selected(resp) || checks.ValidReferences != 1 {
		t.Fatal(resp, checks, err)
	}
	if grammar := groundedGrammar([]knowledge.Chunk{source}); strings.Contains(grammar, topicMark) || strings.Contains(grammar, summaryMark) {
		t.Fatal("search metadata exposed as a claim")
	}
	if _, _, err := validate(wire, []knowledge.Chunk{{ID: source.ID, Text: "Other records."}}); err == nil {
		t.Fatal("citation survived after source was removed")
	}
}

func TestConversationalIntroduction(t *testing.T) {
	idx := indexAbstracts([]knowledge.Chunk{
		{ID: "profile", Text: topicMark + "personal introduction, background\n" + summaryMark + "I'm a platform engineer."},
		{ID: "finance", Text: topicMark + "banking experience\n" + summaryMark + "I built banking software."},
	})
	for _, ask := range []string{"Hi, tell me about yourself", "Tell me about yourself.", "Hello there! Please introduce yourself.", "Hey, could you share your background?"} {
		if got := idx.find(ask); got == nil || got.id != "profile" {
			t.Errorf("%q: expected the profile introduction, got %v", ask, got)
		}
	}
	for _, ask := range []string{"Hi!", "Hi, tell me about your salary", "Hi, tell me about yourself and your salary"} {
		if got := idx.find(ask); got != nil {
			t.Errorf("%q: incorrectly selected %s", ask, got.id)
		}
	}
	if got := idx.find("Hi, tell me about your banking experience"); got == nil || got.id != "finance" {
		t.Fatalf("specific experience question lost its subject: %v", got)
	}
}

func TestNarrowTopicOutweighsSharedTeamWords(t *testing.T) {
	idx := indexAbstracts([]knowledge.Chunk{
		{ID: "delivery", Text: topicMark + "warehouse team\n" + summaryMark + "I manage the warehouse team."},
		{ID: "inspection", Text: topicMark + "inspection schedules, compliance routines\n" + summaryMark + "I plan warehouse inspections with the team."},
	})
	got := idx.find("Warehouse team inspection?")
	if got == nil || got.id != "inspection" {
		t.Fatalf("lost the specific topic to a generic team description: %v", got)
	}
}

func TestIllustrativeSummaryIsNotEmploymentHistory(t *testing.T) {
	idx := indexAbstracts([]knowledge.Chunk{{ID: "proposal", Text: topicMark + "illustrative warehouse design\n" + summaryMark + "For a design exercise, I would separate loading and dispatch."}})
	if idx.find("How would you design a warehouse?") == nil || idx.find("Did you design a warehouse?") != nil {
		t.Fatal("hypothetical and historical claims must remain distinct")
	}
}
