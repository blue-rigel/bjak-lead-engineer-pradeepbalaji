package knowledge

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const syntheticDir = "testdata/synthetic"

func TestLoadSyntheticCorpus(t *testing.T) {
	corpus, err := Load(syntheticDir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, chunk := range corpus.Chunks {
		ids = append(ids, chunk.ID)
	}
	if !slices.Equal(ids, []string{"fixture-inventory", "fixture-labels", "fixture-sorting"}) {
		t.Fatalf("unexpected citation order: %v", ids)
	}
	if len(corpus.Issues) != 1 || !slices.Equal(corpus.Issues[0].EvidenceIDs, ids[:1]) {
		t.Fatalf("gap should cite the inventory: %+v", corpus.Issues)
	}
	reloaded, err := Load(syntheticDir)
	if err != nil || !reflect.DeepEqual(corpus, reloaded) {
		t.Fatalf("corpus changed across loads: %+v, %v", reloaded, err)
	}
}

func TestLoadRejectsCollidingSources(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(syntheticDir)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cv.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "portfolio.md"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "fixture-inventory") {
		t.Fatalf("expected duplicate evidence ID in error, got %v", err)
	}
}

func TestLoadRequiresBothReviewedSourcesAndIssues(t *testing.T) {
	for _, name := range []string{"cv.md", "interview-qa.md", "issues.json"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(syntheticDir)); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir); err == nil {
				t.Fatalf("accepted corpus without %s", name)
			}
		})
	}
}
