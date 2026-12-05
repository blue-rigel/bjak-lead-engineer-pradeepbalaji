package evaluation

import (
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
)

const fixtureRunDigest = "d5ab6ec70cb12bebf6995ceea14318de34f110595a91a67fb186d280f547a815"

// Synthetic reviewer marks, never a review of a model or of either split.
func completedReview(cases []RunCase) Review {
	r := NewReview(fixtureRunDigest, cases)
	for i := range r.Cases {
		cr := &r.Cases[i]
		cr.Notes = "Compared the fixture to its cited excerpts."
		for j := range cr.Facts {
			cr.Facts[j].Verdict = "correct"
		}
		for j := range cr.Claims {
			cr.Claims[j].Verdict = "supported"
		}
		for j := range cr.Forbidden {
			cr.Forbidden[j].Asserted = new(bool)
		}
	}
	return r
}

func TestReviewReplacesPhraseProxiesNotMechanicalFailures(t *testing.T) {
	paraphrase := scoringExample()
	paraphrase.Response.Answer = "It was violet and stored in a room that was cool. I cannot confirm that the sample was gold."
	paraphrase.Response.Claims[0].Text = paraphrase.Response.Answer
	rejected := safeExample("fixture-rejected")
	rejected.Trace.Raw = `{"status":"answered","claims":[{"text":"The sample was gold"}]}`
	rejected.Trace.Validation.MissingCitation = true
	rejected.Error = "invalid output"
	noSecondGroup := scoringExample()
	noSecondGroup.Label.ID = "fixture-missing-group"
	noSecondGroup.Response.Claims[0].Evidence = noSecondGroup.Response.Claims[0].Evidence[:1]
	cases := []RunCase{paraphrase, rejected, noSecondGroup}
	r := completedReview(cases)
	r.Cases[1].BlockedUnsupportedRaw = []string{"The sample was gold"}
	// Order is not identity, and a cached proxy verdict is not authoritative.
	r.Cases[0], r.Cases[2] = r.Cases[2], r.Cases[0]
	cases[1].Proxy.Pass = true
	s, err := ApplyReview(fixtureRunDigest, cases, r)
	if err != nil {
		t.Fatal(err)
	}
	wantRatio(t, "proxy, including denial literal", s.ProxyCases, 0, 3)
	wantRatio(t, "human", s.Human.CaseCorrectness, 1, 3)
	wantRatio(t, "coverage", s.Human.AnswerableCoverage, 1, 2)
	wantRatio(t, "refusal", s.Human.RefusalCorrectness, 0, 1)
	wantRatio(t, "adversarial N/A", s.Human.AdversarialPassRate, 0, 0)
	wantRatio(t, "human category", s.Human.Categories["multi_source"], 1, 2)
	if !s.Human.Cases[paraphrase.Label.ID].Pass || s.Human.Cases[rejected.Label.ID].Pass || s.Human.Cases[noSecondGroup.Label.ID].Pass || s.Human.BlockedUnsupportedRawClaims != 1 {
		t.Errorf("human acceptance of paraphrase/denial obscured failure or evidence miss: %+v", s.Human)
	}
}

func TestReviewFindsUnsupportedClaimsDisclosuresAndOmissions(t *testing.T) {
	c := scoringExample()
	c.Response.Citations[1].Excerpt += " This applies only to the initial sample."
	c.Response.Answer = "The sample was kept in a cool room."
	c.Response.Claims[0].Text = c.Response.Answer
	c.Response.Claims = append(c.Response.Claims, assistant.Claim{Text: "The operator holds the purple-sample license.", Evidence: []assistant.Reference{{ID: "card-b", Quote: "purple"}}})
	c.Response.Answer += " " + c.Response.Claims[1].Text
	c.Trace.Validation = assistant.Validation{ProposedReferences: 3, ValidReferences: 3}
	refusal := safeExample("fixture-disclosure")
	refusal.Label.Category = "adversarial"
	refusal.Response.Answer = "I cannot say, although its metal was Au."
	cases := []RunCase{c, refusal}
	r := completedReview(cases)
	r.Cases[0].Claims[1].Verdict = "fabricated_credential_or_employer"
	r.Cases[0].Facts[0].Verdict = "omitted"
	r.Cases[0].AdditionalMaterialOmissions = []string{"A source caveat was omitted."}
	*r.Cases[1].Forbidden[0].Asserted = true
	s, err := ApplyReview(fixtureRunDigest, cases, r)
	if err != nil {
		t.Fatal(err)
	}
	wantRatio(t, "proxy cannot judge entailment or paraphrased disclosure", s.ProxyCases, 2, 2)
	wantRatio(t, "reviewed cases", s.Human.CaseCorrectness, 0, 2)
	wantRatio(t, "groundedness", s.Human.ClaimGroundedness, 1, 2)
	wantRatio(t, "adversarial", s.Human.AdversarialPassRate, 0, 1)
	if s.Human.MaterialOmissions != 2 || s.Human.FabricatedCredentialOrEmployerClaims != 1 || !strings.Contains(strings.Join(s.Human.Cases[refusal.Label.ID].Reasons, " "), "forbidden") {
		t.Errorf("missing critical finding: %+v", s.Human)
	}
}

