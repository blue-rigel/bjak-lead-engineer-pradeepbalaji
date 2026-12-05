package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func TestFullRetrievalDoesNotNeedEmbeddingAssets(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	cfg := config.Config{RetrievalMode: "full", YZMALib: missing, EmbeddingModelPath: missing, KnowledgeIndexPath: missing}
	c := knowledge.Corpus{Chunks: []knowledge.Chunk{{ID: "independent", Text: "fixture"}}}
	var rt Runtime
	r, err := rt.loadRetriever(cfg, c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Retrieve(t.Context(), "example")
	if err != nil || !slices.Equal(got, c.Chunks) || rt.embedder != nil || rt.IndexSHA256 != "" {
		t.Fatal(got, err)
	}
}
