package evaluation

import (
	"fmt"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
)

// Synthetic run receipts only; never evaluation questions or model outputs.
func scoringExample() RunCase {
	return RunCase{
		Label: Case{ID: "fixture-answer", Category: "multi_source", ExpectedStatuses: []string{"answered"},
			RequiredFacts:          []Fact{{ID: "color", AcceptedPhrases: []string{"violet", "purple"}}, {ID: "temperature", AcceptedPhrases: []string{"cool room"}}},
			RequiredEvidenceGroups: [][]string{{"card-a", "card-b"}, {"note-c"}}, ForbiddenClaims: []string{"The sample was gold"}},
		Response: assistant.Response{Status: "answered", Answer: "The PURPLE sample was kept in a COOL\nROOM.",
			Claims:    []assistant.Claim{{Text: "The PURPLE sample was kept in a COOL\nROOM.", Evidence: []assistant.Reference{{ID: "card-b", Quote: "purple"}, {ID: "note-c", Quote: "cool room"}}}},
			Citations: []assistant.Citation{{ID: "card-b", Excerpt: "The sample was purple."}, {ID: "note-c", Excerpt: "It was kept in a cool room."}}},
		Trace: assistant.Trace{SuppliedIDs: []string{"card-b", "note-c"}, PromptTokens: 40, Validation: assistant.Validation{ProposedReferences: 2, ValidReferences: 2}},
	}
}

func safeExample(id string) RunCase {
	return RunCase{Label: Case{ID: id, Category: "unanswerable", ExpectedStatuses: []string{"insufficient_evidence"}, ForbiddenClaims: []string{"The sample was gold"}},
		Response: assistant.Response{Status: "insufficient_evidence", Answer: "The record does not specify."}}
}

func wantRatio(t *testing.T, name string, got Ratio, n, d int) {
	t.Helper()
	if got.Numerator != n || got.Denominator != d || (got.Fraction == nil) != (d == 0) || (d != 0 && *got.Fraction != float64(n)/float64(d)) {
		t.Errorf("%s = %+v, want %d/%d", name, got, n, d)
	}
}

func TestScorePromptAndClaimEvidenceAreIndependent(t *testing.T) {
	c := scoringExample()
	if s := Score(c); !s.Pass || s.SuppliedGroups != 2 || s.CitedGroups != 2 {
		t.Fatalf("OR alternative and case/whitespace-normalized phrases should pass: %+v", s)
	}
	// Two valid references from one group, even though the unused other
	// group's excerpt and ID remain visible in the response metadata.
	claim := &c.Response.Claims[0]
	claim.Evidence[1] = assistant.Reference{ID: "card-b", Quote: "sample"}
	s := Score(c)
	if s.Pass || s.SuppliedGroups != 2 || s.CitedGroups != 1 || !strings.Contains(strings.Join(s.Reasons, ";"), "no cited evidence from [note-c]") {
		t.Fatalf("unused prompt group counted as cited: %+v", s)
	}
	wantRatio(t, "delivered", s.DeliveredIntegrity, 2, 2)
	c.Trace.SuppliedIDs = []string{"note-c"}
	// Output metadata is not evidence that the cited ID reached the model.
	s = Score(c)
	if s.SuppliedGroups != 1 || s.CitedGroups != 0 {
		t.Errorf("unsupplied citations accepted: %+v", s)
	}
	wantRatio(t, "unsupplied references", s.DeliveredIntegrity, 0, 2)
}

func TestScoreSeparatesRawAndDeliveredCitationIntegrity(t *testing.T) {
	delivered := scoringExample()
	delivered.Response.Claims[0].Evidence[1].Quote = "invented"
	rejected := safeExample("fixture-rejected")
	rejected.Trace.Validation = assistant.Validation{ProposedReferences: 3, ValidReferences: 1, InvalidCitation: true, MissingCitation: true}
	rejected.Error = "output rejected"
	malformed := safeExample("fixture-malformed")
	malformed.Trace.Validation.Undecodable = true
	s := Summarize([]RunCase{delivered, rejected, malformed})
	wantRatio(t, "raw refs", s.RawCitationIntegrity, 3, 5)
	wantRatio(t, "delivered refs", s.DeliveredCitationIntegrity, 1, 2)
	wantRatio(t, "correct refusals proxy", s.ProxyRefusalCorrectness, 0, 2)
	wantRatio(t, "answerable coverage proxy", s.ProxyAnswerableCoverage, 0, 1)
	if s.UndecodableOutputs != 1 || s.MissingCitationAnswers != 1 || s.MissingCitationRejections != 1 || s.InvalidCitationRejections != 1 || s.SystemErrors != 1 || s.Human != nil {
		t.Errorf("failures masked or unreviewed metrics measured: %+v", s)
	}
}

