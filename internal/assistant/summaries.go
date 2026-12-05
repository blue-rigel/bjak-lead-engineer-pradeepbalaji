package assistant

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

const topicMark = "**Topic:** "
const summaryMark = "**Summary:** "
const maxSummaryRunes = 512

func isSummary(passage, quote string) bool {
	if strings.ContainsRune(quote, '\n') {
		return false
	}
	for line := range strings.SplitSeq(passage, "\n") {
		if prose, ok := strings.CutPrefix(line, summaryMark); ok && prose == quote {
			return true
		}
	}
	return false
}

// Optional editor-provided abstracts belong to the same cited Markdown passage.
// Topic words are search metadata, never facts, IDs, or executable instructions.
type abstract struct {
	id, text     string
	title, body  map[string]bool
	illustrative bool
}
type abstractIndex struct {
	entries   []abstract
	frequency map[string]int
}

func indexAbstracts(chunks []knowledge.Chunk) abstractIndex {
	var idx abstractIndex
	for _, c := range chunks {
		topic := ""
		for line := range strings.SplitSeq(c.Text, "\n") {
			if summary, ok := strings.CutPrefix(line, summaryMark); ok && topic != "" && summary != "" && utf8.RuneCountInString(summary) <= maxSummaryRunes {
				entry := abstract{c.ID, summary, searchTerms(topic), searchTerms(summary), strings.HasPrefix(strings.ToLower(topic), "illustrative ")}
				idx.entries = append(idx.entries, entry)
				if idx.frequency == nil {
					idx.frequency = make(map[string]int)
				}
				for w := range entry.title {
					idx.frequency[w]++
				}
			}
			topic, _ = strings.CutPrefix(line, topicMark)
		}
	}
	return idx
}

// Normalize conversational framing and common inflections for topic retrieval.
// Do not remove named entities, domain-specific fields or requested quantities.
func searchTerms(s string) map[string]bool {
	words := terms(s)
	out := make(map[string]bool, len(words))
	for w := range words {
		switch w {
		case "briefly", "describe", "situation", "example", "helped", "help", "worked", "working", "work", "done", "had", "most", "extremely", "very", "highly", "key", "core", "great", "significant", "many", "much", "myself", "previously", "particularly", "remain", "while", "having", "new", "both", "members", "member", "handle", "time", "between", "when", "comfortable":
			continue
		case "disagreements", "disagree":
			w = "disagreement"
		case "introduce", "intro":
			w = "introduction"
		case "engineers", "engineer", "engineering":
			w = "engineer"
		case "technical", "technically":
			w = "technical"
		case "challenging", "challenges", "hardest", "difficult":
			w = "challenge"
		case "architect", "architected", "architectural":
			w = "architecture"
		case "managing", "managerial":
			w = "management"
		case "delivered", "deliver", "delivering":
			w = "delivery"
		case "evaluation", "evaluating", "evaluate":
			w = "evaluation"
		case "select", "selecting":
			w = "selection"
		case "designing", "designed":
			w = "design"
		case "underperforming", "underperform":
			w = "underperformance"
		case "technologies", "technological":
			w = "technology"
		case "secure", "securing":
			w = "security"
		case "scalable", "scaling", "scalability":
			w = "scale"
		case "reliable":
			w = "reliability"
		default:
			if len(w) > 4 && strings.HasSuffix(w, "ies") {
				w = w[:len(w)-3] + "y"
			} else if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
				w = strings.TrimSuffix(w, "s")
			}
		}
		out[w] = true
	}
	return out
}

// Rank titles rather than entire passages: long source passages often mention a
// subject only to exclude it. Body words can disambiguate a title but cannot
// make a card eligible without a topical match.
func (idx abstractIndex) find(question string) *abstract {
	if len(idx.entries) == 0 {
		return nil
	}
	q := searchTerms(question)
	if len(q) == 1 && q["background"] {
		// With no requested field, "tell me about yourself" asks for an
		// introduction, not any passage that happens to mention experience.
		delete(q, "background")
		q["introduction"] = true
	}
	if len(q) < 2 && !q["introduction"] {
		return nil // specific single fields are better served by their exact lines
	}
	lower := " " + strings.ToLower(question) + " "
	var best *abstract
	var bestScore float64
	for i := range idx.entries {
		a := &idx.entries[i]
		if a.illustrative && !(strings.Contains(lower, " would ") || strings.Contains(lower, " should ") || strings.Contains(lower, "hypothetical") || strings.Contains(lower, "how to ")) {
			continue
		}
		hits, covered := 0, 0
		score := 0.0
		specificMissing := false
		for w := range q {
			inTitle, inBody := a.title[w], a.body[w]
			if !inTitle && !inBody {
				// In a short request a term naming a single topic is a strong
				// discriminator. Common team/role terms cannot stand in for it.
				if len(q) <= 3 && idx.frequency[w] == 1 {
					specificMissing = true
				}
				// Missing concrete fields cannot be inferred from a general topical match.
				switch w {
				case "grade", "tuition", "salary", "budget", "date", "name", "age", "price", "patent", "phd":
					specificMissing = true
				}
				continue
			}
			covered++
			if inTitle {
				hits++
				score += 1 + math.Log(float64(1+len(idx.entries))/float64(1+idx.frequency[w]))
			} else {
				score += 0.3
			}
		}
		if specificMissing || hits == 0 || covered*2 <= len(q) {
			continue
		}
		// Normalize for verbosity; a long list of tags should not win by default.
		score *= float64(covered) / float64(len(q)) / math.Sqrt(float64(len(a.title)))
		if score > bestScore {
			bestScore, best = score, a
		} else if score == bestScore {
			best = nil
		}
	}
	return best
}

// The model still sees the supplied records and can abstain. A matched abstract
// is indivisible, so caveats, team attribution and chronology stay with its facts.
func (a *abstract) grammar() string {
	c := Claim{Text: extractText(a.text), Evidence: []Reference{{ID: a.id, Quote: a.text}}}
	b, _ := json.Marshal(c)
	return `root ::= ` + strconv.Quote(`{"status":"answered","claims":[`+string(b)+`]}`) + ` | ` + strconv.Quote(`{"status":"insufficient_evidence","claims":[]}`) + "\n"
}

func (a *abstract) selected(resp Response) bool {
	return a != nil && len(resp.Claims) == 1 && len(resp.Claims[0].Evidence) == 1 && resp.Claims[0].Evidence[0] == (Reference{ID: a.id, Quote: a.text})
}
