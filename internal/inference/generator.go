// Package inference owns the process-local llama.cpp generation backend.
package inference

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/hybridgroup/yzma/pkg/llama"
)

var (
	backend   sync.Mutex // yzma's function table and backend registry are process-global
	ErrBusy   = errors.New("inference slot occupied")
	ErrBudget = errors.New("token budget exceeded")
)

type Generator struct {
	mu                              sync.Mutex
	model                           llama.Model
	vocab                           llama.Vocab
	cfg                             config.Config
	frame                           [3][]llama.Token
	NativeVersion, ModelDescription string
}

// Open uses a validated config. Only one Generator can own the backend at a time.
func Open(cfg config.Config) (_ *Generator, err error) {
	if !backend.TryLock() {
		return nil, ErrBusy
	}
	defer func() {
		if err != nil {
			backend.Unlock()
		}
	}()
	if err := llama.Load(cfg.YZMALib); err != nil {
		return nil, fmt.Errorf("load native libraries: %w", err)
	}
	defer func() {
		if err != nil {
			llama.Close()
		}
	}()
	if err := llama.Init(); err != nil {
		return nil, fmt.Errorf("initialize native backend: %w", err)
	}
	p := llama.ModelDefaultParams()
	p.NGpuLayers = 0
	model, err := llama.ModelLoadFromFile(cfg.GenerationModelPath, p)
	if err != nil {
		return nil, fmt.Errorf("load generation weights: %w", err)
	}
	defer func() {
		if err != nil {
			llama.ModelFree(model)
		}
	}()
	arch, _ := llama.ModelMetaValStr(model, "general.architecture")
	if arch != "lfm2" || llama.ModelFtype(model) != llama.FtypeMostlyQ4_K_M {
		return nil, fmt.Errorf("expected LFM2 Q4_K_M, loaded %s", llama.ModelDesc(model))
	}
	if cfg.ModelContextSize > int(llama.ModelNCtxTrain(model)) {
		return nil, errors.New("context size exceeds model training context")
	}
	g := &Generator{model: model, vocab: llama.ModelGetVocab(model), cfg: cfg, NativeVersion: llama.Version(), ModelDescription: llama.ModelDesc(model)}
	if g.vocab == 0 {
		return nil, errors.New("missing model vocabulary")
	}
	tmpl := llama.ModelChatTemplate(model, "")
	if tmpl == "" {
		return nil, errors.New("model has no chat template")
	}
	// Render only trusted markers; later tokenize both message bodies with
	// parseSpecial=false. Literal turn delimiters in user text stay ordinary text.
	const s, u = "SYSTEM_CONTENT", "USER_CONTENT"
	chat := []llama.ChatMessage{llama.NewChatMessage("system", s), llama.NewChatMessage("user", u)}
	n := llama.ChatApplyTemplate(tmpl, chat, true, nil)
	if n <= 0 {
		return nil, errors.New("unsupported GGUF chat template")
	}
	buf := make([]byte, n+1)
	if llama.ChatApplyTemplate(tmpl, chat, true, buf) != n {
		return nil, errors.New("inconsistent GGUF template rendering")
	}
	before, tail, ok := strings.Cut(string(buf[:n]), s)
	middle, after, ok2 := strings.Cut(tail, u)
	if !ok || !ok2 || before == "" || middle == "" || after == "" {
		return nil, errors.New("template did not preserve chat framing")
	}
	for i, part := range []string{before, middle, after} {
		g.frame[i] = llama.Tokenize(g.vocab, part, i == 0, true)
		if len(g.frame[i]) == 0 {
			return nil, errors.New("empty chat framing tokens")
		}
	}
	return g, nil
}

// Close waits for an in-flight native call before releasing its weights and backend.
func (g *Generator) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.model != 0 {
		llama.ModelFree(g.model)
		g.model = 0
		llama.Close()
		backend.Unlock()
	}
}

type Result struct {
	Text                       string
	PromptTokens, OutputTokens int // OutputTokens includes EOG
}

func checkBudget(prompt, output, window int) error {
	if prompt < 1 || output < 1 || output >= window || prompt > window-output {
		return fmt.Errorf("%w: prompt=%d reserved=%d context=%d", ErrBudget, prompt, output, window)
	}
	return nil
}

