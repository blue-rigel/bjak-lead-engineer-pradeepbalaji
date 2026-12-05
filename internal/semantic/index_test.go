package semantic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

const fixtureNative = "test-native-version"

func fixtureCorpus(t *testing.T) knowledge.Corpus {
	t.Helper()
	c, err := knowledge.Load(filepath.Join("..", "knowledge", "testdata", "synthetic"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Synthetic document callback only. Non-axis-aligned values exercise the
// float32 JSON round trip, and no two rows can be accidentally interchanged.
func testEmbedding(i int) []float32 {
	v := make([]float32, 768)
	v[2*i], v[2*i+1] = -0.6, 0.8
	return v
}

func buildFixture(t *testing.T, c knowledge.Corpus) *Index {
	t.Helper()
	i := 0
	idx, err := Build(context.Background(), c, inference.EmbeddingModelSHA256, fixtureNative, func(_ context.Context, title, text string) ([]float32, error) {
		if i >= len(c.Chunks) || title != c.Chunks[i].Section || text != c.Chunks[i].Text {
			t.Fatalf("embedder did not receive approved section and exact passage at row %d", i)
		}
		v := testEmbedding(i)
		i++
		return v, nil
	})
	if err != nil || i != len(c.Chunks) {
		t.Fatalf("build: %v; embedded %d of %d chunks", err, i, len(c.Chunks))
	}
	return idx
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func canonicalHash(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(append(b, '\n')))
}

func TestIndexRoundTrip(t *testing.T) {
	c := fixtureCorpus(t)
	idx := buildFixture(t, c)
	path := filepath.Join(t.TempDir(), "nested", "index-v1.json")
	if err := idx.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path, c, inference.EmbeddingModelSHA256, fixtureNative)
	if err != nil {
		t.Fatal(err)
	}
	raw := fileBytes(t, path)
	fileHash := fmt.Sprintf("%x", sha256.Sum256(raw))
	if idx.FileSHA256 != fileHash || got.FileSHA256 != fileHash {
		t.Fatalf("published and loaded fingerprints do not identify the exact bytes: %s", fileHash)
	}
	var disk artifact
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatal(err)
	}
	if disk.SchemaVersion != 1 || disk.CorpusSHA256 != canonicalHash(t, c) || disk.Runtime.NativeVersion != fixtureNative ||
		disk.Runtime.ModelsLockSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(assets.ModelsLock))) || !validSHA256(disk.Runtime.LockedNativeManifest) {
		t.Fatal("missing or incorrect schema, corpus or runtime fingerprint")
	}
	wantEmb := embeddingInfo{Repository: "ggml-org/embeddinggemma-2-GGUF", Revision: "6ea3e3a309d12a4779cfda98b8c19800d2d5da71", Quantization: "Q8_0",
		ModelSHA256: inference.EmbeddingModelSHA256, Dimensions: 768, Pooling: "mean", Normalized: true,
		PreprocessingVersion: inference.EmbeddingPreprocessingVersion, PreprocessingSHA256: inference.EmbeddingPreprocessingSHA256()}
	if disk.Embedding != wantEmb {
		t.Fatalf("embedding identity: %+v", disk.Embedding)
	}
	wantSources := []sourceInfo{{"cv.md", c.Chunks[0].SourceSHA256}, {"interview-qa.md", c.Chunks[2].SourceSHA256}, {"issues.json", canonicalHash(t, c.Issues)}}
	if !slices.Equal(disk.Sources, wantSources) {
		t.Fatalf("source manifest: %+v", disk.Sources)
	}
	for i, chunk := range c.Chunks {
		if disk.Chunks[i].provenance != provenance(chunk) || !slices.Equal(disk.Chunks[i].Vector, testEmbedding(i)) || !slices.Equal(got.Vectors[i], testEmbedding(i)) {
			t.Fatalf("incorrect provenance or document embedding for %s", chunk.ID)
		}
	}
	for _, forbidden := range []string{"title: ", "task: question answering | query:", c.Issues[0].Note} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Fatalf("artifact retained non-document input %q", forbidden)
		}
	}
	// Idempotent rebuilds include identical metadata, vectors and bytes; the
	// destination is not replaced even with another otherwise equivalent file.
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := buildFixture(t, c).Save(path); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || !bytes.Equal(raw, fileBytes(t, path)) {
		t.Fatalf("idempotent publication replaced the artifact: %v", err)
	}
}

