package semantic

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// Retriever searches a validated index. Its vectors and matching corpus must
// remain immutable; the query encoder owns QA formatting and normalization.
type Retriever struct {
	vectors   [][]float32
	chunks    []knowledge.Chunk
	group     []int // each chunk's group, identified by its first corpus row
	groupSize []int
	k         int
	query     func(context.Context, string) ([]float32, error)
}

func NewRetriever(idx *Index, corpus knowledge.Corpus, k int, query func(context.Context, string) ([]float32, error)) (*Retriever, error) {
	n := len(corpus.Chunks)
	if idx == nil || n == 0 || len(idx.Vectors) != n {
		return nil, errors.New("semantic retrieval requires a validated index matching the corpus")
	}
	if k < 1 || query == nil {
		return nil, errors.New("semantic retrieval requires a positive top K and a query encoder")
	}
	r := &Retriever{vectors: idx.Vectors, chunks: corpus.Chunks, k: min(k, n), query: query, group: make([]int, n), groupSize: make([]int, n)}
	links := assistant.ConflictGroups(corpus.Issues)
	first := make(map[string]int)
	for i, chunk := range r.chunks {
		g := i
		if linked, ok := links[chunk.ID]; ok {
			if previous, ok := first[linked]; ok {
				g = previous
			} else {
				first[linked] = i
			}
		}
		r.group[i] = g
		r.groupSize[g]++
	}
	return r, nil
}

func (r *Retriever) Retrieve(ctx context.Context, question string) ([]knowledge.Chunk, error) {
	chunks, _, err := r.retrieve(ctx, question, false)
	return chunks, err
}

// RetrieveRanked also returns raw top-K diagnostics, unaffected by conflict
// expansion or any subsequent token-budget decisions by the assistant.
func (r *Retriever) RetrieveRanked(ctx context.Context, question string) ([]knowledge.Chunk, []assistant.RankedEvidence, error) {
	return r.retrieve(ctx, question, true)
}

func (r *Retriever) retrieve(ctx context.Context, question string, recordRanks bool) ([]knowledge.Chunk, []assistant.RankedEvidence, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	q, err := r.query(ctx, question)
	if cause := ctx.Err(); cause != nil {
		return nil, nil, cause
	}
	if err != nil {
		return nil, nil, fmt.Errorf("embed query: %w", err)
	}
	if !validUnitVector(q) {
		return nil, nil, errors.New("semantic query embedding is not a finite unit vector of the index dimension")
	}
	type hit struct {
		row   int
		score float64
	}
	hits := make([]hit, len(r.vectors))
	for i, vector := range r.vectors {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		var score float64
		for j, x := range vector {
			score += float64(x) * float64(q[j])
		}
		hits[i] = hit{i, score}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if order := cmp.Compare(b.score, a.score); order != 0 {
			return order
		}
		return cmp.Compare(r.chunks[a.row].ID, r.chunks[b.row].ID)
	})
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	// Reserve one contiguous output range per seeded component in order of
	// its best member. Multiple seeds may activate the same component.
	var raw []assistant.RankedEvidence
	if recordRanks {
		raw = make([]assistant.RankedEvidence, r.k)
	}
	next := make(map[int]int, r.k)
	total := 0
	for i, h := range hits[:r.k] {
		if recordRanks {
			raw[i] = assistant.RankedEvidence{ID: r.chunks[h.row].ID, Score: h.score}
		}
		g := r.group[h.row]
		if _, seen := next[g]; !seen {
			next[g] = total
			total += r.groupSize[g]
		}
	}
	// Fill those ranges in the same cosine/ID order, including members
	// below the cutoff without promoting them into the raw diagnostics.
	chunks := make([]knowledge.Chunk, total)
	written := 0
	for _, h := range hits {
		g := r.group[h.row]
		if pos, included := next[g]; included {
			chunks[pos] = r.chunks[h.row]
			next[g] = pos + 1
			written++
			if written == total {
				break
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return chunks, raw, nil
}
