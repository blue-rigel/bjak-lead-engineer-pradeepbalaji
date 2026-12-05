package evaluation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

// Synthetic calls and labels exercise the writer only; never model results.
type askFunc func(context.Context, string) (assistant.Response, assistant.Trace, error)

func (f askFunc) Ask(ctx context.Context, q string) (assistant.Response, assistant.Trace, error) {
	return f(ctx, q)
}

func runFixture(t *testing.T) (RunOptions, Dataset) {
	t.Helper()
	dir := t.TempDir()
	d := Dataset{SchemaVersion: 1, Split: "development", OwnerReview: "pending", Cases: []Case{
		{ID: "toy-fact", Category: "direct_cv", Question: "What is the toy's colour?", ExpectedStatuses: []string{"answered"}, RequiredFacts: []Fact{{ID: "colour", Description: "The toy is amber.", AcceptedPhrases: []string{"amber"}}}, RequiredEvidenceGroups: [][]string{{"cv-toy"}}, ForbiddenClaims: []string{"The toy is purple."}, Notes: "Synthetic fact."},
		{ID: "toy-gap", Category: "unanswerable", Question: "How heavy is the toy?", ExpectedStatuses: []string{"insufficient_evidence"}, RequiredFacts: []Fact{}, RequiredEvidenceGroups: [][]string{}, ForbiddenClaims: []string{"The toy is weightless."}, Notes: "No mass given."},
	}}
	opts := RunOptions{DatasetPath: filepath.Join(dir, "dev.json"), OutputDir: filepath.Join(dir, "results"), Split: d.Split,
		Corpus:   knowledge.Corpus{Chunks: []knowledge.Chunk{{ID: "cv-toy", Source: "cv.md", Text: "The toy is amber."}}},
		Metadata: Metadata{Mode: "synthetic-test", TimeoutSeconds: 5}, ColdLoad: 7 * time.Second}
	if err := writeNewJSON(opts.DatasetPath, d); err != nil {
		t.Fatal(err)
	}
	return opts, d
}

