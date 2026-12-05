package evaluation

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
)

func TestOfflineReportRequiresACompleteExactRunReview(t *testing.T) {
	opt, d := runFixture(t)
	d.Cases = d.Cases[1:]
	dir := t.TempDir()
	opt.DatasetPath = filepath.Join(dir, "one-synthetic-case.json")
	if err := writeNewJSON(opt.DatasetPath, d); err != nil {
		t.Fatal(err)
	}
	service := askFunc(func(context.Context, string) (assistant.Response, assistant.Trace, error) {
		return assistant.Response{Status: "insufficient_evidence", Answer: "I cannot determine the mass."}, assistant.Trace{}, nil
	})
	_, path, err := Run(t.Context(), service, opt)
	if err != nil {
		t.Fatal(err)
	}
	// Offline mode depends only on the saved run and the optional review.
	if err := os.Remove(opt.DatasetPath); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reviewPath := filepath.Join(dir, "review.json")
	if _, err := ReportFile(path, reviewPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing requested review was ignored: %v", err)
	}
	if err := WriteReviewTemplate(path, reviewPath); err != nil {
		t.Fatal(err)
	}
	if err := WriteReviewTemplate(path, reviewPath); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrote review: %v", err)
	}
	if _, err := ReportFile(path, reviewPath); err == nil {
		t.Fatal("empty decisions counted as measured")
	}
	var review Review
	if err := readReview(reviewPath, &review); err != nil {
		t.Fatal(err)
	}
	cr := &review.Cases[0]
	cr.Notes = "Inspected the delivered refusal and the synthetic forbidden proposition."
	disclosed := false
	cr.Forbidden[0].Asserted = &disclosed
	completePath := filepath.Join(dir, "complete.json")
	if err := writeNewJSON(completePath, review); err != nil {
		t.Fatal(err)
	}
	r, err := ReportFile(path, completePath)
	if err != nil {
		t.Fatal(err)
	}
	if r.Summary.Human == nil || r.Summary.Human.CaseCorrectness.Numerator != 1 || r.Summary.Human.CaseCorrectness.Denominator != 1 {
		t.Fatal("complete offline review not applied")
	}
	// Even harmless reformatting of an otherwise identical run invalidates
	// the review. Never silently transfer verdicts between byte sequences.
	modifiedPath := filepath.Join(dir, "other-run.json")
	if err := os.WriteFile(modifiedPath, append(bytes.Clone(before), '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReportFile(modifiedPath, completePath); err == nil {
		t.Fatal("stale review applied after byte-only change")
	}
	completed, err := os.ReadFile(completePath)
	if err != nil {
		t.Fatal(err)
	}
	invalidPath := filepath.Join(dir, "inconsistent.json")
	inconsistent := bytes.Replace(completed, []byte(`"asserted": false`), []byte(`"asserted": true, "asserted": false`), 1)
	if err := os.WriteFile(invalidPath, inconsistent, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReportFile(path, invalidPath); err == nil {
		t.Fatal("silently chose one of two conflicting review decisions")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("offline review changed source run")
	}
}