func TestIndexNeverClobbersPriorVersionOrSources(t *testing.T) {
	c := fixtureCorpus(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "v1.json")
	idx := buildFixture(t, c)
	if err := idx.Save(path); err != nil {
		t.Fatal(err)
	}
	old := fileBytes(t, path)
	c.Issues[0].Note += " Updated by reviewer."
	next := buildFixture(t, c)
	if err := next.Save(path); err == nil || !bytes.Equal(fileBytes(t, path), old) {
		t.Fatal("different index replaced an immutable version")
	}
	if err := next.Save(filepath.Join(dir, "v2.json")); err != nil {
		t.Fatalf("cannot publish a new immutable version: %v", err)
	}
	for _, name := range []string{"cv.md", "issues.json", "other.json"} {
		dest := filepath.Join(dir, name)
		const source = "original bytes\n"
		if err := os.WriteFile(dest, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		if err := idx.Save(dest); err == nil || string(fileBytes(t, dest)) != source {
			t.Fatalf("clobbered %s", name)
		}
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := next.Save(link); err == nil || !bytes.Equal(fileBytes(t, path), old) {
		t.Fatal("publication followed or replaced a symlink")
	}
	idx.Vectors[0][0] *= -1 // still unit length, but not the built embedding
	if err := idx.Save(filepath.Join(dir, "changed.json")); err == nil {
		t.Fatal("published an in-memory modified embedding")
	}
}

func TestIndexRejectsIncompatibleArtifacts(t *testing.T) {
	c := fixtureCorpus(t)
	original := buildFixture(t, c).file
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*artifact)
	}{
		{"schema", func(a *artifact) { a.SchemaVersion++ }},
		{"model", func(a *artifact) { a.Embedding.ModelSHA256 = strings.Repeat("a", 64) }},
		{"dimensions", func(a *artifact) { a.Embedding.Dimensions = 128 }},
		{"pooling", func(a *artifact) { a.Embedding.Pooling = "last" }},
		{"preprocessing", func(a *artifact) { a.Embedding.PreprocessingSHA256 = strings.Repeat("f", 64) }},
		{"runtime", func(a *artifact) { a.Runtime.NativeVersion = "other" }},
		{"lock", func(a *artifact) { a.Runtime.ModelsLockSHA256 = "" }},
		{"source list", func(a *artifact) { a.Sources = a.Sources[1:] }},
		{"issues checksum", func(a *artifact) { a.Sources[2].SHA256 = strings.Repeat("3", 64) }},
		{"duplicate ID", func(a *artifact) { a.Chunks[1].ID = a.Chunks[0].ID }},
		{"extra chunk", func(a *artifact) { a.Chunks = append(a.Chunks, a.Chunks[0]) }},
		{"missing chunk", func(a *artifact) { a.Chunks = a.Chunks[1:] }},
		{"chunk order", func(a *artifact) { a.Chunks[0], a.Chunks[1] = a.Chunks[1], a.Chunks[0] }},
		{"line locator", func(a *artifact) { a.Chunks[0].StartLine++ }},
		{"source path", func(a *artifact) { a.Chunks[0].Source = "../cv.md" }},
		{"source digest", func(a *artifact) { a.Chunks[0].SourceSHA256 = a.Chunks[2].SourceSHA256 }},
		{"section", func(a *artifact) { a.Chunks[0].Section = a.Chunks[1].Section }},
		{"text", func(a *artifact) { a.Chunks[0].Text += " Modified." }},
		{"wrong vector length", func(a *artifact) { a.Chunks[0].Vector = a.Chunks[0].Vector[:128] }},
		{"null vector", func(a *artifact) { a.Chunks[0].Vector = nil }},
		{"nonunit vector", func(a *artifact) { a.Chunks[0].Vector[0] = 1 }},
		{"changed unit vector", func(a *artifact) { a.Chunks[0].Vector[0] *= -1 }},
		{"wrong associations", func(a *artifact) { a.Chunks[0].Vector, a.Chunks[1].Vector = a.Chunks[1].Vector, a.Chunks[0].Vector }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var bad artifact
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			tc.edit(&bad)
			b, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}
			assertBrokenIndex(t, c, append(b, '\n'))
		})
	}
	for name, malformed := range map[string][]byte{
		"truncated":     raw[:len(raw)-1],
		"extra object":  append(slices.Clone(raw), []byte("\n{}\n")...),
		"unknown field": bytes.Replace(raw, []byte(`"schema_version":`), []byte(`"unknown":0,"schema_version":`), 1),
		"duplicate key": bytes.Replace(raw, []byte(`"schema_version":1`), []byte(`"schema_version":99,"schema_version":1`), 1),
		"null element":  bytes.Replace(raw, []byte(`0.8,0,`), []byte(`0.8,null,`), 1),
		"nonfinite":     bytes.Replace(raw, []byte(`-0.6,`), []byte(`NaN,`), 1),
		"overflow":      bytes.Replace(raw, []byte(`-0.6,`), []byte(`1e999,`), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if bytes.Equal(malformed, raw) {
				t.Fatal("fixture mutation did not apply")
			}
			assertBrokenIndex(t, c, append(malformed, '\n'))
		})
	}
}

