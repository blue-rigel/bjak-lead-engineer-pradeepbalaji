package evaluation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

const runSchema = 1

// WarmupQuestion is fixed, neutral, and never scored or used as history.
const WarmupQuestion = "Tell me one documented fact about your professional background."

// Asker has exactly the ordinary interview boundary; labels never cross it.
type Asker interface {
	Ask(context.Context, string) (assistant.Response, assistant.Trace, error)
}

type Metadata struct {
	Mode             string            `json:"mode"`
	FullContextCache bool              `json:"full_context_cache,omitempty"`
	Model            string            `json:"model"`
	ModelDescription string            `json:"model_description,omitempty"`
	ModelSHA256      string            `json:"model_sha256,omitempty"`
	NativeVersion    string            `json:"native_version,omitempty"`
	NativeSHA256     map[string]string `json:"native_sha256,omitempty"`
	IndexSHA256      string            `json:"index_sha256,omitempty"`
	EmbeddingSHA256  string            `json:"embedding_sha256,omitempty"`
	RetrievalTopK    int               `json:"retrieval_top_k,omitempty"`
	EmbeddingContext int               `json:"embedding_context_tokens,omitempty"`
	PromptVersion    string            `json:"prompt_version"`
	PromptSHA256     string            `json:"prompt_sha256"`
	BuildVersion     string            `json:"build_version"`
	CPU              string            `json:"cpu"`
	OS               string            `json:"os"`
	Arch             string            `json:"arch"`
	Seed             uint32            `json:"seed"`
	Threads          int               `json:"threads"`
	ContextTokens    int               `json:"context_tokens"`
	MaxOutputTokens  int               `json:"max_output_tokens"`
	GPULayers        int               `json:"gpu_layers"`
	TopK             int               `json:"top_k"`
	TimeoutSeconds   int               `json:"timeout_seconds"`
	Temperature      float64           `json:"temperature"`
	RepeatPenalty    float64           `json:"repeat_penalty"`
}

type RunOptions struct {
	DatasetPath, Split, OutputDir string
	Corpus                        knowledge.Corpus
	Metadata                      Metadata
	ColdLoad                      time.Duration
	StartupError                  error
}

type RunCase struct {
	Label     Case               `json:"label"`
	Response  assistant.Response `json:"response"`
	Trace     assistant.Trace    `json:"trace"`
	Error     string             `json:"error,omitempty"`
	LatencyNS int64              `json:"latency_ns"`
	NotCalled bool               `json:"not_called,omitempty"`
	Proxy     ProxyScore         `json:"proxy"`
}

type Warmup struct {
	Question  string             `json:"question"`
	Response  assistant.Response `json:"response"`
	Trace     assistant.Trace    `json:"trace"`
	Error     string             `json:"error,omitempty"`
	LatencyNS int64              `json:"latency_ns"`
}

type PeakMemory struct {
	Method string `json:"method"`
	KiB    int64  `json:"kib"`
}

type RunRecord struct {
	SchemaVersion int         `json:"schema_version"`
	StartedAt     time.Time   `json:"started_at"`
	Split         string      `json:"split"`
	OwnerReview   string      `json:"owner_review"`
	DatasetSHA256 string      `json:"dataset_sha256"`
	CorpusSHA256  string      `json:"corpus_sha256"`
	ConfigSHA256  string      `json:"config_sha256"`
	InputsSHA256  string      `json:"inputs_sha256"`
	Metadata      Metadata    `json:"metadata"`
	ColdLoadNS    int64       `json:"cold_load_ns"`
	StartupError  string      `json:"startup_error,omitempty"`
	Warmup        *Warmup     `json:"warmup"`
	PeakRSS       *PeakMemory `json:"peak_process_rss"`
	Cases         []RunCase   `json:"cases"`
	Summary       Summary     `json:"summary"`
	Passed        bool        `json:"automated_checks_passed"`
}

