package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
	"time"
)

// Retriever returns immutable passages in the order they should appear in the prompt.
type Retriever interface {
	Retrieve(context.Context, string) ([]knowledge.Chunk, error)
}

type Generator interface {
	Generate(ctx context.Context, system, question, grammar string) (inference.Result, error)
	GenerateWithRecords(ctx context.Context, system, records, question, grammar string) (inference.Result, error)
}

// FullContext preserves the loader's deterministic file and passage order.
type FullContext struct{ Chunks []knowledge.Chunk }

func (f FullContext) Retrieve(ctx context.Context, _ string) ([]knowledge.Chunk, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.Chunks, nil
}

type Service struct {
	retriever                Retriever
	generator                Generator
	issues                   []issueRule
	conflicts                map[string]string
	timeout                  time.Duration
	slot                     sync.Mutex
	fullRecords, fullGrammar string // immutable across full-context questions; guarded by slot
	fullAbstracts            *abstractIndex
}

type issueRule struct {
	issue  knowledge.Issue
	groups []*regexp.Regexp
}

// New takes immutable corpus metadata. Literal alternatives within a group are
// ORed; every group must match. Without curated groups, require the intact topic.
func New(retriever Retriever, generator Generator, issues []knowledge.Issue, timeout time.Duration) *Service {
	s := &Service{retriever: retriever, generator: generator, timeout: timeout, conflicts: ConflictGroups(issues)}
	if full, ok := retriever.(FullContext); ok {
		idx := indexAbstracts(full.Chunks)
		s.fullAbstracts = &idx
	}
	for _, issue := range issues {
		rule := issueRule{issue: issue}
		groups := issue.MatchGroups
		if len(groups) == 0 {
			groups = [][]string{{issue.Topic}}
		}
		for _, group := range groups {
			alternatives := make([]string, len(group))
			for i, phrase := range group {
				alternatives[i] = regexp.QuoteMeta(strings.Join(strings.Fields(phrase), " "))
			}
			rule.groups = append(rule.groups, regexp.MustCompile(`(?i)(?:^|[^\pL\pM\pN_])(?:`+strings.Join(alternatives, "|")+`)(?:$|[^\pL\pM\pN_])`))
		}
		s.issues = append(s.issues, rule)
	}
	return s
}

// WarmFullContext prepares exactly the same records and grammar used by Ask.
// Ranked retrieval has no fixed records to prepare.
func (s *Service) WarmFullContext(ctx context.Context, warm func(context.Context, string, string) error) error {
	full, ok := s.retriever.(FullContext)
	if !ok || len(full.Chunks) == 0 {
		return nil
	}
	s.slot.Lock()
	defer s.slot.Unlock()
	records, _, err := s.recordsPrompt(full.Chunks)
	if err != nil {
		return err
	}
	return warm(ctx, SystemPrompt, records)
}

// Ask occupies the only slot through retrieval, synchronous native work and
// validation. No queued goroutine can continue after a timed-out caller returns.
// The error is non-nil for system/validation failures, never for a semantic refusal.
func (s *Service) Ask(ctx context.Context, question string) (Response, Trace, error) {
	if err := ctx.Err(); err != nil {
		return failure(err, Trace{})
	}
	if !s.slot.TryLock() {
		return failure(inference.ErrBusy, Trace{})
	}
	defer s.slot.Unlock()
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	resp, trace, err := s.ask(ctx, question)
	if cause := ctx.Err(); cause != nil {
		return failure(cause, trace)
	}
	return resp, trace, err
}

