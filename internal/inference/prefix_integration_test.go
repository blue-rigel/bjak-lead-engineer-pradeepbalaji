package inference

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
)

// CVBOT_TEST_NATIVE=1 go test ./internal/inference -run TestNativePrefix -v
// Uses installed generation weights and libraries; never downloads either.
func TestNativePrefix(t *testing.T) {
	if os.Getenv("CVBOT_TEST_NATIVE") != "1" {
		t.Skip("set CVBOT_TEST_NATIVE=1 to run with installed native assets")
	}
	t.Chdir("../..") // Resolve config's asset paths from the repository root.
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ModelContextSize, cfg.ModelMaxOutputTokens = 1024, 12
	cfg.ModelTemperature, cfg.ModelRepeatPenalty = 0, 1
	cfg.DisableFullContextCache = false

	const system = "Answer the question from my project records. Reply with the project color only."
	const grammar = `root ::= "red" | "blue"`
	const questionA = "What color was my Atlas project?"
	const questionB = "What color was my Beacon project?"
	// Both answers are beyond the first 256-token prefill batch. The same
	// grammar permits either answer; it cannot supply the requested fact.
	filler := strings.Repeat("I wrote a weekly progress report for my team.\n", 32)
	records := filler + "My Atlas project color was red. My Beacon project color was blue."
	changedRecords := strings.ReplaceAll(filler, "weekly", "daily") + "My Atlas project color was blue. My Beacon project color was blue."
	changedSystem := system + " Use lowercase."
	cases := []struct {
		name, system, records, question, want string
		warm                                  bool
	}{
		{"A", system, records, questionA, "red", false},
		{"B", system, records, questionB, "blue", true},
		{"repeat A", system, records, questionA, "red", true},
		{"system changed", changedSystem, records, questionA, "red", false},
		{"records changed", changedSystem, changedRecords, questionA, "blue", false},
		{"repeat changed records", changedSystem, changedRecords, questionB, "blue", true},
	}
	control := make([]Result, len(cases))
	for _, mode := range []string{"semantic", "full"} {
		// Each subtest releases the generation slot before opening the next.
		if !t.Run(mode, func(t *testing.T) {
			cfg.RetrievalMode = mode
			g, err := Open(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer g.Close()
			for i, tc := range cases {
				if mode == "full" && tc.name == "repeat A" {
					// Rejected requests, even for different static inputs, must
					// leave the last usable snapshot in place.
					if _, err := g.GenerateWithRecords(t.Context(), changedSystem, records, strings.Repeat(" question", cfg.ModelContextSize), grammar); !errors.Is(err, ErrBudget) {
						t.Fatalf("over-budget: got %v", err)
					}
					ctx, cancel := context.WithCancel(t.Context())
					cancel()
					if _, err := g.GenerateWithRecords(ctx, system, changedRecords, questionA, grammar); !errors.Is(err, context.Canceled) {
						t.Fatalf("canceled: got %v", err)
					}
					for range 2 {
						scope, err := g.Generate(t.Context(), "Classify the question.", questionA, `root ::= "profile"`)
						if err != nil || scope.CachedPrefixTokens != 0 {
							t.Fatalf("scope: result=%+v err=%v", scope, err)
						}
					}
				}
				got, err := g.GenerateWithRecords(t.Context(), tc.system, tc.records, tc.question, grammar)
				if err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				if got.Text != tc.want || got.PromptTokens <= 256 || got.OutputTokens <= 0 {
					t.Fatalf("%s: want %q from a multi-batch prompt, got %+v", tc.name, tc.want, got)
				}
				if mode == "full" && tc.warm {
					if got.CachedPrefixTokens <= 0 || got.CachedPrefixTokens >= got.PromptTokens {
						t.Fatalf("%s: expected a cached prefix plus uncached question, got %+v", tc.name, got)
					}
				} else if got.CachedPrefixTokens != 0 {
					t.Fatalf("%s: unexpected prefix reuse: %+v", tc.name, got)
				}
				if mode == "semantic" {
					control[i] = got
				} else if want := control[i]; got.Text != want.Text || got.PromptTokens != want.PromptTokens || got.OutputTokens != want.OutputTokens {
					t.Fatalf("%s: cached mode %+v differs from uncached %+v", tc.name, got, want)
				}
			}
		}) {
			return
		}
	}
}