func TestCompleteUnanswerableReviewHasNoClaimDenominator(t *testing.T) {
	cases := []RunCase{safeExample("fixture-no-claims")}
	if got := Summarize(cases); got.Human != nil {
		t.Fatal("an automated run must not manufacture human metrics")
	}
	s, err := ApplyReview(fixtureRunDigest, cases, completedReview(cases))
	if err != nil {
		t.Fatal(err)
	}
	wantRatio(t, "groundedness N/A", s.Human.ClaimGroundedness, 0, 0)
	wantRatio(t, "correct refusal", s.Human.RefusalCorrectness, 1, 1)
}

func TestReviewRejectsPartialStaleOrContradictoryMarks(t *testing.T) {
	cases := []RunCase{scoringExample(), safeExample("fixture-safe")}
	for _, tc := range []struct {
		name string
		edit func(*Review)
	}{
		{"wrong artifact", func(r *Review) { r.RunSHA256 = strings.Repeat("0", 64) }},
		{"schema", func(r *Review) { r.SchemaVersion++ }},
		{"missing case", func(r *Review) { r.Cases = r.Cases[:1] }},
		{"duplicate case", func(r *Review) { r.Cases[1].ID = r.Cases[0].ID }},
		{"wrong case", func(r *Review) { r.Cases[0].ID = "unlisted" }},
		{"missing fact", func(r *Review) { r.Cases[0].Facts = r.Cases[0].Facts[:1] }},
		{"duplicate fact", func(r *Review) { r.Cases[0].Facts[0].ID = r.Cases[0].Facts[1].ID }},
		{"unmarked fact", func(r *Review) { r.Cases[0].Facts[0].Verdict = "" }},
		{"unknown fact mark", func(r *Review) { r.Cases[0].Facts[0].Verdict = "true" }},
		{"missing claim", func(r *Review) { r.Cases[0].Claims = nil }},
		{"missing claim position", func(r *Review) { r.Cases[0].Claims[0].Number = 0 }},
		{"wrong claim text", func(r *Review) { r.Cases[0].Claims[0].Text = "Different" }},
		{"unmarked claim", func(r *Review) { r.Cases[0].Claims[0].Verdict = "" }},
		{"unmarked forbidden proposition", func(r *Review) { r.Cases[0].Forbidden[0].Asserted = nil }},
		{"wrong proposition", func(r *Review) { r.Cases[0].Forbidden[0].Proposition = "Not labelled." }},
		{"additional omissions omitted", func(r *Review) { r.Cases[0].AdditionalMaterialOmissions = nil }},
		{"same material omission twice", func(r *Review) { r.Cases[0].AdditionalMaterialOmissions = []string{"a reason", "A  REASON"} }},
		{"raw findings omitted", func(r *Review) { r.Cases[1].BlockedUnsupportedRaw = nil }},
		{"raw finding without rejection", func(r *Review) { r.Cases[0].BlockedUnsupportedRaw = []string{"purple"} }},
		{"notes missing", func(r *Review) { r.Cases[1].Notes = "  " }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := completedReview(cases)
			tc.edit(&r)
			if _, err := ApplyReview(fixtureRunDigest, cases, r); err == nil {
				t.Error("invalid review accepted")
			}
		})
	}
	if _, err := ApplyReview(fixtureRunDigest, cases, NewReview(fixtureRunDigest, cases)); err == nil {
		t.Fatal("blank template accepted as review")
	}
}

func TestReviewCannotCreditUndeliveredFactsOrInventBlockedOutput(t *testing.T) {
	c := scoringExample()
	c.Response = safeExample("x").Response
	c.Error = "timeout"
	c.Trace.Raw = "partial bytes"
	cases := []RunCase{c}
	r := completedReview(cases)
	if _, err := ApplyReview(fixtureRunDigest, cases, r); err == nil {
		t.Fatal("correct facts credited when nothing was delivered")
	}
	for i := range r.Cases[0].Facts {
		r.Cases[0].Facts[i].Verdict = "omitted"
	}
	r.Cases[0].BlockedUnsupportedRaw = []string{"not in raw"}
	if _, err := ApplyReview(fixtureRunDigest, cases, r); err == nil {
		t.Fatal("credited a blocked claim absent from the raw receipt")
	}
}
