package assistant

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

//go:embed prompt.txt
var SystemPrompt string

//go:embed grammar.gbnf
var Grammar string

type Response struct {
	Status    string     `json:"status"`
	Answer    string     `json:"answer"`
	Claims    []Claim    `json:"claims"`
	Citations []Citation `json:"citations"`
}

type Claim struct {
	Text     string      `json:"text"`
	Evidence []Reference `json:"evidence"`
}

type Reference struct {
	ID    string `json:"id"`
	Quote string `json:"quote"`
}

type Citation struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Section string `json:"section"`
	Excerpt string `json:"excerpt"`
}

// Trace is for offline diagnostics, never part of the user-facing response.
type Trace struct {
	Ranked              []RankedEvidence `json:"ranked,omitempty"`
	Scope               string           `json:"scope,omitempty"`
	ScopePromptTokens   int              `json:"scope_prompt_tokens,omitempty"`
	ScopeOutputTokens   int              `json:"scope_output_tokens,omitempty"`
	WeakEvidence        bool             `json:"weak_evidence,omitempty"`
	SuppliedIDs         []string         `json:"supplied_ids"`
	Raw                 string           `json:"raw"`
	PromptTokens        int              `json:"prompt_tokens"`
	CachedPrefixTokens  int              `json:"cached_prefix_tokens,omitempty"`
	PrefixSnapshotBytes int              `json:"prefix_snapshot_bytes,omitempty"`
	OutputTokens        int              `json:"output_tokens"`
	Validation          Validation       `json:"validation"`
}

type Validation struct {
	ProposedReferences int  `json:"proposed_references"`
	ValidReferences    int  `json:"valid_references"`
	MissingCitation    bool `json:"missing_citation"`
	InvalidCitation    bool `json:"invalid_citation"`
	Undecodable        bool `json:"undecodable"`
}

// Model statuses have fixed text; operational failures are never knowledge refusals.
func refusal(status string) Response {
	var answer string
	switch status {
	case "insufficient_evidence":
		answer = "I don't have enough data to answer that question."
	case "clarification_required":
		answer = "Which part of my experience would you like me to talk about?"
	case "conflicting_evidence":
		answer = "My records disagree on that point, so I can't give you a reliable answer."
	case "out_of_scope":
		answer = "I can talk about my work and professional background, but not that topic."
	case "unavailable":
		answer = "The chat is currently unavailable."
	case "inference_timeout":
		answer = "I couldn’t finish answering before the deadline."
	case "inference_cancelled":
		answer = "The request was cancelled before an answer was ready."
	case "context_limit":
		answer = "The complete evidence and question do not fit within the assistant's context limit."
	default:
		status = "inference_failed"
		answer = "I couldn't put together a supported answer from my records."
	}
	return Response{Status: status, Answer: answer, Claims: []Claim{}, Citations: []Citation{}}
}

const (
	maxOutputBytes = 64 << 10
	maxClaims      = 3
	maxTextRunes   = 320
	maxIDBytes     = 96 // canonical knowledge IDs are ASCII
)

var errInvalidOutput = errors.New("model output failed evidence or schema validation")

// A typed struct decoder would accept duplicate fields and case-insensitive
// key matches. Read tokens instead, requiring exactly the named fields in any
// order. Skip ill-typed values without losing subsequent reference proposals.
type wireReader struct {
	d      *json.Decoder
	raw    string
	err    error // syntax or truncated input
	faults int   // well-formed JSON outside the application schema
}

func (r *wireReader) next() json.Token {
	if r.err != nil {
		return nil
	}
	var t json.Token
	t, r.err = r.d.Token()
	return t
}

func (r *wireReader) skip(t json.Token) {
	if t != json.Delim('[') && t != json.Delim('{') {
		return
	}
	for depth := 1; depth > 0 && r.err == nil; {
		switch r.next() {
		case json.Delim('['), json.Delim('{'):
			depth++
		case json.Delim(']'), json.Delim('}'):
			depth--
		}
	}
}

func (r *wireReader) open(delim json.Delim) bool {
	t := r.next()
	if t == delim {
		return true
	}
	r.faults++
	r.skip(t)
	return false
}

func (r *wireReader) object(k1 string, f1 func(), k2 string, f2 func()) {
	if !r.open('{') {
		return
	}
	var n1, n2 int
	for r.err == nil && r.d.More() {
		switch r.next() {
		case k1:
			n1++
			f1()
		case k2:
			n2++
			f2()
		default:
			r.faults++
			r.skip(r.next())
		}
	}
	r.next() // closing delimiter, or decoder error
	if n1 != 1 || n2 != 1 {
		r.faults++
	}
}

func (r *wireReader) array(item func()) (n int) {
	if !r.open('[') {
		return 0
	}
	for r.err == nil && r.d.More() {
		item()
		n++
	}
	r.next()
	return n
}

func (r *wireReader) str() string {
	start := r.d.InputOffset()
	t := r.next()
	s, ok := t.(string)
	if !ok {
		r.faults++
		r.skip(t)
	} else if strings.ContainsRune(s, utf8.RuneError) && !pairedSurrogates(r.raw[start:r.d.InputOffset()]) {
		// encoding/json silently replaces lone surrogate escapes with U+FFFD;
		// that replacement must not accidentally match a real evidence quote.
		r.faults++
	}
	return s
}

