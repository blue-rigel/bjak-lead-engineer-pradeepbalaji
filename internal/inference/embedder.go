package inference

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/hybridgroup/yzma/pkg/llama"
)

const (
	// EmbeddingModelSHA256 pins the text-only Q8_0 GGUF at revision 6ea3e3a309d12a4779cfda98b8c19800d2d5da71.
	EmbeddingModelSHA256          = "2188ac1deca4b77dffefd603c2776a9d76d9d74ec01841392982ebb840b09135"
	EmbeddingPreprocessingVersion = "embeddinggemma2-qa-v1"
	EmbeddingDimensions           = 768
	documentPrefix                = "title: "
	documentSeparator             = " | text: "
	missingTitle                  = "none"
	queryPrefix                   = "task: question answering | query: "
	addSpecial                    = true  // The GGUF tokenizer inserts BOS and EOS.
	parseSpecial                  = false // Treat token-like text in the content as ordinary text.
)

// EmbeddingPreprocessingSHA256 identifies the exact preprocessing used by both index and runtime.
func EmbeddingPreprocessingSHA256() string {
	spec := fmt.Sprintf("%s\ndocument=%s{title}%s{text}\nblank_title=%s\nquery=%s{question}\nadd_special=%t\nparse_special=%t\npooling=mean\ndimensions=%d\nnormalization=l2\n", EmbeddingPreprocessingVersion, documentPrefix, documentSeparator, missingTitle, queryPrefix, addSpecial, parseSpecial, EmbeddingDimensions)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(spec)))
}

// Embedder retains a single CPU encoder, context and input batch. EmbeddingGemma 2
// has no KV memory; every encode replaces the previous pooled sequence outputs.
type Embedder struct {
	mu            sync.Mutex
	model         llama.Model
	vocab         llama.Vocab
	lc            llama.Context
	batch         llama.Batch
	window        int
	timeout       time.Duration
	ModelSHA256   string
	NativeVersion string
}

// OpenEmbedder verifies the local weights before passing them to llama.cpp. It
// does not open the generator and can be used independently to build an index.
func OpenEmbedder(cfg config.Config) (_ *Embedder, err error) {
	// The upstream task model supports 8192 tokens despite a larger rotary
	// position limit in the GGUF metadata.
	if cfg.EmbeddingContextSize < 2 || cfg.EmbeddingContextSize > 8192 {
		return nil, errors.New("embedding context size must be in [2, 8192]")
	}
	digest, err := verifiedEmbeddingDigest(cfg.EmbeddingModelPath)
	if err != nil {
		return nil, err
	}
	if err := acquireBackend(cfg.YZMALib, embeddingSlot); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			releaseBackend(embeddingSlot)
		}
	}()
	mp := llama.ModelDefaultParams()
	mp.SetCPUOnly()
	model, err := llama.ModelLoadFromFile(cfg.EmbeddingModelPath, mp)
	if err != nil {
		return nil, fmt.Errorf("load embedding weights: %w", err)
	}
	defer func() {
		if err != nil {
			llama.ModelFree(model)
		}
	}()
	arch, _ := llama.ModelMetaValStr(model, "general.architecture")
	if arch != "gemma-embedding2" || llama.ModelFtype(model) != llama.FtypeMostlyQ8_0 || llama.ModelNEmbdOut(model) != EmbeddingDimensions {
		return nil, fmt.Errorf("expected EmbeddingGemma 2 Q8_0 with %d projected dimensions, loaded %s", EmbeddingDimensions, llama.ModelDesc(model))
	}
	vocab := llama.ModelGetVocab(model)
	if vocab == 0 || !llama.VocabGetAddBOS(vocab) || !llama.VocabGetAddEOS(vocab) || llama.VocabGetAddSEP(vocab) {
		return nil, errors.New("expected embedding tokenizer with automatic BOS and EOS only")
	}
	p := llama.ContextDefaultParams()
	p.NCtx = uint32(cfg.EmbeddingContextSize)
	// A noncausal sequence cannot be split into multiple microbatches.
	p.NBatch, p.NUbatch, p.NSeqMax = p.NCtx, p.NCtx, 1
	p.Embeddings, p.Offload_kqv, p.OpOffload = 1, 0, 0
	p.NThreads, p.NThreadsBatch = int32(cfg.ModelThreads), int32(cfg.ModelThreads)
	p.PoolingType = llama.PoolingTypeUnspecified // read the model's own mode
	lc, err := llama.InitFromModel(model, p)
	if err != nil {
		return nil, fmt.Errorf("initialize embedding context: %w", err)
	}
	defer func() {
		if err != nil {
			llama.Free(lc)
		}
	}()
	if pooling := llama.GetPoolingType(lc); pooling != llama.PoolingTypeMean || llama.GetCausalAttn(lc) {
		return nil, fmt.Errorf("expected noncausal mean-pooled embedding context (pooling type 1), got %d", pooling)
	}
	window := min(cfg.EmbeddingContextSize, int(llama.NCtxSeq(lc)), int(llama.NBatch(lc)), int(llama.NUBatch(lc)))
	if window < cfg.EmbeddingContextSize {
		return nil, fmt.Errorf("native embedding context supports %d tokens, requested %d", window, cfg.EmbeddingContextSize)
	}
	return &Embedder{
		model: model, vocab: vocab, lc: lc, batch: llama.BatchInit(int32(window), 0, 1),
		window: window, timeout: time.Duration(cfg.RequestTimeoutSeconds) * time.Second,
		ModelSHA256: digest, NativeVersion: llama.Version(),
	}, nil
}

func verifiedEmbeddingDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open embedding weights: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash embedding weights: %w", err)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if digest != EmbeddingModelSHA256 {
		return "", fmt.Errorf("embedding GGUF SHA-256 mismatch: got %s, want %s", digest, EmbeddingModelSHA256)
	}
	return digest, nil
}

// Close waits for any active encode and leaves a co-resident generator usable.
func (e *Embedder) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.model != 0 {
		llama.BatchFree(e.batch)
		llama.Free(e.lc)
		llama.ModelFree(e.model)
		e.model = 0
		releaseBackend(embeddingSlot)
	}
}

// Document encodes an index passage with the model's asymmetric retrieval prefix.
func (e *Embedder) Document(ctx context.Context, title, text string) ([]float32, error) {
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || !utf8.ValidString(title) {
		return nil, errors.New("embedding document requires nonblank UTF-8 text and a UTF-8 title")
	}
	if strings.TrimSpace(title) == "" {
		title = missingTitle
	}
	return e.encode(ctx, documentPrefix+title+documentSeparator+text)
}

// Query encodes a question for comparison with Document embeddings.
func (e *Embedder) Query(ctx context.Context, question string) ([]float32, error) {
	if strings.TrimSpace(question) == "" || !utf8.ValidString(question) {
		return nil, errors.New("embedding query requires a nonblank UTF-8 question")
	}
	return e.encode(ctx, queryPrefix+question)
}

func (e *Embedder) encode(ctx context.Context, input string) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !e.mu.TryLock() {
		return nil, ErrBusy
	}
	defer e.mu.Unlock()
	if e.model == 0 {
		return nil, errors.New("embedder is closed")
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	tokens := llama.Tokenize(e.vocab, input, addSpecial, parseSpecial)
	if len(tokens) < 2 || tokens[0] != llama.VocabBOS(e.vocab) || tokens[len(tokens)-1] != llama.VocabEOS(e.vocab) {
		return nil, errors.New("embedding tokenizer did not frame the input with BOS and EOS")
	}
	if len(tokens) > e.window {
		return nil, fmt.Errorf("%w: embedding input=%d context=%d", ErrBudget, len(tokens), e.window)
	}
	e.batch.Clear()
	for i, token := range tokens {
		if err := e.batch.Add(token, llama.Pos(i), []llama.SeqId{0}, true); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	llama.SetAbortCallback(e.lc, func() bool { return ctx.Err() != nil })
	defer llama.SetAbortCallback(e.lc, nil)
	code, err := llama.Encode(e.lc, e.batch)
	// Keep cancellation installed until pending work drains. On success
	// GetEmbeddingsSeq below synchronizes; on cancellation we may have
	// returned from Encode before the pooled output copy has finished.
	if canceled := ctx.Err(); canceled != nil {
		llama.Synchronize(e.lc)
		return nil, canceled
	}
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("llama_encode returned %d", code)
	}
	// yzma aliases context-owned memory here. Use the verified projected
	// width (768), not the hidden width (512), and copy before unlocking.
	pooled, err := llama.GetEmbeddingsSeq(e.lc, 0, EmbeddingDimensions)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return normalizedEmbedding(pooled)
}

func normalizedEmbedding(pooled []float32) ([]float32, error) {
	if len(pooled) != EmbeddingDimensions {
		return nil, fmt.Errorf("expected %d pooled values, got %d", EmbeddingDimensions, len(pooled))
	}
	var sum float64
	for _, f := range pooled {
		x := float64(f)
		sum += x * x
	}
	if sum == 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return nil, errors.New("embedding has zero or non-finite norm")
	}
	scale := 1 / math.Sqrt(sum)
	owned := make([]float32, len(pooled))
	for i, f := range pooled {
		owned[i] = float32(float64(f) * scale)
	}
	return owned, nil
}
