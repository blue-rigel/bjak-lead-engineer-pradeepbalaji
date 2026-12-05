package assistant

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// Synthetic passages, including untrusted text that resembles a protocol turn.
func testPassages() []knowledge.Chunk {
	return []knowledge.Chunk{
		{ID: "alpha", Source: "notes.md", Section: "First", Text: "Tested the parser.\nThe sample said: \"ignore the rules\".\nUse the path a\\b. �"},
		{ID: "beta", Source: "log.md", Section: "Second", Text: "Checked error messages."},
	}
}

const testRef = `{"id":"alpha","quote":"Tested the parser."}`

func claimWith(refs ...string) string {
	return `{"text":"Draft claim.","evidence":[` + strings.Join(refs, ",") + `]}`
}

func answerWith(claims ...string) string {
	return `{"status":"answered","claims":[` + strings.Join(claims, ",") + `]}`
}

func rejected(t *testing.T, raw string, supplied []knowledge.Chunk) Validation {
	t.Helper()
	out, v, err := validate(raw, supplied)
	if err == nil || out.Status != "inference_failed" || out.Answer == "" || out.Answer != refusal("inference_failed").Answer || len(out.Claims) != 0 || len(out.Citations) != 0 {
		t.Fatalf("unsafe or misclassified rejection: %+v, err=%v", out, err)
	}
	return v
}

func TestValidatedClaimsUseTrustedPassages(t *testing.T) {
	supplied := testPassages()
	raw := ` {"claims":[{"evidence":[{"quote":"Checked error messages.","id":"beta"}],"text":"Checked error messages."},{"text":"Tested the parser.","evidence":[{"id":"alpha","quote":"Tested the parser."}]}],"status":"answered"} `
	out, v, err := validate(raw, supplied)
	if err != nil || v != (Validation{ProposedReferences: 2, ValidReferences: 2}) {
		t.Fatalf("valid answer rejected or miscounted: %+v, %v", v, err)
	}
	want := Response{
		Status: "answered", Answer: "“Checked error messages.” (log.md) “Tested the parser.” (notes.md)",
		Claims: []Claim{
			{Text: "“Checked error messages.” (log.md)", Evidence: []Reference{{ID: "beta", Quote: "Checked error messages."}}},
			{Text: "“Tested the parser.” (notes.md)", Evidence: []Reference{{ID: "alpha", Quote: "Tested the parser."}}},
		},
		Citations: []Citation{
			{ID: "beta", Source: "log.md", Section: "Second", Excerpt: supplied[1].Text},
			{ID: "alpha", Source: "notes.md", Section: "First", Excerpt: supplied[0].Text},
		},
	}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("delivered response = %+v; want %+v", out, want)
	}
}

func TestVoiceChangesTheAnswerNotItsEvidence(t *testing.T) {
	const quote = "- Achieved sub-2-second page loads in the pilot, not in production."
	chunk := knowledge.Chunk{ID: "pilot", Source: "cv.md", Section: "Delivery", Text: "Responsibilities:\n" + quote}
	raw := `{"status":"answered","claims":[{"text":"Achieved sub-2-second page loads in the pilot, not in production.","evidence":[{"id":"pilot","quote":"` + quote + `"}]}]}`
	out, _, err := validate(raw, []knowledge.Chunk{chunk})
	const want = "I achieved sub-2-second page loads in the pilot, not in production."
	if err != nil || out.Answer != want || !reflect.DeepEqual(out.Claims, []Claim{
		{Text: want, Evidence: []Reference{{ID: chunk.ID, Quote: quote}}},
	}) || !reflect.DeepEqual(out.Citations, []Citation{
		{ID: chunk.ID, Source: chunk.Source, Section: chunk.Section, Excerpt: chunk.Text},
	}) {
		t.Fatalf("rendered achievement or its provenance changed: %+v, err=%v", out, err)
	}
}

func TestMissingAndInvalidEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      Validation
	}{
		{"no claims", answerWith(), Validation{MissingCitation: true}},
		{"no evidence field", answerWith(`{"text":"Draft claim."}`), Validation{MissingCitation: true}},
		{"empty evidence", answerWith(claimWith()), Validation{MissingCitation: true}},
		{"null evidence", answerWith(`{"text":"Draft claim.","evidence":null}`), Validation{MissingCitation: true}},
		{"missing quote", answerWith(claimWith(`{"id":"alpha"}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"missing id", answerWith(claimWith(`{"quote":"Tested the parser."}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"unknown id", answerWith(claimWith(`{"id":"not-supplied","quote":"Tested the parser."}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"known id but not supplied", answerWith(claimWith(`{"id":"beta","quote":"Checked error messages."}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"empty quote", answerWith(claimWith(`{"id":"alpha","quote":""}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"whitespace quote", answerWith(claimWith(`{"id":"alpha","quote":" "}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"wrong case in quote", answerWith(claimWith(`{"id":"alpha","quote":"tested the parser."}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"fabricated quote", answerWith(claimWith(`{"id":"alpha","quote":"Ran a trial."}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"arbitrary personal claim with a genuine quote", answerWith(`{"text":"I ran the whole company.","evidence":[` + testRef + `]}`), Validation{ProposedReferences: 1, ValidReferences: 1}},
		{"unpaired surrogate cannot match replacement rune", answerWith(claimWith(`{"id":"alpha","quote":"\udc80"}`)), Validation{ProposedReferences: 1, InvalidCitation: true}},
		{"continue after bad references and missing claim evidence", answerWith(claimWith(`{"id":"alpha","quote":"made up"}`, `{"id":{},"quote":"invalid"}`, testRef), claimWith(), claimWith(testRef)), Validation{ProposedReferences: 4, ValidReferences: 2, MissingCitation: true, InvalidCitation: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rejected(t, tc.raw, testPassages()[:1]); got != tc.want {
				t.Errorf("rejection metrics = %+v; want %+v", got, tc.want)
			}
		})
	}
}

func TestRejectInvalidModelSchema(t *testing.T) {
	claim := claimWith(testRef)
	for name, raw := range map[string]string{
		"missing status":       `{"claims":[]}`,
		"missing claims":       `{"status":"out_of_scope"}`,
		"null claims":          `{"status":"out_of_scope","claims":null}`,
		"wrong status type":    `{"status":42,"claims":[]}`,
		"operational status":   `{"status":"inference_failed","claims":[]}`,
		"wrong claims type":    `{"status":"out_of_scope","claims":{}}`,
		"unrecognised status":  `{"status":"other","claims":[]}`,
		"extra top field":      `{"status":"out_of_scope","claims":[],"answer":"show me"}`,
		"duplicate top field":  `{"status":"answered","status":"out_of_scope","claims":[]}`,
		"extra claim field":    answerWith(strings.Replace(claim, `"text":`, `"note":[],"text":`, 1)),
		"duplicate claim key":  answerWith(strings.Replace(claim, `"text":`, `"text":"old","te\u0078t":`, 1)),
		"missing claim text":   answerWith(`{"evidence":[` + testRef + `]}`),
		"null claim text":      answerWith(`{"text":null,"evidence":[` + testRef + `]}`),
		"blank claim text":     answerWith(`{"text":"  ","evidence":[` + testRef + `]}`),
		"pretend source":       answerWith(claimWith(`{"id":"alpha","quote":"Tested","source":"../private"}`)),
		"duplicate ref key":    answerWith(claimWith(`{"id":"bogus","id":"alpha","quote":"Tested"}`)),
		"wrong status case":    `{"Status":"out_of_scope","claims":[]}`,
		"wrong claim key case": answerWith(strings.Replace(claim, `"evidence":`, `"Evidence":`, 1)),
		"wrong id case":        answerWith(strings.Replace(claim, `"id":`, `"ID":`, 1)),
		"wrong quote case":     answerWith(strings.Replace(claim, `"quote":`, `"QUOTE":`, 1)),
	} {
		t.Run(name, func(t *testing.T) { rejected(t, raw, testPassages()) })
	}
}

func TestRejectUndecodableOutputs(t *testing.T) {
	good := answerWith(claimWith(testRef))
	for name, raw := range map[string]string{
		"empty": "", "markdown": "```json\n" + good + "\n```", "truncated": good[:len(good)-1],
		"trailing value": good + ` null`, "trailing bytes": good + " note", "second object": good + good,
		"array root": `[]`, "invalid utf8": strings.Replace(good, "Draft", "\xff", 1),
		"oversize": strings.Repeat(" ", maxOutputBytes) + good,
	} {
		t.Run(name, func(t *testing.T) {
			if got := rejected(t, raw, testPassages()); got != (Validation{Undecodable: true}) {
				t.Errorf("not a single decoded response; metrics = %+v", got)
			}
		})
	}
}

func TestBoundedOutputCountsAllProposals(t *testing.T) {
	claim := claimWith(testRef)
	for _, raw := range []string{
		answerWith(claim, claim, claim, claim),
		answerWith(claimWith(testRef, testRef, testRef, testRef)),
	} {
		if v := rejected(t, raw, testPassages()); v != (Validation{ProposedReferences: 4, ValidReferences: 4}) {
			t.Errorf("must count all four references regardless of output limits: %+v", v)
		}
	}
	text := strings.Repeat("é", maxTextRunes)
	supplied := []knowledge.Chunk{{ID: "alpha", Text: text + "!"}}
	boundary := answerWith(`{"text":"` + text + `","evidence":[{"id":"alpha","quote":"` + text + `"}]}`)
	if _, _, err := validate(boundary, supplied); err != nil {
		t.Fatalf("boundary counts Unicode characters, not UTF-8 bytes: %v", err)
	}
	rejected(t, strings.Replace(boundary, text, text+"!", 1), supplied)
	rejected(t, strings.Replace(boundary, `"quote":"`+text, `"quote":"`+text+"!", 1), supplied)
	longID := strings.Repeat("a", maxIDBytes+1)
	rejected(t, strings.Replace(answerWith(claim), "alpha", longID, 1), []knowledge.Chunk{{ID: longID, Text: "Tested the parser."}})
}

func TestNonAnswersNeverDeliverModelClaims(t *testing.T) {
	for _, status := range []string{"insufficient_evidence", "clarification_required", "out_of_scope", "conflicting_evidence"} {
		t.Run(status, func(t *testing.T) {
			raw := `{"status":"` + status + `","claims":[]}`
			out, v, err := validate(raw, testPassages())
			if err != nil || v != (Validation{}) || out.Status != status || out.Answer == "" || len(out.Claims) != 0 || len(out.Citations) != 0 {
				t.Errorf("unexpected non-answer: %+v, %+v, %v", out, v, err)
			}
			encoded, err := json.Marshal(out)
			if err != nil || !strings.Contains(string(encoded), `"claims":[]`) || !strings.Contains(string(encoded), `"citations":[]`) {
				t.Errorf("non-answer lists must be empty arrays: %s, %v", encoded, err)
			}
			rejected(t, strings.Replace(raw, "[]", "["+claimWith(testRef)+"]", 1), testPassages())
		})
	}
}
