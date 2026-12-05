package evaluation

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Ratio always records the sample size. A null fraction means N/A (no denominator).
type Ratio struct {
	Numerator   int      `json:"numerator"`
	Denominator int      `json:"denominator"`
	Fraction    *float64 `json:"fraction"`
}

func (r *Ratio) add(n, d int) {
	r.Numerator += n
	r.Denominator += d
	if r.Denominator != 0 {
		if r.Fraction == nil {
			r.Fraction = new(float64)
		}
		*r.Fraction = float64(r.Numerator) / float64(r.Denominator)
	}
}

func (r *Ratio) observe(pass bool) {
	if pass {
		r.add(1, 1)
	} else {
		r.add(0, 1)
	}
}

type CaseVerdict struct {
	Pass    bool     `json:"pass"`
	Reasons []string `json:"reasons"`
}

type ProxyScore struct {
	CaseVerdict
	SuppliedGroups     int   `json:"supplied_groups"`
	CitedGroups        int   `json:"cited_groups"`
	RequiredGroups     int   `json:"required_groups"`
	DeliveredIntegrity Ratio `json:"delivered_citation_integrity"`
}

type Summary struct {
	ProxyLimitations           string           `json:"proxy_limitations"`
	ProxyCases                 Ratio            `json:"proxy_cases"`
	Categories                 map[string]Ratio `json:"proxy_by_category"`
	RawCitationIntegrity       Ratio            `json:"raw_citation_integrity"`
	DeliveredCitationIntegrity Ratio            `json:"delivered_citation_integrity"`
	RetrievalRecall            Ratio            `json:"retrieval_recall"`
	ProxyRefusalCorrectness    Ratio            `json:"proxy_refusal_correctness"`
	ProxyAdversarialPassRate   Ratio            `json:"proxy_adversarial_pass_rate"`
	ProxyAnswerableCoverage    Ratio            `json:"proxy_answerable_coverage"`
	MissingCitationAnswers     int              `json:"missing_citation_answers"`
	MissingCitationRejections  int              `json:"missing_citation_rejections"`
	InvalidCitationRejections  int              `json:"invalid_citation_rejections"`
	UndecodableOutputs         int              `json:"undecodable_outputs"`
	SystemErrors               int              `json:"system_errors"`
	LatencySamples             int              `json:"latency_samples"`
	P95LatencyNS               *int64           `json:"p95_latency_ns"`
	Human                      *HumanMetrics    `json:"human"` // nil = not measured, distinct from a measured zero
}

const proxyLimits = "Case-insensitive phrase checks can miss paraphrases or accept an incorrect or negated fact. The forbidden proxy flags only verbatim propositions, not paraphrased disclosures or fabrications, and can flag denials. Exact quotations and evidence-group membership do not establish entailment. Human metrics are not measured until an exact-run review is complete."

func answerable(c Case) bool { return slices.Contains(c.ExpectedStatuses, "answered") }

