// Package semantic builds and searches an immutable index of reviewed evidence.
package semantic

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

const (
	indexSchema = 1
	dimensions  = inference.EmbeddingDimensions
)

// Index.Vectors is a read-only view in the exact order of the loaded corpus.
// FileSHA256 identifies the exact bytes read by Load or published by Save.
type Index struct {
	Vectors    [][]float32
	FileSHA256 string
	file       artifact
}

type artifact struct {
	SchemaVersion int           `json:"schema_version"`
	Embedding     embeddingInfo `json:"embedding"`
	Runtime       runtimeInfo   `json:"runtime"`
	CorpusSHA256  string        `json:"corpus_sha256"`
	Sources       []sourceInfo  `json:"sources"`
	Chunks        []indexedRow  `json:"chunks"`
	VectorsSHA256 string        `json:"vectors_sha256"`
}

type embeddingInfo struct {
	Repository           string `json:"repository"`
	Revision             string `json:"revision"`
	Quantization         string `json:"quantization"`
	ModelSHA256          string `json:"model_sha256"`
	Dimensions           int    `json:"dimensions"`
	Pooling              string `json:"pooling"`
	Normalized           bool   `json:"normalized"`
	PreprocessingVersion string `json:"preprocessing_version"`
	PreprocessingSHA256  string `json:"preprocessing_sha256"`
}

type runtimeInfo struct {
	Go                   string `json:"go"`
	Platform             string `json:"platform"`
	NativeVersion        string `json:"native_version"`
	ModelsLockSHA256     string `json:"models_lock_sha256"`
	LockedNativeManifest string `json:"locked_native_manifest_sha256"`
}

