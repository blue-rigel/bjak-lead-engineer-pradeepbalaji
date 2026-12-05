package semantic_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/semantic"
)

// Use sparse 768-dimensional fixtures with known cosine similarities; no
// native model, production evidence, or evaluation questions are needed.
func rankingVector(x, y float32) []float32 {
	v := make([]float32, 768)
	v[0], v[767] = x, y
	return v
}

func TestRetrieveRankedCosineAndCutoff(t *testing.T) {
	chunks := []knowledge.Chunk{
		{ID: "z", Source: "cv.md", Section: "Z", Text: "First tied passage."},
		{ID: "opposite", Source: "cv.md"},
		{ID: "middle", Source: "cv.md"},
		{ID: "match", Source: "cv.md"},
		{ID: "a", Source: "interview-qa.md", Section: "A", Text: "Second tied passage."},
	}
	idx := &semantic.Index{Vectors: [][]float32{
		rankingVector(0, 1), rankingVector(-0.6, -0.8), rankingVector(1, 0), rankingVector(0.6, 0.8), rankingVector(0, 1),
	}}
	question := "fixture question?"
	query := func(_ context.Context, q string) ([]float32, error) {
		if q != question {
			t.Fatalf("query encoder received %q, want unformatted %q", q, question)
		}
		return rankingVector(0.6, 0.8), nil
	}
	for _, tc := range []struct {
		name string
		k    int
		rows []int
	}{
		{"ID breaks tie at cutoff", 2, []int{3, 4}},
		{"K above corpus includes negative scores", 8, []int{3, 4, 0, 2, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := semantic.NewRetriever(idx, knowledge.Corpus{Chunks: chunks}, tc.k, query)
			if err != nil {
				t.Fatal(err)
			}
			got, raw, err := r.RetrieveRanked(t.Context(), question)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.rows) || len(raw) != len(tc.rows) {
				t.Fatalf("got %d chunks and %d ranks; want %d of each", len(got), len(raw), len(tc.rows))
			}
			scores := []float64{1, 0.8, 0.8, 0.6, -1}
			for rank, row := range tc.rows {
				if got[rank] != chunks[row] || raw[rank].ID != chunks[row].ID || !(math.Abs(raw[rank].Score-scores[rank]) < 1e-6) {
					t.Fatalf("rank %d: got chunk %+v, raw %+v; want %+v at score %v", rank+1, got[rank], raw[rank], chunks[row], scores[rank])
				}
			}
		})
	}
}

func TestRetrieveGroupsOverlappingConflictsByBestMember(t *testing.T) {
	corpus := knowledge.Corpus{
		Chunks: []knowledge.Chunk{{ID: "a"}, {ID: "solo"}, {ID: "p"}, {ID: "b"}, {ID: "gap"}, {ID: "c"}, {ID: "q"}},
		Issues: []knowledge.Issue{
			{Type: "conflict", EvidenceIDs: []string{"b", "c"}}, // not directly linked to the best seed
			{Type: "conflict", EvidenceIDs: []string{"q", "p"}},
			{Type: "conflict", EvidenceIDs: []string{"a", "b"}},
			{Type: "gap", EvidenceIDs: []string{"b", "gap"}},
			{Type: "stale", EvidenceIDs: []string{"gap", "solo"}},
		},
	}
	idx := &semantic.Index{Vectors: [][]float32{
		rankingVector(1, 0), rankingVector(0.8, 0.6), rankingVector(0.6, 0.8), rankingVector(0, 1), rankingVector(-0.6, 0.8), rankingVector(-0.8, 0.6), rankingVector(-1, 0),
	}}
	query := func(context.Context, string) ([]float32, error) { return rankingVector(1, 0), nil }
	for _, k := range []int{3, 4} { // with and without a second seed in a's group
		r, err := semantic.NewRetriever(idx, corpus, k, query)
		if err != nil {
			t.Fatal(err)
		}
		chunks, raw, err := r.RetrieveRanked(t.Context(), "question")
		if err != nil {
			t.Fatal(err)
		}
		var ids, rawIDs []string
		for _, chunk := range chunks {
			ids = append(ids, chunk.ID)
		}
		for _, hit := range raw {
			rawIDs = append(rawIDs, hit.ID)
		}
		if !slices.Equal(ids, []string{"a", "b", "c", "solo", "p", "q"}) || !slices.Equal(rawIDs, []string{"a", "solo", "p", "b"}[:k]) {
			t.Fatalf("K=%d: got candidate IDs %v, raw IDs %v", k, ids, rawIDs)
		}
		plain, err := r.Retrieve(t.Context(), "question")
		if err != nil || !slices.Equal(plain, chunks) {
			t.Fatalf("K=%d: Retrieve returned different prompt evidence: %v, %v", k, plain, err)
		}
	}
}

func TestRetrieveRejectsInvalidQueryEmbeddings(t *testing.T) {
	idx := &semantic.Index{Vectors: [][]float32{rankingVector(1, 0)}}
	corpus := knowledge.Corpus{Chunks: []knowledge.Chunk{{ID: "doc"}}}
	for _, tc := range []struct {
		name string
		v    []float32
	}{
		{"short", []float32{1}},
		{"long", append(rankingVector(1, 0), 0)},
		{"zero", rankingVector(0, 0)},
		{"not normalized", rankingVector(1, 1)},
		{"NaN", rankingVector(1, float32(math.NaN()))},
		{"infinity", rankingVector(float32(math.Inf(-1)), 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := semantic.NewRetriever(idx, corpus, 1, func(context.Context, string) ([]float32, error) { return tc.v, nil })
			if err != nil {
				t.Fatal(err)
			}
			chunks, raw, err := r.RetrieveRanked(t.Context(), "question")
			if err == nil || len(chunks) != 0 || len(raw) != 0 {
				t.Fatalf("invalid vector produced chunks %v, ranks %v, error %v", chunks, raw, err)
			}
		})
	}
}

func TestRetrievePropagatesCancellationAndEncoderFailure(t *testing.T) {
	failure := errors.New("native embedding failed")
	for _, tc := range []struct {
		name        string
		cancelEarly bool
		wantErr     error
	}{
		{"already cancelled", true, context.Canceled},
		{"cancelled by return from encoder", false, context.Canceled},
		{"encoder error", false, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancelEarly {
				cancel()
			}
			idx := &semantic.Index{Vectors: [][]float32{rankingVector(1, 0)}}
			corpus := knowledge.Corpus{Chunks: []knowledge.Chunk{{ID: "doc"}}}
			r, err := semantic.NewRetriever(idx, corpus, 1, func(context.Context, string) ([]float32, error) {
				if tc.cancelEarly {
					t.Fatal("called query encoder on cancelled request")
				}
				if tc.wantErr == context.Canceled {
					cancel()
					return rankingVector(1, 0), nil
				}
				return nil, failure
			})
			if err != nil {
				t.Fatal(err)
			}
			chunks, raw, err := r.RetrieveRanked(ctx, "question")
			if !errors.Is(err, tc.wantErr) || len(chunks) != 0 || len(raw) != 0 {
				t.Fatalf("got chunks %v, ranks %v, error %v; want only %v", chunks, raw, err, tc.wantErr)
			}
		})
	}
}