func assertBrokenIndex(t *testing.T, c knowledge.Corpus, data []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if idx, err := Load(path, c, inference.EmbeddingModelSHA256, fixtureNative); idx != nil || err == nil || !strings.Contains(err.Error(), "make index") {
		t.Fatalf("broken artifact accepted or missing actionable failure: %v", err)
	}
}

func TestIndexRequiresCurrentInputs(t *testing.T) {
	c := fixtureCorpus(t)
	path := filepath.Join(t.TempDir(), "index.json")
	if err := buildFixture(t, c).Save(path); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*knowledge.Corpus){
		func(c *knowledge.Corpus) { c.Issues[0].Policy += " changed" },
		func(c *knowledge.Corpus) { c.Issues[0].MatchGroups = [][]string{{"one"}, {"two"}} },
		func(c *knowledge.Corpus) { c.Issues[0].EvidenceIDs[0] = c.Chunks[1].ID },
		func(c *knowledge.Corpus) { c.Chunks[0].Text += " changed" },
		func(c *knowledge.Corpus) { c.Chunks = c.Chunks[:1] },
	} {
		changed := fixtureCorpus(t)
		edit(&changed)
		if _, err := Load(path, changed, inference.EmbeddingModelSHA256, fixtureNative); err == nil {
			t.Fatal("stale corpus accepted")
		}
	}
	for _, inputs := range [][2]string{{inference.EmbeddingModelSHA256, "other-native"}, {strings.Repeat("0", 64), fixtureNative}, {"not-a-digest", fixtureNative}} {
		if _, err := Load(path, c, inputs[0], inputs[1]); err == nil {
			t.Fatal("mismatched runtime or model accepted")
		}
	}
	if _, err := Load(path+"-missing", c, inference.EmbeddingModelSHA256, fixtureNative); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing artifact: %v", err)
	}
}

func TestIndexBuildRejectsBadInputs(t *testing.T) {
	c := fixtureCorpus(t)
	for _, name := range []string{"zero", "nonunit", "short", "nan", "infinity"} {
		t.Run(name, func(t *testing.T) {
			v := make([]float32, 768)
			switch name {
			case "short":
				v[0], v = 1, v[:128]
			case "nan":
				v[0] = float32(math.NaN())
			case "infinity":
				v[0] = float32(math.Inf(1))
			case "nonunit":
				v[0] = 0.999
			}
			if idx, err := Build(context.Background(), c, inference.EmbeddingModelSHA256, fixtureNative, func(context.Context, string, string) ([]float32, error) { return v, nil }); idx != nil || err == nil {
				t.Fatal("invalid embedding accepted")
			}
		})
	}
	noCall := func(context.Context, string, string) ([]float32, error) { t.Fatal("embedded invalid input"); return nil, nil }
	if _, err := Build(context.Background(), c, strings.Repeat("0", 64), fixtureNative, noCall); err == nil {
		t.Fatal("unknown embedding model accepted")
	}
	bad := fixtureCorpus(t)
	bad.Chunks[1].ID = bad.Chunks[0].ID
	if _, err := Build(context.Background(), bad, inference.EmbeddingModelSHA256, fixtureNative, noCall); err == nil {
		t.Fatal("duplicate corpus ID accepted")
	}
	bad = fixtureCorpus(t)
	bad.Chunks[1].SourceSHA256 = strings.Repeat("0", 64)
	if _, err := Build(context.Background(), bad, inference.EmbeddingModelSHA256, fixtureNative, noCall); err == nil {
		t.Fatal("inconsistent source digests accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	idx, err := Build(ctx, c, inference.EmbeddingModelSHA256, fixtureNative, func(context.Context, string, string) ([]float32, error) {
		calls++
		cancel()
		return testEmbedding(0), nil
	})
	if idx != nil || !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancelled build: index=%v calls=%d err=%v", idx != nil, calls, err)
	}
	failure := errors.New("embedding failed")
	if idx, err = Build(context.Background(), c, inference.EmbeddingModelSHA256, fixtureNative, func(context.Context, string, string) ([]float32, error) { return nil, failure }); idx != nil || !errors.Is(err, failure) {
		t.Fatalf("partial index returned after document failure: %v", err)
	}
}
