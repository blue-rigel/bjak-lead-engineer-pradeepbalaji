package assistant

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func TestAnswerRequiresRelevantSelectedEvidence(t *testing.T) {
	for _, tc := range []struct {
		q, section, quote string
		supported         bool
	}{
		{"What degree did you earn?", "Web performance", "I reduced page load times by optimizing database queries.", false},
		{"What was your final grade?", "Final grade", "I earned a degree in environmental science.", false},
		{"What degree did you earn?", "Education", "I earned a degree in environmental science.", true},
		{"What did you build at Northwind?", "Northwind", "I built the telemetry dashboard.", true},
		{"What did you build at Northwind?", "Contoso", "I built the telemetry dashboard.", false},
		{"Tell me about your professional background.", "Work", "I built the telemetry dashboard.", true},
	} {
		ref := Reference{ID: "sample", Quote: tc.quote}
		// Other lines in a source cannot make an unrelated selected line relevant.
		c := knowledge.Chunk{ID: ref.ID, Source: "cv.md", Section: tc.section, Text: tc.quote + "\nMy final grade was A."}
		wire, err := json.Marshal(struct {
			Status string  `json:"status"`
			Claims []Claim `json:"claims"`
		}{"answered", []Claim{{Text: extractText(tc.quote), Evidence: []Reference{ref}}}})
		if err != nil {
			t.Fatal(err)
		}
		resp, trace, err := New(FullContext{[]knowledge.Chunk{c}}, resultGenerator(string(wire)), nil, time.Minute).Ask(t.Context(), tc.q)
		if err != nil || trace.Validation.ValidReferences != 1 || trace.WeakEvidence == tc.supported {
			t.Fatalf("%q: %v %+v", tc.q, err, trace)
		}
		if tc.supported {
			if resp.Status != "answered" || resp.Claims[0].Evidence[0] != ref {
				t.Fatal(tc.q, resp)
			}
		} else if resp.Status != "insufficient_evidence" || resp.Answer != "I don't have enough data to answer that question." || len(resp.Citations) != 0 || len(resp.Claims) != 0 {
			t.Fatal(tc.q, resp)
		}
	}
}