// Generate accepts an optional trusted application GBNF grammar with a root rule.
// Each request gets a new recurrent/KV context and sampler, retaining only weights.
func (g *Generator) Generate(ctx context.Context, system, user, grammar string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if !g.mu.TryLock() {
		return Result{}, ErrBusy
	}
	defer g.mu.Unlock()
	if g.model == 0 {
		return Result{}, errors.New("generator is closed")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(g.cfg.RequestTimeoutSeconds)*time.Second)
	defer cancel()
	if system == "" || user == "" || !utf8.ValidString(system) || !utf8.ValidString(user) {
		return Result{}, errors.New("expected two nonempty UTF-8 chat messages")
	}
	body := llama.Tokenize(g.vocab, system, false, false)
	question := llama.Tokenize(g.vocab, user, false, false)
	if len(body) == 0 || len(question) == 0 {
		return Result{}, errors.New("message tokenization failed")
	}
	parts := [...][]llama.Token{g.frame[0], body, g.frame[1], question, g.frame[2]}
	n := 0
	for _, part := range parts {
		n += len(part)
	}
	if err := checkBudget(n, g.cfg.ModelMaxOutputTokens, g.cfg.ModelContextSize); err != nil {
		return Result{}, err
	}
	p := llama.ContextDefaultParams()
	p.NCtx = uint32(g.cfg.ModelContextSize)
	p.NBatch = min(256, p.NCtx)
	p.NUbatch = p.NBatch
	p.NThreads, p.NThreadsBatch = int32(g.cfg.ModelThreads), int32(g.cfg.ModelThreads)
	p.Offload_kqv, p.OpOffload = 0, 0
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	lc, err := llama.InitFromModel(g.model, p)
	if err != nil {
		return Result{}, err
	}
	defer llama.Free(lc)
	if err := checkBudget(n, g.cfg.ModelMaxOutputTokens, int(llama.NCtxSeq(lc))); err != nil {
		return Result{}, err
	}
	chain, err := g.sampler(grammar)
	if err != nil {
		return Result{}, err
	}
	defer llama.SamplerFree(chain)
	batchSize := int(llama.NBatch(lc))
	if batchSize < 1 {
		return Result{}, errors.New("invalid native batch size")
	}
	decode := func(t []llama.Token) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		code, err := llama.Decode(lc, llama.BatchGetOne(t))
		runtime.KeepAlive(t)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("llama_decode returned %d", code)
		}
		return ctx.Err()
	}
	prompt := make([]llama.Token, 0, n)
	for _, part := range parts {
		prompt = append(prompt, part...)
	}
	for len(prompt) != 0 {
		k := min(batchSize, len(prompt))
		if err := decode(prompt[:k]); err != nil {
			return Result{}, err
		}
		prompt = prompt[k:]
	}
	var text bytes.Buffer
	piece := make([]byte, 128)
	var next [1]llama.Token
	for i := 1; i <= g.cfg.ModelMaxOutputTokens; i++ {
		t := llama.SamplerSample(chain, lc, -1) // llama_sampler_sample also accepts t
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if t < 0 || t >= llama.Token(llama.VocabNTokens(g.vocab)) {
			return Result{}, errors.New("sampler returned invalid token")
		}
		if llama.VocabIsEOG(g.vocab, t) {
			if !utf8.Valid(text.Bytes()) || len(bytes.TrimSpace(text.Bytes())) == 0 {
				return Result{}, errors.New("empty or invalid UTF-8 generation")
			}
			return Result{Text: text.String(), PromptTokens: n, OutputTokens: i}, nil
		}
		size := llama.TokenToPiece(g.vocab, t, piece, 0, false)
		if size < 0 {
			piece = make([]byte, -int(size))
			size = llama.TokenToPiece(g.vocab, t, piece, 0, false)
		}
		if size < 0 || int(size) > len(piece) {
			return Result{}, errors.New("token detokenization failed")
		}
		text.Write(piece[:size])
		if i < g.cfg.ModelMaxOutputTokens {
			next[0] = t
			if err := decode(next[:]); err != nil {
				return Result{}, err
			}
		}
	}
	return Result{}, fmt.Errorf("%w: no EOG within %d output tokens", ErrBudget, g.cfg.ModelMaxOutputTokens)
}

func (g *Generator) sampler(grammar string) (llama.Sampler, error) {
	chain := llama.SamplerChainInit(llama.SamplerChainDefaultParams())
	if chain == 0 {
		return 0, errors.New("cannot create sampler chain")
	}
	add := func(s llama.Sampler) bool {
		if s == 0 {
			return false
		}
		llama.SamplerChainAdd(chain, s) // transfers ownership
		return true
	}
	ok := grammar == "" || add(llama.SamplerInitGrammar(g.vocab, grammar, "root"))
	ok = ok && add(llama.SamplerInitPenalties(llama.VocabNTokens(g.vocab), 64, float32(g.cfg.ModelRepeatPenalty), 0, 0)) && add(llama.SamplerInitTopK(int32(g.cfg.ModelTopK)))
	if g.cfg.ModelTemperature == 0 {
		ok = ok && add(llama.SamplerInitGreedy())
	} else {
		ok = ok && add(llama.SamplerInitTemp(float32(g.cfg.ModelTemperature))) && add(llama.SamplerInitDist(g.cfg.ModelSeed))
	}
	if !ok {
		llama.SamplerFree(chain)
		return 0, errors.New("failed to initialize requested sampler or grammar")
	}
	return chain, nil
}
