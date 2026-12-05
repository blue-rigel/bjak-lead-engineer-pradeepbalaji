package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

type rankedFixture struct {
	FullContext
	ranks []RankedEvidence
}

func (r rankedFixture) RetrieveRanked(context.Context, string) ([]knowledge.Chunk, []RankedEvidence, error) {
	return r.Chunks, r.ranks, nil
}
func TestRankedBudgetKeepsConflictComponentsAtomic(t *testing.T) {
	chunks := []knowledge.Chunk{{ID: "a", Text: "A source."}, {ID: "b", Text: "B source."}, {ID: "c", Text: "C source."}, {ID: "d", Text: "D source."}}
	issues := []knowledge.Issue{{Type: "conflict", Topic: "unrelated fixture one", EvidenceIDs: []string{"b", "c"}}, {Type: "conflict", Topic: "unrelated fixture two", EvidenceIDs: []string{"c", "d"}}}
	ranks := []RankedEvidence{{ID: "a", Score: .9}, {ID: "d", Score: .8}}
	for _, tc := range []struct {
		name      string
		corpus    []knowledge.Chunk
		wantCalls []int
		status    string
	}{{"drop trailing component", chunks, []int{4, 1}, "answered"}, {"top component alone cannot fit", chunks[1:], []int{3}, "context_limit"}} {
		t.Run(tc.name, func(t *testing.T) {
			var sizes []int
			gen := generateFunc(func(_ context.Context, _, records, _, _ string) (inference.Result, error) {
				var in struct{ Evidence []promptRecord }
				if err := json.Unmarshal([]byte(records), &in); err != nil {
					t.Fatal(err)
				}
				sizes = append(sizes, len(in.Evidence))
				if len(in.Evidence) > 1 {
					return inference.Result{}, inference.ErrBudget
				}
				return inference.Result{Text: `{"status":"answered","claims":[{"text":"A source.","evidence":[{"id":"a","quote":"A source."}]}]}`, PromptTokens: 32}, nil
			})
			r := rankedFixture{FullContext{tc.corpus}, ranks}
			resp, trace, err := New(r, gen, issues, time.Minute).Ask(t.Context(), "Which source?")
			if resp.Status != tc.status || !slices.Equal(sizes, tc.wantCalls) || !slices.Equal(trace.Ranked, ranks) {
				t.Fatalf("outcome=%v attempts=%v trace=%+v err=%v", resp.Status, sizes, trace, err)
			}
			if tc.status == "answered" {
				if err != nil || !slices.Equal(trace.SuppliedIDs, []string{"a"}) {
					t.Fatal(trace, err)
				}
			} else if !errors.Is(err, inference.ErrBudget) || len(trace.SuppliedIDs) != 0 {
				t.Fatal(trace, err)
			}
		})
	}
}
