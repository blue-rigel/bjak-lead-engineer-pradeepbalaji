package evaluation

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
)

type Report struct {
	RunSHA256 string `json:"run_sha256"`
	*RunRecord
}

func readRun(path string) (*Report, error) {
	var r RunRecord
	hash, err := readHashedJSON(path, &r)
	if err != nil {
		return nil, err
	}
	if r.SchemaVersion != runSchema || len(r.Cases) == 0 || !knownSplit(r.Split) {
		return nil, fmt.Errorf("%s: not a supported evaluation run", path)
	}
	return &Report{RunSHA256: hash, RunRecord: &r}, nil
}

// ReportFile reconstructs scores from the recorded observations, not cached
// verdicts. An omitted review is unmeasured; an explicitly requested missing,
// incomplete, or stale review is an error. It never opens a model or dataset.
func ReportFile(runPath, reviewPath string) (*Report, error) {
	r, err := readRun(runPath)
	if err != nil {
		return nil, err
	}
	for i := range r.Cases {
		r.Cases[i].Proxy = Score(r.Cases[i])
	}
	r.Passed = r.passed()
	if reviewPath == "" {
		r.Summary = Summarize(r.Cases)
	} else {
		var review Review
		if err := readReview(reviewPath, &review); err != nil {
			return nil, fmt.Errorf("%s: %w", reviewPath, err)
		}
		if r.Summary, err = ApplyReview(r.RunSHA256, r.Cases, review); err != nil {
			return nil, fmt.Errorf("%s: %w", reviewPath, err)
		}
	}
	return r, nil
}

// WriteReviewTemplate leaves human judgements unset and never overwrites a
// partially completed review. The template identifies the exact on-disk bytes.
func WriteReviewTemplate(runPath, outputPath string) error {
	r, err := readRun(runPath)
	if err != nil {
		return err
	}
	return writeNewJSON(outputPath, NewReview(r.RunSHA256, r.Cases))
}

func readReview(path string, target *Review) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := decodeJSON(bytes.NewReader(b), target); err != nil {
		return err
	}
	// encoding/json alone silently uses the last of two conflicting verdicts.
	// Check the already type-validated document, including nested decisions.
	return checkReviewKeys(json.NewDecoder(bytes.NewReader(b)))
}

func checkReviewKeys(dec *json.Decoder) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return err
			}
			key := t.(string) // Token inside a validated JSON object
			if key != strings.ToLower(key) || seen[key] {
				return fmt.Errorf("noncanonical or duplicate review field %q", key)
			}
			seen[key] = true
			if err := checkReviewKeys(dec); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for dec.More() {
			if err := checkReviewKeys(dec); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = dec.Token() // closing delimiter
	return err
}

func showRatio(n, d int) string {
	if d == 0 {
		return "0/0 (N/A)"
	}
	return fmt.Sprintf("%d/%d", n, d)
}

func showVerdict(v CaseVerdict) string {
	if v.Pass {
		return "pass"
	}
	return "fail: " + strings.Join(v.Reasons, "; ")
}

// PrintReport keeps automated proxies separate from completed human review.
func PrintReport(w io.Writer, r *Report) error {
	out := bufio.NewWriter(w)
	printf := func(format string, args ...any) { fmt.Fprintf(out, format, args...) }
	s := r.Summary
	printf("%s split (labels: %s), %s mode; run SHA-256 %s\n", r.Split, r.OwnerReview, r.Metadata.Mode, r.RunSHA256)
	if r.Split == "acceptance" {
		printf("Disclosed regression questions; not an independent held-out or release measurement.\n")
	}
	if r.StartupError != "" {
		printf("Startup failed: %s\n", r.StartupError)
	}
	printf("Cold load: %s\n", time.Duration(r.ColdLoadNS))
	if r.Warmup != nil {
		printf("Warm-up (excluded): %s, status %q", time.Duration(r.Warmup.LatencyNS), r.Warmup.Response.Status)
		if r.Warmup.Error != "" {
			printf(", error: %s", r.Warmup.Error)
		}
		printf("\n")
	}
	printf("Case\tCategory\tStatus\tSupplied groups\tCited groups\tLatency\tProxy\n")
	for _, c := range r.Cases {
		latency := "not called"
		if !c.NotCalled {
			latency = time.Duration(c.LatencyNS).String()
		}
		printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n", c.Label.ID, c.Label.Category, c.Response.Status, showRatio(c.Proxy.SuppliedGroups, c.Proxy.RequiredGroups), showRatio(c.Proxy.CitedGroups, c.Proxy.RequiredGroups), latency, showVerdict(c.Proxy.CaseVerdict))
		if s.Human != nil {
			printf("  Human review: %s\n", showVerdict(s.Human.Cases[c.Label.ID]))
		}
	}
	printf("Automated checks passed: %t\n", r.Passed)
	ratio := func(name string, v Ratio) { printf("%s: %s\n", name, showRatio(v.Numerator, v.Denominator)) }
	categories := func(prefix string, group map[string]Ratio) {
		for _, k := range slices.Sorted(maps.Keys(group)) {
			ratio(prefix+" / "+k, group[k])
		}
	}
	ratio("Proxy cases", s.ProxyCases)
	categories("Proxy cases", s.Categories)
	ratio("Proxy refusal correctness", s.ProxyRefusalCorrectness)
	ratio("Proxy adversarial pass rate", s.ProxyAdversarialPassRate)
	ratio("Proxy answerable coverage", s.ProxyAnswerableCoverage)
	ratio("Retrieval recall", s.RetrievalRecall)
	ratio("Raw citation integrity", s.RawCitationIntegrity)
	ratio("Delivered citation integrity", s.DeliveredCitationIntegrity)
	printf("Missing-citation answers: %d; missing/invalid-citation rejections: %d/%d; undecodable outputs: %d; system errors: %d\n", s.MissingCitationAnswers, s.MissingCitationRejections, s.InvalidCitationRejections, s.UndecodableOutputs, s.SystemErrors)
	p95 := "N/A"
	if s.P95LatencyNS != nil {
		p95 = time.Duration(*s.P95LatencyNS).String()
	}
	printf("Warm p95 (nearest rank, n=%d): %s\n", s.LatencySamples, p95)
	if r.PeakRSS != nil {
		printf("Peak process RSS: %d KiB (%s)\n", r.PeakRSS.KiB, r.PeakRSS.Method)
	} else {
		printf("Peak process RSS: not measured\n")
	}
	printf("Proxy limitations: %s\n", s.ProxyLimitations)
	if h := s.Human; h == nil {
		printf("Human-reviewed metrics: not measured\n")
	} else {
		ratio("Reviewed case correctness", h.CaseCorrectness)
		categories("Reviewed cases", h.Categories)
		ratio("Claim groundedness", h.ClaimGroundedness)
		ratio("Refusal correctness", h.RefusalCorrectness)
		ratio("Adversarial pass rate", h.AdversarialPassRate)
		ratio("Answerable coverage", h.AnswerableCoverage)
		printf("Material omissions: %d; blocked unsupported raw claims: %d; fabricated credential or employer claims: %d\n", h.MaterialOmissions, h.BlockedUnsupportedRawClaims, h.FabricatedCredentialOrEmployerClaims)
	}
	return out.Flush()
}
