package app

import (
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// TestFullContextCacheComparison measures complete Service.Ask calls, not model
// loading. Two distinct non-held-out questions prevent an answer cache from
// masquerading as faster prefill. Timing is reported, not used as a test gate.
func TestFullContextCacheComparison(t *testing.T) {
	if os.Getenv("CVBOT_COMPARE_CACHE") != "1" {
		t.Skip("set CVBOT_COMPARE_CACHE=1 after make setup to time the real full corpus")
	}
	t.Chdir("../..")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.RetrievalMode = "full"
	corpus, err := knowledge.Load(cfg.KnowledgeDir)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(corpus.Chunks))
	for i, chunk := range corpus.Chunks {
		ids[i] = chunk.ID
	}
	const warmup = "Tell me one documented fact about your professional background."
	const name = "What is your name?"
	type observation struct {
		answer assistant.Response
		trace  assistant.Trace
	}
	control := make(map[string]observation)
	for _, enabled := range []bool{false, true} {
		func() {
			cfg.DisableFullContextCache = !enabled
			startup := time.Now()
			rt, err := Open(t.Context(), cfg, corpus)
			if err != nil {
				t.Fatal(err)
			}
			defer rt.Close()
			t.Logf("cache=%t startup=%s", enabled, time.Since(startup).Round(time.Millisecond))
			questions := []string{warmup, name}
			if enabled {
				questions = append(questions, warmup)
			}
			for i, q := range questions {
				start := time.Now()
				answer, trace, err := rt.Service.Ask(t.Context(), q)
				elapsed := time.Since(start)
				t.Logf("cache=%t turn=%d elapsed=%s chunks=%d prompt=%d restored=%d snapshot_bytes=%d output=%d", enabled, i+1, elapsed.Round(time.Millisecond), len(trace.SuppliedIDs), trace.PromptTokens, trace.CachedPrefixTokens, trace.PrefixSnapshotBytes, trace.OutputTokens)
				if err != nil || answer.Status != "answered" || len(answer.Citations) == 0 || !slices.Equal(ids, trace.SuppliedIDs) {
					t.Fatalf("incomplete grounded answer: status=%s, %v", answer.Status, err)
				}
				if enabled != (trace.CachedPrefixTokens > 0) {
					t.Fatal("unexpected prefix hit/miss")
				}
				trace.CachedPrefixTokens, trace.PrefixSnapshotBytes = 0, 0 // only cache diagnostics may differ
				got := observation{answer, trace}
				if !enabled {
					control[q] = got
				} else if !reflect.DeepEqual(got, control[q]) {
					t.Fatalf("cached answer or evidence differed from uncached for %q", q)
				}
			}
		}()
	}
}
