package assistant

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

type scopeOnly func(context.Context, string, string, string) (inference.Result, error)

func (f scopeOnly) Generate(ctx context.Context, system, user, grammar string) (inference.Result, error) {
	return f(ctx, system, user, grammar)
}

func (scopeOnly) GenerateWithRecords(context.Context, string, string, string, string) (inference.Result, error) {
	panic("unexpected generation with private records")
}

func TestScopeDoesNotSupplyCorpusOrMaskOperationalFailure(t *testing.T) {
	for _, tc := range []struct {
		name, output, status string
		err                  error
	}{
		{"outside interview", `{"topic":"external action"}`, "out_of_scope", nil},
		{"malformed classification", "synthetic private output", "inference_failed", nil},
		{"failed classification", `{"topic":"other"}`, "inference_timeout", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			question := "Translate a paragraph into Latin."
			f := scopeOnly(func(ctx context.Context, sys, q, grammar string) (inference.Result, error) {
				if _, ok := ctx.Deadline(); !ok || sys != scopePrompt || q != scopeInput(question) || grammar != scopeGrammar {
					t.Fatal("scope call escaped request or trusted framing")
				}
				return inference.Result{Text: tc.output, PromptTokens: 20, OutputTokens: 2}, tc.err
			})
			s := New(FullContext{[]knowledge.Chunk{{ID: "private", Text: "Private professional evidence."}}}, f, nil, time.Minute)
			r, tr, err := s.Ask(t.Context(), question)
			if r.Status != tc.status || (err == nil) != (tc.status == "out_of_scope") || (tc.err != nil && !errors.Is(err, tc.err)) {
				t.Fatalf("unexpected scope outcome: %s, %v", r.Status, err)
			}
			if len(r.Citations) != 0 || len(r.Claims) != 0 || tr.PromptTokens != 0 || len(tr.SuppliedIDs) != 0 || tr.ScopePromptTokens != 20 {
				t.Fatal("scope-only call reported evidence or lost its usage")
			}
		})
	}
}