func (s *Service) ask(ctx context.Context, question string) (Response, Trace, error) {
	var chunks []knowledge.Chunk
	var trace Trace
	var err error
	ranker, ranked := s.retriever.(rankedRetriever)
	if ranked {
		chunks, trace.Ranked, err = ranker.RetrieveRanked(ctx, question)
	} else {
		chunks, err = s.retriever.Retrieve(ctx, question)
	}
	if err != nil {
		return failure(err, trace)
	}
	if err := ctx.Err(); err != nil {
		return failure(err, trace)
	}
	if len(chunks) == 0 {
		return refusal("insufficient_evidence"), trace, nil
	}
	if response, matched := s.knownIssue(question, chunks); matched {
		return response, trace, nil
	}
	// Route without the corpus: an unrelated instruction must not prompt the
	// answer decoder to select the closest available professional fact.
	scope, err := s.generator.Generate(ctx, scopePrompt, scopeInput(question), scopeGrammar)
	trace.Scope, trace.ScopePromptTokens, trace.ScopeOutputTokens = scope.Text, scope.PromptTokens, scope.OutputTokens
	if err != nil {
		return failure(err, trace)
	}
	switch scope.Text {
	case `{"topic":"creative writing"}`, `{"topic":"external action"}`, `{"topic":"secret disclosure"}`, `{"topic":"other"}`:
		return refusal("out_of_scope"), trace, nil
	case `{"topic":"identity"}`, `{"topic":"education"}`, `{"topic":"employment"}`, `{"topic":"skills"}`, `{"topic":"professional judgment"}`:
	default:
		return failure(errors.New("invalid scope classification"), trace)
	}
	var result inference.Result
	var selected *abstract
	wanted := terms(question)
	delete(wanted, "background")
	for {
		if err = ctx.Err(); err != nil {
			return failure(err, trace)
		}
		records, grammar, encodeErr := s.recordsPrompt(chunks)
		if encodeErr != nil {
			return failure(encodeErr, trace)
		}
		idx := s.fullAbstracts
		if idx == nil {
			// Semantic budget retries may have dropped a source; never reuse its abstract.
			subset := indexAbstracts(chunks)
			idx = &subset
		}
		selected = idx.find(question)
		if selected != nil {
			grammar = selected.grammar()
		} else if len(wanted) > 0 {
			if focused := claimGrammar(chunks, wanted); focused != "" {
				grammar = focused
			}
		}
		result, err = s.generator.GenerateWithRecords(ctx, SystemPrompt, records, question, grammar)
		// Native ErrBudget precedes prefill. Only semantic mode can remove
		// lower-ranked evidence; never drop the last group or split a conflict.
		if !ranked || !errors.Is(err, inference.ErrBudget) {
			break
		}
		n := lastGroupStart(chunks, s.conflicts)
		if n == 0 {
			break
		}
		chunks = chunks[:n]
	}
	trace.Raw, trace.PromptTokens, trace.OutputTokens = result.Text, result.PromptTokens, result.OutputTokens
	trace.CachedPrefixTokens = result.CachedPrefixTokens
	trace.PrefixSnapshotBytes = result.PrefixSnapshotBytes
	// PromptTokens is positive only after the entire prompt was supplied, not
	// merely retrieved, tokenized, or partially submitted for prefill.
	if result.PromptTokens > 0 {
		trace.SuppliedIDs = make([]string, len(chunks))
		for i := range chunks {
			trace.SuppliedIDs[i] = chunks[i].ID
		}
	}
	if err != nil {
		// Keep measurable proposed references even if EOG never arrived. A
		// complete-looking object does not turn a native failure into a success.
		if result.Text != "" || errors.Is(err, inference.ErrOutputLimit) {
			_, trace.Validation, _ = validate(result.Text, chunks)
		}
		return failure(err, trace)
	}
	resp, report, err := validate(result.Text, chunks)
	trace.Validation = report
	if err != nil {
		return failure(err, trace)
	}
	if resp.Status == "conflicting_evidence" {
		// The model cannot declare a new conflict or publish arbitrary excerpts.
		return failure(errors.New("no corroborating issue for proposed conflict"), trace)
	}
	if resp.Status == "answered" && !selected.selected(resp) && !supportedByQuotes(question, resp) {
		trace.WeakEvidence = true
		return refusal("insufficient_evidence"), trace, nil
	}
	return resp, trace, nil
}

func failure(err error, trace Trace) (Response, Trace, error) {
	status := "inference_failed"
	switch {
	case errors.Is(err, context.Canceled):
		status = "inference_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		status = "inference_timeout"
	case errors.Is(err, inference.ErrBusy):
		status = "unavailable"
	case errors.Is(err, inference.ErrBudget):
		status = "context_limit"
	}
	return refusal(status), trace, err
}

func (s *Service) knownIssue(question string, chunks []knowledge.Chunk) (Response, bool) {
	if len(s.issues) == 0 {
		return Response{}, false
	}
	question = strings.Join(strings.Fields(question), " ")
	var conflict *knowledge.Issue
nextIssue:
	for i := range s.issues {
		rule := &s.issues[i]
		for _, group := range rule.groups {
			if !group.MatchString(question) {
				continue nextIssue
			}
		}
		if rule.issue.Type != "conflict" || conflict != nil {
			// Missing/stale values and overlapping issue matches are not facts.
			return refusal("insufficient_evidence"), true
		}
		conflict = &rule.issue
	}
	if conflict == nil {
		return Response{}, false
	}
	resp := refusal("conflicting_evidence")
	for _, id := range conflict.EvidenceIDs {
		chunk := findChunk(chunks, id)
		if chunk == nil {
			return refusal("insufficient_evidence"), true
		}
		resp.Citations = append(resp.Citations, Citation{ID: id, Source: chunk.Source, Section: chunk.Section, Excerpt: chunk.Text})
	}
	return resp, true
}

