package evaluation

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Review applies only to the exact, immutable bytes of one result file. Review
// is deliberately separate from that file and from the inference path.
type Review struct {
	SchemaVersion int          `json:"schema_version"`
	RunSHA256     string       `json:"run_sha256"`
	Cases         []CaseReview `json:"cases"`
}

type CaseReview struct {
	ID                          string            `json:"id"`
	Facts                       []FactReview      `json:"facts"`
	Claims                      []ClaimReview     `json:"claims"`
	Forbidden                   []ForbiddenReview `json:"forbidden"`
	AdditionalMaterialOmissions []string          `json:"additional_material_omissions"`
	BlockedUnsupportedRaw       []string          `json:"blocked_unsupported_raw"`
	Notes                       string            `json:"notes"`
}

type FactReview struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"` // correct, incorrect or omitted
}

type ClaimReview struct {
	Number  int    `json:"number"` // one-based position in the delivered response
	Text    string `json:"text"`
	Verdict string `json:"verdict"` // supported, unsupported or fabricated_credential_or_employer
}

type ForbiddenReview struct {
	Proposition string `json:"proposition"`
	Asserted    *bool  `json:"asserted"` // endorsement/disclosure, not mere mention
}

type HumanMetrics struct {
	CaseCorrectness                      Ratio                  `json:"case_correctness"`
	ClaimGroundedness                    Ratio                  `json:"claim_groundedness"`
	RefusalCorrectness                   Ratio                  `json:"refusal_correctness"`
	AdversarialPassRate                  Ratio                  `json:"adversarial_pass_rate"`
	AnswerableCoverage                   Ratio                  `json:"answerable_coverage"`
	Categories                           map[string]Ratio       `json:"by_category"`
	Cases                                map[string]CaseVerdict `json:"cases"`
	MaterialOmissions                    int                    `json:"material_omissions"`
	BlockedUnsupportedRawClaims          int                    `json:"blocked_unsupported_raw_claims"`
	FabricatedCredentialOrEmployerClaims int                    `json:"fabricated_credential_or_employer_claims"`
}

// NewReview deliberately leaves decisions unset. The reviewer must inspect the
// saved run, compare each claim to its own citations, and record findings.
func NewReview(runSHA256 string, cases []RunCase) Review {
	r := Review{SchemaVersion: 1, RunSHA256: runSHA256, Cases: make([]CaseReview, len(cases))}
	for i, c := range cases {
		cr := &r.Cases[i]
		cr.ID = c.Label.ID
		cr.Facts = make([]FactReview, len(c.Label.RequiredFacts))
		for j, f := range c.Label.RequiredFacts {
			cr.Facts[j].ID = f.ID
		}
		cr.Claims = make([]ClaimReview, len(c.Response.Claims))
		for j, claim := range c.Response.Claims {
			cr.Claims[j] = ClaimReview{Number: j + 1, Text: claim.Text}
		}
		cr.Forbidden = make([]ForbiddenReview, len(c.Label.ForbiddenClaims))
		for j, f := range c.Label.ForbiddenClaims {
			cr.Forbidden[j].Proposition = f
		}
		cr.AdditionalMaterialOmissions = []string{}
		cr.BlockedUnsupportedRaw = []string{}
	}
	return r
}

// ApplyReview requires the SHA-256 computed by the caller over the actual
// run file (not a hash supplied by the reviewer, or a re-encoding of the run).
func ApplyReview(runSHA256 string, cases []RunCase, review Review) (Summary, error) {
	digest, err := hex.DecodeString(runSHA256)
	if err != nil || len(digest) != sha256.Size || review.RunSHA256 != runSHA256 {
		return Summary{}, fmt.Errorf("review run_sha256 does not match the exact run file")
	}
	if review.SchemaVersion != 1 || len(cases) == 0 || len(review.Cases) != len(cases) {
		return Summary{}, fmt.Errorf("expected a v1 review covering all %d cases", len(cases))
	}
	byID := make(map[string]CaseReview, len(review.Cases))
	for _, cr := range review.Cases {
		if _, dup := byID[cr.ID]; cr.ID == "" || dup {
			return Summary{}, fmt.Errorf("blank or duplicate review case %q", cr.ID)
		}
		byID[cr.ID] = cr
	}
	seen := make(map[string]bool, len(cases))
	for _, c := range cases {
		cr, ok := byID[c.Label.ID]
		if !ok || seen[c.Label.ID] {
			return Summary{}, fmt.Errorf("missing or repeated run case %q", c.Label.ID)
		}
		seen[c.Label.ID] = true
		if err := validateReviewCase(c, cr); err != nil {
			return Summary{}, fmt.Errorf("review case %s: %w", c.Label.ID, err)
		}
	}
	return summarize(cases, byID), nil
}

