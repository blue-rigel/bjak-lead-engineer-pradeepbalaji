package inference

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
)

func TestNormalizedEmbeddingOwnsProjectedValues(t *testing.T) {
	pooled := make([]float32, EmbeddingDimensions)
	// Put signal beyond the 512-wide hidden state. Squaring in float32
	// would also overflow, silently turning a valid embedding into zeros.
	large := float32(math.MaxFloat32 / 4)
	pooled[4], pooled[767] = 3*large, 4*large
	vec, err := normalizedEmbedding(pooled)
	if err != nil {
		t.Fatal(err)
	}
	clear(pooled) // simulate the next encode reusing native output storage
	if len(vec) != 768 || math.Abs(float64(vec[4])-0.6) > 1e-6 || math.Abs(float64(vec[767])-0.8) > 1e-6 {
		t.Fatal("projected vector truncated, aliased, or incorrectly normalized")
	}
}

func TestNormalizedEmbeddingRejectsUnusablePooledOutput(t *testing.T) {
	if _, err := normalizedEmbedding(make([]float32, 512)); err == nil {
		t.Fatal("accepted hidden rather than projected dimensions")
	}
	for _, value := range []float32{0, float32(math.Inf(1)), float32(math.NaN())} {
		pooled := make([]float32, EmbeddingDimensions)
		pooled[767] = value
		if _, err := normalizedEmbedding(pooled); err == nil {
			t.Errorf("accepted unusable norm for %v", value)
		}
	}
}

func TestEmbeddingRejectsUnpinnedWeightsBeforeLoadingNativeLibraries(t *testing.T) {
	weights := filepath.Join(t.TempDir(), "embeddinggemma-2-Q8_0.gguf")
	if err := os.WriteFile(weights, []byte("not the locked model"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenEmbedder(config.Config{EmbeddingModelPath: weights, EmbeddingContextSize: 256})
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected embedding identity check, got %v", err)
	}
}

func TestCanceledAndBusyEmbeddingRequestsNeverEnterNativeCode(t *testing.T) {
	var e Embedder
	e.mu.Lock()
	defer e.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Query(ctx, "How?"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	if _, err := e.Document(context.Background(), "", "passage"); !errors.Is(err, ErrBusy) {
		t.Errorf("busy: %v", err)
	}
}