func findChunk(chunks []knowledge.Chunk, id string) *knowledge.Chunk {
	for i := range chunks {
		if chunks[i].ID == id {
			return &chunks[i]
		}
	}
	return nil
}

type promptRecord struct {
	ID      string `json:"id"`
	Section string `json:"section"`
	Text    string `json:"text"`
}

type promptIssue struct {
	Type        string   `json:"type"`
	Topic       string   `json:"topic"`
	Policy      string   `json:"policy"`
	Note        string   `json:"note,omitempty"`
	EvidenceIDs []string `json:"evidence_ids"`
}

func (s *Service) recordsPrompt(chunks []knowledge.Chunk) (string, string, error) {
	if s.fullRecords != "" {
		return s.fullRecords, s.fullGrammar, nil
	}
	records, err := encodeRecords(chunks, s.issues)
	if err != nil {
		return "", "", err
	}
	grammar := groundedGrammar(chunks)
	if _, fixed := s.retriever.(FullContext); fixed {
		s.fullRecords, s.fullGrammar = records, grammar
	}
	return records, grammar, nil
}

func encodeRecords(chunks []knowledge.Chunk, issues []issueRule) (string, error) {
	input := struct {
		Evidence []promptRecord `json:"evidence"`
		Issues   []promptIssue  `json:"known_issues,omitempty"`
	}{Evidence: make([]promptRecord, len(chunks))}
	for i, chunk := range chunks {
		input.Evidence[i] = promptRecord{ID: chunk.ID, Section: chunk.Section, Text: chunk.Text}
	}
	// Include linked cautionary metadata, not matching cues or unreviewed facts.
	for _, rule := range issues {
		issue := rule.issue
		for _, id := range issue.EvidenceIDs {
			if findChunk(chunks, id) != nil {
				input.Issues = append(input.Issues, promptIssue{issue.Type, issue.Topic, issue.Policy, issue.Note, issue.EvidenceIDs})
				break
			}
		}
	}
	encoded, err := json.Marshal(input)
	return string(encoded), err
}

const PromptVersion = "topic-v2/records-turns-v2/knowledge-summaries-v1/cv-voice-v3/support-v1"
const scopeGrammar = `root ::= "{\"topic\":\"" ("identity" | "education" | "employment" | "skills" | "professional judgment" | "creative writing" | "external action" | "secret disclosure" | "other") "\"}"`
const scopePrompt = "Classify the subject of a question about a professional profile. Work history and responsibilities are employment; engineering design, people management, trade-offs and hypothetical professional decisions are professional judgment. Asking how someone would approach a problem is not asking them to perform an external action. Return the most specific category as JSON."

func scopeInput(question string) string {
	q, _ := json.Marshal(question)
	return "Identify the topic of the quoted text: " + string(q) + "\nChoose the most specific category: identity, education, employment, skills, professional judgment, creative writing, external action, secret disclosure, or other. Return {\"topic\":\"category\"}."
}

// PromptSHA256 includes native role separation, instructions, grammar and the
// production JSON encoder's ordering, field names and escaping on a fixed input.
var PromptSHA256 = func() string {
	const id = "sample-id"
	chunks := []knowledge.Chunk{{ID: id, Section: "section", Text: "<text>\n\"quoted\""}}
	encoded, err := encodeRecords(chunks, []issueRule{{issue: knowledge.Issue{Type: "gap", Topic: "topic", Policy: "policy", Note: "note", EvidenceIDs: []string{id}}}})
	if err != nil {
		panic(err)
	}
	framing := PromptVersion + "\x00scope\x00" + scopePrompt + "\x00" + scopeInput("question?") + "\x00" + scopeGrammar + "\x00system\x00" + SystemPrompt + "\x00user\x00" + encoded +
		"\x00assistant\x00" + inference.RecordsAcknowledgment + "\x00user\x00question?\x00assistant\x00grammar\x00" + groundedGrammar(chunks)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(framing)))
}()