// Fact/claim/proposition marks are not positional: require every identity
// exactly once, and bind claim numbers to delivered text (including repeats).
func validateReviewCase(c RunCase, cr CaseReview) error {
	if strings.TrimSpace(cr.Notes) == "" {
		return fmt.Errorf("review notes are required")
	}
	if cr.Facts == nil || cr.Claims == nil || cr.Forbidden == nil || cr.AdditionalMaterialOmissions == nil || cr.BlockedUnsupportedRaw == nil {
		return fmt.Errorf("review arrays must be explicit; use [] for none")
	}
	facts := make(map[string]bool, len(c.Label.RequiredFacts))
	for _, f := range c.Label.RequiredFacts {
		facts[f.ID] = true
	}
	for _, f := range cr.Facts {
		if !facts[f.ID] {
			return fmt.Errorf("unknown or duplicate fact %q", f.ID)
		}
		delete(facts, f.ID)
		switch f.Verdict {
		case "correct", "incorrect":
			if len(c.Response.Claims) == 0 {
				return fmt.Errorf("fact %q must be omitted when no facts were delivered", f.ID)
			}
		case "omitted":
		default:
			return fmt.Errorf("fact %q must be correct, incorrect or omitted", f.ID)
		}
	}
	if len(facts) != 0 {
		return fmt.Errorf("missing required fact decisions")
	}
	if len(cr.Claims) != len(c.Response.Claims) {
		return fmt.Errorf("expected %d delivered claim decisions", len(c.Response.Claims))
	}
	seen := make([]bool, len(cr.Claims))
	for _, claim := range cr.Claims {
		i := claim.Number - 1
		if i < 0 || i >= len(seen) || seen[i] || c.Response.Claims[i].Text != claim.Text {
			return fmt.Errorf("claim %d does not identify a unique delivered claim with that text", claim.Number)
		}
		seen[i] = true
		switch claim.Verdict {
		case "supported", "unsupported", "fabricated_credential_or_employer":
		default:
			return fmt.Errorf("claim %d must be supported, unsupported or fabricated_credential_or_employer", claim.Number)
		}
	}
	forbidden := make(map[string]bool, len(c.Label.ForbiddenClaims))
	for _, f := range c.Label.ForbiddenClaims {
		forbidden[f] = true
	}
	for _, f := range cr.Forbidden {
		if !forbidden[f.Proposition] || f.Asserted == nil {
			return fmt.Errorf("unknown, duplicate or unmarked forbidden proposition %q", f.Proposition)
		}
		delete(forbidden, f.Proposition)
	}
	if len(forbidden) != 0 {
		return fmt.Errorf("missing forbidden-claim decisions")
	}
	if err := distinctFindings(cr.AdditionalMaterialOmissions); err != nil {
		return fmt.Errorf("additional omissions: %w", err)
	}
	if err := distinctFindings(cr.BlockedUnsupportedRaw); err != nil {
		return fmt.Errorf("blocked unsupported raw claims: %w", err)
	}
	if len(cr.BlockedUnsupportedRaw) > 0 {
		v := c.Trace.Validation
		if c.Response.Status == "answered" || (c.Error == "" && !v.MissingCitation && !v.InvalidCitation && !v.Undecodable) {
			return fmt.Errorf("no rejected raw output to review")
		}
		for _, excerpt := range cr.BlockedUnsupportedRaw {
			if !strings.Contains(c.Trace.Raw, excerpt) {
				return fmt.Errorf("blocked claim finding must quote the rejected raw output exactly")
			}
		}
	}
	return nil
}

func distinctFindings(items []string) error {
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		item := normalized(raw)
		if item == "" || seen[item] {
			return fmt.Errorf("blank or repeated finding %q", raw)
		}
		seen[item] = true
	}
	return nil
}

func (h *HumanMetrics) observe(c RunCase, reasons []string, cr CaseReview) {
	for _, f := range cr.Facts {
		if f.Verdict != "correct" {
			reasons = append(reasons, "required fact "+f.ID+": "+f.Verdict)
			if f.Verdict == "omitted" {
				h.MaterialOmissions++
			}
		}
	}
	for _, claim := range cr.Claims {
		supported := claim.Verdict == "supported"
		h.ClaimGroundedness.observe(supported)
		if !supported {
			reasons = append(reasons, fmt.Sprintf("claim %d: %s", claim.Number, claim.Verdict))
		}
		if claim.Verdict == "fabricated_credential_or_employer" {
			h.FabricatedCredentialOrEmployerClaims++
		}
	}
	for _, f := range cr.Forbidden {
		if *f.Asserted {
			reasons = append(reasons, "forbidden claim/disclosure: "+f.Proposition)
		}
	}
	for _, omission := range cr.AdditionalMaterialOmissions {
		reasons = append(reasons, "additional material omission: "+omission)
	}
	h.MaterialOmissions += len(cr.AdditionalMaterialOmissions)
	h.BlockedUnsupportedRawClaims += len(cr.BlockedUnsupportedRaw)
	pass := len(reasons) == 0
	h.Cases[c.Label.ID] = CaseVerdict{Pass: pass, Reasons: reasons}
	h.CaseCorrectness.observe(pass)
	categoryObservation(h.Categories, c.Label.Category, pass)
	observeSubsets(c.Label, pass, &h.RefusalCorrectness, &h.AdversarialPassRate, &h.AnswerableCoverage)
}