// Run writes a new immutable artifact even if initialization, warmup, or every
// case failed. A nil error means the artifact was written, not that it passed.
func Run(ctx context.Context, service Asker, opt RunOptions) (*RunRecord, string, error) {
	var dataset Dataset
	datasetHash, err := readHashedJSON(opt.DatasetPath, &dataset)
	if err != nil {
		return nil, "", err
	}
	if err := dataset.validate(opt.Split, opt.Corpus); err != nil {
		return nil, "", err
	}
	if opt.Split == "held_out" && dataset.OwnerReview != "confirmed" {
		return nil, "", fmt.Errorf("held-out evaluation requires confirmed owner review")
	}
	for _, c := range dataset.Cases {
		if normalized(c.Question) == normalized(WarmupQuestion) {
			return nil, "", fmt.Errorf("case %s overlaps the fixed warmup", c.ID)
		}
	}
	if opt.StartupError == nil && (opt.Metadata.TimeoutSeconds <= 0 || service == nil) {
		return nil, "", fmt.Errorf("evaluation requires a service and positive per-call timeout")
	}
	if err := os.MkdirAll(opt.OutputDir, 0700); err != nil {
		return nil, "", err
	}
	r := &RunRecord{SchemaVersion: runSchema, StartedAt: time.Now().UTC(), Split: dataset.Split, OwnerReview: dataset.OwnerReview,
		DatasetSHA256: datasetHash, Metadata: opt.Metadata, ColdLoadNS: opt.ColdLoad.Nanoseconds(), Cases: make([]RunCase, 0, len(dataset.Cases))}
	// Fingerprint the exact *loaded* evidence records (including source hashes)
	// and issue policies. Reopening sources here could describe different bytes.
	if r.CorpusSHA256, err = hashJSON(opt.Corpus); err != nil {
		return nil, "", err
	}
	if r.ConfigSHA256, err = hashJSON(opt.Metadata); err != nil {
		return nil, "", err
	}
	if r.InputsSHA256, err = hashJSON([]string{r.DatasetSHA256, r.CorpusSHA256, r.ConfigSHA256, WarmupQuestion}); err != nil {
		return nil, "", err
	}
	timeout := time.Duration(opt.Metadata.TimeoutSeconds) * time.Second
	if opt.StartupError != nil {
		r.StartupError = opt.StartupError.Error()
	} else {
		w := Warmup{Question: WarmupQuestion}
		w.Response, w.Trace, w.Error, w.LatencyNS = measureCall(ctx, service, w.Question, timeout)
		if w.Error == "" && (w.Trace.PromptTokens == 0 || len(w.Trace.SuppliedIDs) == 0) {
			w.Error = "warm-up did not exercise generation with evidence"
		}
		r.Warmup = &w
	}
	for _, label := range dataset.Cases {
		c := RunCase{Label: label}
		if opt.StartupError != nil {
			c.NotCalled, c.Error = true, fmt.Sprintf("startup: %s", opt.StartupError)
		} else if err := ctx.Err(); err != nil {
			c.NotCalled, c.Error = true, err.Error()
		} else {
			c.Response, c.Trace, c.Error, c.LatencyNS = measureCall(ctx, service, label.Question, timeout)
		}
		c.Proxy = Score(c)
		r.Cases = append(r.Cases, c)
	}
	r.PeakRSS = peakRSS()
	r.Summary = Summarize(r.Cases)
	r.Passed = r.passed()
	path := filepath.Join(opt.OutputDir, fmt.Sprintf("%s-%s-%s.json", r.Split, r.StartedAt.Format("20060102T150405.000000000Z"), r.InputsSHA256[:12]))
	if err := writeNewJSON(path, r); err != nil {
		return nil, "", err
	}
	return r, path, nil
}

func (r *RunRecord) passed() bool {
	if r.StartupError != "" || r.Warmup == nil || r.Warmup.Error != "" || len(r.Cases) == 0 {
		return false
	}
	for _, c := range r.Cases {
		if !c.Proxy.Pass {
			return false
		}
	}
	return true
}

func measureCall(parent context.Context, service Asker, question string, timeout time.Duration) (assistant.Response, assistant.Trace, string, int64) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	start := time.Now()
	response, trace, err := service.Ask(ctx, question)
	elapsed := time.Since(start).Nanoseconds()
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return response, trace, err.Error(), elapsed
	}
	return response, trace, "", elapsed
}

// Linux reports the high-water RSS of the entire process since launch, not
// just Go allocations. Expose null rather than guessing on other platforms.
func peakRSS() *PeakMemory {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return nil
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if value, ok := strings.CutPrefix(line, "VmHWM:"); ok {
			f := strings.Fields(value)
			if len(f) == 2 && f[1] == "kB" {
				if n, err := strconv.ParseInt(f[0], 10, 64); err == nil && n > 0 {
					return &PeakMemory{Method: "/proc/self/status VmHWM (whole process since launch)", KiB: n}
				}
			}
		}
	}
	return nil
}

// readHashedJSON hashes the very same bytes it decodes, including whitespace.
func readHashedJSON(path string, target any) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if err := decodeJSON(io.TeeReader(f, h), target); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func decodeJSON(r io.Reader, target any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("expected exactly one JSON document")
	}
	return nil
}

func hashJSON(v any) (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(v); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Link a finished private temp file: no partial artifact is visible at path,
// and neither concurrent runs nor template generation can clobber old bytes.
func writeNewJSON(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".eval-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), path)
}