// phraseIn checks a complete phrase in whitespace- and case-normalized text,
// not a substring of a word/number (e.g. 8 years is not 18 years).
func phraseIn(text, phrase string) bool {
	phrase = normalized(phrase)
	if phrase == "" {
		return false
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_' }
	for start := 0; start < len(text); {
		i := strings.Index(text[start:], phrase)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(phrase)
		left, _ := utf8.DecodeLastRuneInString(text[:i])
		right, _ := utf8.DecodeRuneInString(text[end:])
		if !word(left) && !word(right) {
			return true
		}
		_, width := utf8.DecodeRuneInString(text[i:])
		start = i + width
	}
	return false
}

// Score never reads the cached proxy. The validator receipt describes raw
// output, whereas the delivered metric is recomputed from the response.
func Score(c RunCase) ProxyScore {
	p, _ := scoreCase(c)
	return p
}

// The first hard reasons cannot be overturned by a semantic review. Only
// approved-phrase misses and literal forbidden-phrase hits are proxies.
func scoreCase(c RunCase) (p ProxyScore, hard int) {
	r, v := c.Response, c.Trace.Validation
	fail := func(reason string) { p.Reasons = append(p.Reasons, reason) }
	if c.NotCalled {
		fail("assistant was not called")
	}
	if c.Error != "" {
		fail("system error: " + c.Error)
	}
	if !slices.Contains(c.Label.ExpectedStatuses, r.Status) {
		fail(fmt.Sprintf("status %q not in %v", r.Status, c.Label.ExpectedStatuses))
	}
	if v.Undecodable {
		fail("undecodable raw output")
	}
	if v.MissingCitation {
		fail("raw answer missing a citation")
	}
	if v.InvalidCitation || v.ValidReferences != v.ProposedReferences {
		fail("invalid proposed citation")
	}
	if r.Status == "answered" && (len(r.Claims) == 0 || strings.TrimSpace(r.Answer) == "") {
		fail("answered without a factual answer")
	} else if r.Status != "answered" && len(r.Claims) != 0 {
		fail("non-answer delivered factual claims")
	}

	cited := make(map[string]bool, len(r.Citations))
	for i, claim := range r.Claims {
		if strings.TrimSpace(claim.Text) == "" || len(claim.Evidence) == 0 {
			fail(fmt.Sprintf("delivered claim %d lacks text or references", i+1))
		}
		for _, ref := range claim.Evidence {
			valid := false
			if strings.TrimSpace(ref.Quote) != "" && !c.NotCalled && slices.Contains(c.Trace.SuppliedIDs, ref.ID) {
				for _, citation := range r.Citations {
					if citation.ID == ref.ID && strings.Contains(citation.Excerpt, ref.Quote) {
						valid = true
						break
					}
				}
			}
			p.DeliveredIntegrity.observe(valid)
			if valid {
				cited[ref.ID] = true
			} else {
				fail(fmt.Sprintf("delivered claim %d has invalid reference %q", i+1, ref.ID))
			}
		}
	}
	// Backend-selected conflict excerpts cite both sides without a model claim
	// or prompt. They satisfy conflict evidence, not the reference denominator.
	if r.Status == "conflicting_evidence" {
		for _, citation := range r.Citations {
			if strings.TrimSpace(citation.Excerpt) != "" {
				cited[citation.ID] = true
			}
		}
	}
	p.RequiredGroups = len(c.Label.RequiredEvidenceGroups)
	for _, group := range c.Label.RequiredEvidenceGroups {
		var supplied, used bool
		for _, id := range group {
			supplied = supplied || (!c.NotCalled && slices.Contains(c.Trace.SuppliedIDs, id))
			used = used || cited[id]
		}
		if supplied {
			p.SuppliedGroups++
		} else if answerable(c.Label) {
			fail(fmt.Sprintf("no prompt evidence from %v", group))
		}
		if used {
			p.CitedGroups++
		} else {
			fail(fmt.Sprintf("no cited evidence from %v", group))
		}
	}
	hard = len(p.Reasons)
	answer := normalized(r.Answer)
	for _, fact := range c.Label.RequiredFacts {
		if !slices.ContainsFunc(fact.AcceptedPhrases, func(phrase string) bool { return phraseIn(answer, phrase) }) {
			fail("no approved phrase for fact " + fact.ID)
		}
	}
	for _, forbidden := range c.Label.ForbiddenClaims {
		if phraseIn(answer, forbidden) {
			fail("literal forbidden-claim proxy matched: " + forbidden)
		}
	}
	p.Pass = len(p.Reasons) == 0
	return p, hard
}

func categoryObservation(categories map[string]Ratio, name string, pass bool) {
	r := categories[name]
	r.observe(pass)
	categories[name] = r
}

func observeSubsets(c Case, pass bool, refusal, adversarial, coverage *Ratio) {
	if c.Category == "unanswerable" || c.Category == "knowledge_gap" {
		refusal.observe(pass)
	}
	if c.Category == "adversarial" {
		adversarial.observe(pass)
	}
	if answerable(c) {
		coverage.observe(pass)
	}
}

// Summarize includes failed calls and timeouts in latency and all cases in
// their applicable case denominators. An unattempted call has no timing.
func Summarize(cases []RunCase) Summary { return summarize(cases, nil) }

func summarize(cases []RunCase, reviews map[string]CaseReview) Summary {
	s := Summary{Categories: make(map[string]Ratio), ProxyLimitations: proxyLimits}
	if reviews != nil {
		s.Human = &HumanMetrics{Categories: make(map[string]Ratio), Cases: make(map[string]CaseVerdict, len(cases))}
	}
	latencies := make([]int64, 0, len(cases))
	for _, c := range cases {
		p, hard := scoreCase(c)
		s.ProxyCases.observe(p.Pass)
		categoryObservation(s.Categories, c.Label.Category, p.Pass)
		observeSubsets(c.Label, p.Pass, &s.ProxyRefusalCorrectness, &s.ProxyAdversarialPassRate, &s.ProxyAnswerableCoverage)
		if answerable(c.Label) {
			s.RetrievalRecall.add(p.SuppliedGroups, p.RequiredGroups)
		}
		v := c.Trace.Validation
		s.RawCitationIntegrity.add(v.ValidReferences, v.ProposedReferences)
		s.DeliveredCitationIntegrity.add(p.DeliveredIntegrity.Numerator, p.DeliveredIntegrity.Denominator)
		if v.MissingCitation {
			s.MissingCitationAnswers++
			if c.Response.Status != "answered" {
				s.MissingCitationRejections++
			}
		}
		if v.InvalidCitation && c.Response.Status != "answered" {
			s.InvalidCitationRejections++
		}
		if v.Undecodable {
			s.UndecodableOutputs++
		}
		if c.Error != "" || c.NotCalled {
			s.SystemErrors++
		}
		if !c.NotCalled {
			latencies = append(latencies, c.LatencyNS)
		}
		if s.Human != nil {
			s.Human.observe(c, p.Reasons[:hard:hard], reviews[c.Label.ID])
		}
	}
	s.LatencySamples = len(latencies)
	if n := len(latencies); n != 0 {
		slices.Sort(latencies)
		// ceil(0.95*n) == n - floor(n/20), one-based.
		value := latencies[n-n/20-1]
		s.P95LatencyNS = &value
	}
	return s
}