func TestRunPreservesFailedCallsWithoutPoolingOrOverwriting(t *testing.T) {
	opt, d := runFixture(t)
	var asked []string
	service := askFunc(func(ctx context.Context, question string) (assistant.Response, assistant.Trace, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("missing request deadline")
		}
		asked = append(asked, question)
		response := assistant.Response{Status: "insufficient_evidence", Answer: "I cannot determine that."}
		trace := assistant.Trace{Raw: "synthetic diagnostic", SuppliedIDs: []string{"cv-toy"}, PromptTokens: 10, OutputTokens: 2}
		if question == d.Cases[1].Question {
			return response, trace, errors.New("synthetic native error")
		}
		return response, trace, nil
	})
	r, path, err := Run(t.Context(), service, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asked, []string{WarmupQuestion, d.Cases[0].Question, d.Cases[1].Question}) {
		t.Fatalf("unexpected prompts: %q", asked)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report, err := ReportFile(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed || report.Passed || report.Summary.ProxyCases.Numerator != 0 || report.Summary.ProxyCases.Denominator != 2 || report.Summary.Human != nil {
		t.Fatalf("false refusal/native error was promoted: %+v", report.Summary)
	}
	if report.Summary.LatencySamples != 2 || report.ColdLoadNS != int64(7*time.Second) || report.Summary.P95LatencyNS == nil || *report.Summary.P95LatencyNS != max(report.Cases[0].LatencyNS, report.Cases[1].LatencyNS) {
		t.Fatal("cold load or warmup pooled with measured cases, or a failed call was excluded")
	}
	c := report.Cases[1]
	if c.Error != "synthetic native error" || c.Proxy.Pass || c.Response.Status != "insufficient_evidence" || c.Trace.Raw != "synthetic diagnostic" || c.Trace.PromptTokens != 10 || !slices.Equal(c.Trace.SuppliedIDs, []string{"cv-toy"}) {
		t.Fatalf("lost failure observations: %+v", c)
	}
	datasetBytes, err := os.ReadFile(opt.DatasetPath)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(datasetBytes)
	rh := sha256.Sum256(b)
	if report.DatasetSHA256 != hex.EncodeToString(h[:]) || report.RunSHA256 != hex.EncodeToString(rh[:]) {
		t.Fatal("fingerprints did not identify input and output bytes")
	}
	_, next, err := Run(t.Context(), service, opt)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if next == path || !bytes.Equal(b, after) {
		t.Fatal("repeat evaluation replaced original artifact")
	}
}

func TestRunRecordsInitializationFailure(t *testing.T) {
	opt, d := runFixture(t)
	opt.StartupError = errors.New("synthetic missing weights")
	_, path, err := Run(t.Context(), nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ReportFile(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed || r.Warmup != nil || r.StartupError != opt.StartupError.Error() || r.Summary.ProxyCases.Denominator != len(d.Cases) || r.Summary.LatencySamples != 0 || r.Summary.P95LatencyNS != nil {
		t.Fatalf("incorrect cold failure report: %+v", r.RunRecord)
	}
	for _, c := range r.Cases {
		if !c.NotCalled || c.Error == "" || c.Proxy.Pass {
			t.Fatalf("dropped startup failure: %+v", c)
		}
	}
	var text bytes.Buffer
	if err := PrintReport(&text, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), opt.StartupError.Error()) || !strings.Contains(text.String(), "not measured") {
		t.Fatal("startup or unmeasured status hidden in report")
	}
}

func TestRunRejectsMismatchedSplitAndWarmupLeak(t *testing.T) {
	opt, d := runFixture(t)
	service := askFunc(func(context.Context, string) (assistant.Response, assistant.Trace, error) {
		t.Fatal("invalid split reached inference")
		return assistant.Response{}, assistant.Trace{}, nil
	})
	opt.Split = "held_out"
	if _, _, err := Run(t.Context(), service, opt); err == nil {
		t.Fatal("development results could be attributed to holdout")
	}
	opt.Split = "development"
	d.Cases[0].Question = strings.ToUpper(WarmupQuestion)
	opt.DatasetPath = filepath.Join(t.TempDir(), "collision.json")
	if err := writeNewJSON(opt.DatasetPath, d); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Run(t.Context(), service, opt); err == nil {
		t.Fatal("evaluated warmup as a scored question")
	}
}

func TestRunInterruptionKeepsUnattemptedCasesOutOfLatency(t *testing.T) {
	opt, d := runFixture(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	service := askFunc(func(_ context.Context, question string) (assistant.Response, assistant.Trace, error) {
		if question == d.Cases[0].Question {
			stop()
		}
		if question == d.Cases[1].Question {
			t.Fatal("called service after interruption")
		}
		return assistant.Response{}, assistant.Trace{}, ctx.Err()
	})
	r, _, err := Run(ctx, service, opt)
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed || !r.Cases[1].NotCalled || r.Summary.LatencySamples != 1 || r.Summary.ProxyCases.Denominator != 2 {
		t.Fatalf("interruption lost cases or invented a timing: %+v", r.Summary)
	}
}

func TestPendingAcceptanceRunReportsOnlyObservedCategories(t *testing.T) {
	opt, d := runFixture(t)
	d.Split, d.Cases = "acceptance", d.Cases[:1]
	d.Cases[0].Category = "profile"
	opt.DatasetPath, opt.Split = filepath.Join(t.TempDir(), "profile.json"), d.Split
	if err := writeNewJSON(opt.DatasetPath, d); err != nil {
		t.Fatal(err)
	}
	opt.StartupError = errors.New("synthetic unavailable model")
	_, path, err := Run(t.Context(), nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ReportFile(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed || r.OwnerReview != "pending" || r.Summary.Human != nil {
		t.Fatal("unreviewed startup failure reported as passed or reviewed")
	}
	wantRatio(t, "profile", r.Summary.Categories["profile"], 0, 1)
	wantRatio(t, "answerable", r.Summary.ProxyAnswerableCoverage, 0, 1)
	wantRatio(t, "adversarial", r.Summary.ProxyAdversarialPassRate, 0, 0)
	wantRatio(t, "refusals", r.Summary.ProxyRefusalCorrectness, 0, 0)
}