// Called on a lexically valid JSON string token only (possibly prefixed by ":").
func pairedSurrogates(s string) bool {
	for {
		i := strings.IndexByte(s, '\\')
		if i < 0 {
			return true
		}
		if s[i+1] != 'u' {
			s = s[i+2:]
			continue
		}
		u, _ := strconv.ParseUint(s[i+2:i+6], 16, 16)
		s = s[i+6:]
		if u < 0xd800 || u > 0xdfff {
			continue
		}
		if u >= 0xdc00 || len(s) < 6 || !strings.HasPrefix(s, `\u`) {
			return false
		}
		v, _ := strconv.ParseUint(s[2:6], 16, 16)
		if v < 0xdc00 || v > 0xdfff {
			return false
		}
		s = s[6:]
	}
}

type proposalReader struct {
	wireReader
	supplied []knowledge.Chunk
	out      Response
	checks   Validation
}

func (p *proposalReader) reference() (Reference, *knowledge.Chunk) {
	p.checks.ProposedReferences++
	before := p.faults
	var ref Reference
	p.object("id", func() { ref.ID = p.str() }, "quote", func() { ref.Quote = p.str() })
	if p.faults == before && ref.ID != "" && strings.TrimSpace(ref.Quote) != "" {
		for i := range p.supplied {
			c := &p.supplied[i]
			if c.ID != ref.ID {
				continue
			}
			if strings.Contains(c.Text, ref.Quote) {
				p.checks.ValidReferences++
				size := utf8.RuneCountInString(ref.Quote)
				if len(ref.ID) > maxIDBytes || (size > maxTextRunes && (size > maxSummaryRunes || !isSummary(c.Text, ref.Quote))) {
					p.faults++
				}
				return ref, c
			}
			break
		}
	}
	p.checks.InvalidCitation = true
	return ref, nil
}

func (p *proposalReader) claim() {
	var claim Claim
	var origin *knowledge.Chunk
	var count int
	p.object("text", func() { claim.Text = p.str() }, "evidence", func() {
		count += p.array(func() {
			ref, c := p.reference()
			if c == nil || len(p.out.Claims) >= maxClaims || origin != nil {
				return
			}
			origin = c
			claim.Evidence = append(claim.Evidence, ref)
			if !slices.ContainsFunc(p.out.Citations, func(c Citation) bool { return c.ID == ref.ID }) {
				p.out.Citations = append(p.out.Citations, Citation{ID: c.ID, Source: c.Source, Section: c.Section, Excerpt: c.Text})
			}
		})
	})
	if count == 0 {
		p.checks.MissingCitation = true
	}
	// Production selects one source-bound extract per claim. Never apply a
	// first-person attribution to arbitrary model text, even with a real quote.
	if count != 1 || origin == nil || strings.TrimSpace(claim.Text) == "" || claim.Text != extractText(claim.Evidence[0].Quote) {
		p.faults++
	} else if quote := claim.Evidence[0].Quote; isSummary(origin.Text, quote) {
		claim.Text = quote // the source already provides the complete user-facing wording
	} else {
		claim.Text = interviewClaim(claim.Evidence[0].Quote, origin.Source)
	}
	if len(p.out.Claims) < maxClaims {
		p.out.Claims = append(p.out.Claims, claim)
	}
}

// validate proves citation identity and exact quotation, not semantic entailment.
// Supplied chunk text already uses the loader's canonical LF line endings. Do
// not lowercase, trim or otherwise repair quotes before matching them.
func validate(raw string, supplied []knowledge.Chunk) (Response, Validation, error) {
	if len(raw) > maxOutputBytes || !utf8.ValidString(raw) || !strings.HasPrefix(strings.TrimLeft(raw, " \n\r\t"), "{") {
		return refusal("inference_failed"), Validation{Undecodable: true}, errInvalidOutput
	}
	p := proposalReader{
		wireReader: wireReader{d: json.NewDecoder(strings.NewReader(raw)), raw: raw},
		supplied:   supplied,
	}
	p.d.UseNumber() // skip even an out-of-range number in a malformed field
	var count int
	p.object("status", func() { p.out.Status = p.str() }, "claims", func() { count += p.array(p.claim) })
	if p.err != nil || p.next() != nil || p.err != io.EOF {
		// No single decoded object: don't count references in a partial prefix.
		return refusal("inference_failed"), Validation{Undecodable: true}, errInvalidOutput
	}
	v := p.checks
	v.MissingCitation = p.out.Status == "answered" && (v.MissingCitation || count == 0)
	if p.faults == 0 && !v.InvalidCitation && !v.MissingCitation {
		switch p.out.Status {
		case "answered":
			if count >= 1 && count <= maxClaims {
				p.out.Answer = joinClaims(p.out.Claims)
				return p.out, v, nil
			}
		case "insufficient_evidence", "clarification_required", "out_of_scope", "conflicting_evidence":
			if count == 0 {
				return refusal(p.out.Status), v, nil
			}
		}
	}
	return refusal("inference_failed"), v, errInvalidOutput
}

func joinClaims(claims []Claim) string {
	if len(claims) == 1 {
		return claims[0].Text
	}
	var answer strings.Builder
	for i, claim := range claims {
		if i > 0 {
			answer.WriteByte(' ')
		}
		answer.WriteString(claim.Text)
	}
	return answer.String()
}