type sourceInfo struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// Same fields and types as knowledge.Chunk: the conversion at the corpus
// boundary is compile-time checked, while this schema owns its wire names.
type provenance struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Section      string `json:"section"`
	Text         string `json:"text"`
	SourceSHA256 string `json:"source_sha256"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
}

type indexedRow struct {
	provenance
	Vector []float32 `json:"vector"`
}

// Build embeds only approved section titles and passages. doc transfers
// ownership of a fresh, normalized Go vector for each call (no native views).
func Build(ctx context.Context, corpus knowledge.Corpus, modelHash, nativeVersion string, doc func(context.Context, string, string) ([]float32, error)) (*Index, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errors.New("missing document embedder")
	}
	idx, err := prepare(corpus, modelHash, nativeVersion)
	if err != nil {
		return nil, err
	}
	for i := range idx.file.Chunks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row := &idx.file.Chunks[i]
		vec, err := doc(ctx, row.Section, row.Text)
		if err != nil {
			return nil, fmt.Errorf("embed chunk %s: %w", row.ID, err)
		}
		if !validUnitVector(vec) {
			return nil, fmt.Errorf("chunk %s: expected a finite, normalized %d-component embedding", row.ID, dimensions)
		}
		row.Vector, idx.Vectors[i] = vec, vec
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	idx.file.VectorsSHA256 = vectorDigest(idx.Vectors)
	return idx, nil
}

func validUnitVector(v []float32) bool {
	if len(v) != dimensions {
		return false
	}
	var norm2 float64
	for _, x := range v {
		norm2 += float64(x) * float64(x)
	}
	// NaN and either infinity also fail this comparison.
	return math.Abs(norm2-1) <= 1e-5
}

// Fixed-width IEEE-754 binary32, little endian, corpus row order. Once
// provenance and dimensions match, this also detects unit-preserving edits
// (e.g. swapping two documents' embeddings). This checksum is not a signature.
func vectorDigest(vectors [][]float32) string {
	h := sha256.New()
	var buf [4 * dimensions]byte
	for _, v := range vectors {
		for j, x := range v {
			binary.LittleEndian.PutUint32(buf[4*j:], math.Float32bits(x))
		}
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func digestJSON(v any) (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(v); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func validSHA256(s string) bool {
	return len(s) == 2*sha256.Size && strings.Trim(s, "0123456789abcdef") == ""
}

// prepare derives expected metadata only from the locked binary and its actual
// inputs. Hash the same LF-normalized chunks and parsed issue policies as eval:
// unrelated whitespace in issues.json does not change its canonical identity.
func prepare(corpus knowledge.Corpus, modelHash, nativeVersion string) (*Index, error) {
	var lock struct {
		Embedding struct{ Repository, Revision, Quantization, SHA256 string }
		Native    struct {
			Manifest string `json:"installed_manifest_sha256"`
		}
	}
	if err := json.Unmarshal([]byte(assets.ModelsLock), &lock); err != nil {
		return nil, fmt.Errorf("embedded models.lock.json: %w", err)
	}
	if !validSHA256(modelHash) || modelHash != lock.Embedding.SHA256 {
		return nil, errors.New("loaded embedding model SHA-256 does not match models.lock.json")
	}
	if strings.TrimSpace(nativeVersion) == "" {
		return nil, errors.New("missing loaded native runtime version")
	}
	if len(corpus.Chunks) == 0 {
		return nil, errors.New("cannot index an empty corpus")
	}
	corpusHash, err := digestJSON(corpus)
	if err != nil {
		return nil, err
	}
	issueHash, err := digestJSON(corpus.Issues)
	if err != nil {
		return nil, err
	}
	file := artifact{SchemaVersion: indexSchema, CorpusSHA256: corpusHash,
		Embedding: embeddingInfo{Repository: lock.Embedding.Repository, Revision: lock.Embedding.Revision, Quantization: lock.Embedding.Quantization,
			ModelSHA256: modelHash, Dimensions: dimensions, Pooling: "mean", Normalized: true,
			PreprocessingVersion: inference.EmbeddingPreprocessingVersion, PreprocessingSHA256: inference.EmbeddingPreprocessingSHA256()},
		Runtime: runtimeInfo{Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH, NativeVersion: nativeVersion,
			ModelsLockSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(assets.ModelsLock))), LockedNativeManifest: lock.Native.Manifest},
		Sources: []sourceInfo{{Name: "issues.json", SHA256: issueHash}}, Chunks: make([]indexedRow, len(corpus.Chunks))}
	ids := make(map[string]bool, len(corpus.Chunks))
	var prev knowledge.Chunk
	for i, chunk := range corpus.Chunks {
		if chunk.ID == "" || ids[chunk.ID] {
			return nil, fmt.Errorf("empty or duplicate corpus chunk ID %q", chunk.ID)
		}
		ids[chunk.ID] = true
		if chunk.Source != filepath.Base(chunk.Source) || filepath.Ext(chunk.Source) != ".md" || !validSHA256(chunk.SourceSHA256) ||
			chunk.Section == "" || chunk.Text == "" || chunk.StartLine < 1 || chunk.EndLine < chunk.StartLine {
			return nil, fmt.Errorf("chunk %s: invalid corpus provenance", chunk.ID)
		}
		if chunk.Source != prev.Source {
			if chunk.Source < prev.Source {
				return nil, fmt.Errorf("chunk %s: corpus sources out of order", chunk.ID)
			}
			file.Sources = append(file.Sources, sourceInfo{Name: chunk.Source, SHA256: chunk.SourceSHA256})
		} else if chunk.StartLine <= prev.EndLine || chunk.SourceSHA256 != prev.SourceSHA256 {
			return nil, fmt.Errorf("chunk %s: inconsistent source provenance", chunk.ID)
		}
		prev = chunk
		file.Chunks[i].provenance = provenance(chunk)
	}
	slices.SortFunc(file.Sources, func(a, b sourceInfo) int { return strings.Compare(a.Name, b.Name) })
	return &Index{file: file, Vectors: make([][]float32, len(file.Chunks))}, nil
}

// Save publishes a fully written file with link(2)'s atomic no-replace
// semantics. Repeating the same build is idempotent. Changed builds need a
// new filename; never rename over another version or a source document.
func (idx *Index) Save(path string) error {
	if filepath.Ext(path) == ".md" || filepath.Base(path) == "issues.json" {
		return errors.New("an index cannot be published at a knowledge source path")
	}
	if idx.file.SchemaVersion != indexSchema || len(idx.Vectors) != len(idx.file.Chunks) || len(idx.Vectors) == 0 {
		return errors.New("cannot publish an uninitialized index")
	}
	for i, v := range idx.Vectors {
		if !validUnitVector(v) || !slices.Equal(v, idx.file.Chunks[i].Vector) {
			return errors.New("cannot publish a modified index")
		}
	}
	if vectorDigest(idx.Vectors) != idx.file.VectorsSHA256 {
		return errors.New("cannot publish a modified index")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".index-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	err = json.NewEncoder(io.MultiWriter(f, h)).Encode(&idx.file)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if err := os.Link(f.Name(), path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if same, err := sameArtifact(path, digest); err != nil {
			return err
		} else if !same {
			return fmt.Errorf("index destination %s exists; choose a new versioned KNOWLEDGE_INDEX_PATH", path)
		}
	}
	idx.FileSHA256 = digest
	return nil
}

func sameArtifact(path, want string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == want, nil
}

type byteCount int64

func (n *byteCount) Write(p []byte) (int, error) { *n += byteCount(len(p)); return len(p), nil }

// Load never embeds and never repairs. The schema is canonical JSON as emitted
// by Save (including its final newline). This makes duplicate fields, wrong
// key casing, null components, trailing data and lossy numeric conversions
// invalid, even when encoding/json would decode them to the same Go value.
func Load(path string, corpus knowledge.Corpus, modelHash, nativeVersion string) (_ *Index, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("semantic index %s: %w; run make index with a new versioned path", path, err)
		}
	}()
	idx, err := prepare(corpus, modelHash, nativeVersion)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Bound decoding by the actual reviewed corpus, not an untrusted array
	// length. A canonical float32 plus its separator fits well within 32 bytes.
	var overhead byteCount
	if err := json.NewEncoder(&overhead).Encode(&idx.file); err != nil {
		return nil, err
	}
	limit := int64(overhead) + 2*sha256.Size + int64(len(idx.Vectors))*dimensions*32
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("expected a regular index file sized for the loaded corpus")
	}
	h := sha256.New()
	r := io.LimitReader(f, limit+1)
	dec := json.NewDecoder(io.TeeReader(r, h))
	dec.DisallowUnknownFields()
	var got artifact
	if err := dec.Decode(&got); err != nil {
		return nil, err
	}
	if _, err := io.Copy(h, r); err != nil { // hash even trailing bytes beyond decoder read-ahead
		return nil, err
	}
	want := &idx.file
	if got.SchemaVersion != indexSchema || got.Embedding != want.Embedding || got.Runtime != want.Runtime {
		return nil, errors.New("incompatible index schema, embedding, preprocessing, runtime or lock")
	}
	if got.CorpusSHA256 != want.CorpusSHA256 || !slices.Equal(got.Sources, want.Sources) || len(got.Chunks) != len(want.Chunks) {
		return nil, errors.New("index does not match the loaded corpus and issues")
	}
	for i, row := range got.Chunks {
		if row.provenance != want.Chunks[i].provenance || !validUnitVector(row.Vector) {
			return nil, fmt.Errorf("chunk %s: incorrect provenance, order or vector", want.Chunks[i].ID)
		}
		want.Chunks[i].Vector, idx.Vectors[i] = row.Vector, row.Vector
	}
	want.VectorsSHA256 = vectorDigest(idx.Vectors)
	if want.VectorsSHA256 != got.VectorsSHA256 {
		return nil, errors.New("embedding vector checksum mismatch")
	}
	canonical, err := digestJSON(want)
	if err != nil {
		return nil, err
	}
	idx.FileSHA256 = hex.EncodeToString(h.Sum(nil))
	if idx.FileSHA256 != canonical {
		return nil, errors.New("noncanonical or corrupt index encoding")
	}
	return idx, nil
}