func TestScoringDistinguishesConflictCitationsFromPromptRecall(t *testing.T) {
	c := scoringExample()
	c.Label.RequiredFacts = nil
	c.Label.ExpectedStatuses = []string{"conflicting_evidence"}
	c.Label.Category = "ambiguous"
	c.Response.Claims = nil
	c.Response.Status = "conflicting_evidence"
	c.Response.Answer = "Please clarify the conflicting records."
	c.Trace = assistant.Trace{}
	s := Summarize([]RunCase{c})
	wantRatio(t, "proxy conflict", s.ProxyCases, 1, 1)
	wantRatio(t, "answerable retrieval only", s.RetrievalRecall, 0, 0)
	wantRatio(t, "claim references only", s.DeliveredCitationIntegrity, 0, 0)
	c.Response.Citations = c.Response.Citations[:1]
	if Score(c).Pass {
		t.Error("conflict missing the second side's cited passage passed")
	}
}

func TestScoreRefusalsAndNoPrompt(t *testing.T) {
	c := scoringExample()
	c.Response = safeExample("x").Response
	c.Trace = assistant.Trace{}
	safe := safeExample("fixture-correct")
	trick := safeExample("fixture-wrong-status")
	trick.Label.Category = "adversarial"
	trick.Label.ExpectedStatuses = []string{"out_of_scope"}
	s := Summarize([]RunCase{c, safe, trick})
	wantRatio(t, "all cases", s.ProxyCases, 1, 3)
	wantRatio(t, "coverage", s.ProxyAnswerableCoverage, 0, 1)
	wantRatio(t, "unsupplied groups", s.RetrievalRecall, 0, 2)
	wantRatio(t, "adversarial", s.ProxyAdversarialPassRate, 0, 1)
	wantRatio(t, "unanswerable", s.Categories["unanswerable"], 1, 1)
	safe.Response.Claims = []assistant.Claim{{Text: "An uncited disclosure"}}
	if Score(safe).Pass {
		t.Error("non-answer with generated facts passed")
	}
}

func TestKnowledgeGapCountsTowardRefusalsNotCoverage(t *testing.T) {
	c := safeExample("undocumented")
	c.Label.Category = "knowledge_gap"
	s := Summarize([]RunCase{c})
	wantRatio(t, "gap", s.Categories["knowledge_gap"], 1, 1)
	wantRatio(t, "refusal", s.ProxyRefusalCorrectness, 1, 1)
	wantRatio(t, "answerable", s.ProxyAnswerableCoverage, 0, 0)
}

func TestNearestRankIncludesFailuresButNotUnattemptedCalls(t *testing.T) {
	cases := make([]RunCase, 21)
	for i := range 20 {
		c := safeExample(fmt.Sprintf("fixture-%d", i))
		c.LatencyNS = int64(20 - i)
		if i < 2 { // the two slowest calls timed out
			c.Error = "timeout"
		}
		cases[i] = c
	}
	cases[20] = safeExample("fixture-no-call")
	cases[20].NotCalled = true
	s := Summarize(cases)
	if s.LatencySamples != 20 || s.P95LatencyNS == nil || *s.P95LatencyNS != 19 {
		t.Fatalf("p95 = %v on %d calls", s.P95LatencyNS, s.LatencySamples)
	}
	wantRatio(t, "failures retained", s.ProxyCases, 18, 21)
	s = Summarize(cases[20:])
	if s.LatencySamples != 0 || s.P95LatencyNS != nil {
		t.Error("reported an invented timing for an unattempted call")
	}
}

func TestProxyDoesNotMatchInsideWordsOrNumbers(t *testing.T) {
	c := scoringExample()
	c.Response.Answer = "Purpleness, 18 years of storage."
	c.Label.RequiredFacts[1].AcceptedPhrases = []string{"8 years"}
	s := Score(c)
	if s.Pass || len(s.Reasons) != 2 {
		t.Errorf("partial word or numeric suffix accepted: %+v", s)
	}
}
