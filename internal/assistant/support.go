package assistant

import (
	"strings"
	"unicode"
)

// Treat relevance as a conservative veto, not a calibrated probability. Every
// specific question term must be covered, and every selected claim must relate
// to the question. Section titles can identify an employer/project but cannot
// supply a missing credential, grade or other requested field. Never search an
// entire cited passage to justify an unrelated selected line.
func supportedByQuotes(question string, resp Response) bool {
	wanted := terms(question)
	open := wanted["background"]
	delete(wanted, "background")
	if len(wanted) == 0 {
		return open
	}
	covered := make(map[string]bool, len(wanted))
	for _, claim := range resp.Claims {
		ref := claim.Evidence[0] // validate requires exactly one reference
		quote := terms(ref.Quote)
		if quote["master"] || quote["bachelor"] || quote["mba"] || quote["phd"] || quote["doctorate"] {
			quote["degree"] = true
		}
		var heading map[string]bool
		for _, c := range resp.Citations {
			if c.ID == ref.ID {
				heading = terms(c.Section)
				break
			}
		}
		related := false
		for term := range wanted {
			inQuote := quote[term]
			if !inQuote {
				switch term {
				case "name", "degree", "grade", "salary", "tuition":
					continue
				}
			}
			if inQuote || heading[term] {
				covered[term] = true
				related = true
			}
		}
		if !related {
			return false
		}
	}
	return len(covered) == len(wanted)
}

func terms(s string) map[string]bool {
	out := make(map[string]bool)
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) > 0 {
		switch words[0] {
		case "hi", "hey", "hello":
			// A salutation isn't a fact the cited passage needs to contain.
			words = words[1:]
			if len(words) > 0 && words[0] == "there" {
				words = words[1:]
			}
		}
	}
	for _, w := range words {
		switch w {
		case "s", "t", "a", "an", "the", "i", "me", "my", "you", "your", "yours", "we", "our", "is", "am", "are", "was", "were", "be", "been", "to", "of", "from", "in", "at", "on", "as", "by", "with", "for", "and", "or", "about", "it", "that", "this", "which", "what", "whats", "who", "how", "did", "do", "does", "have", "has", "had", "could", "can", "would", "please", "tell", "give", "share", "some", "any", "one", "fact", "documented", "professional", "exact", "earn", "earned", "hold", "held":
			continue
		case "yourself", "career", "experience":
			w = "background"
		case "qualifications", "qualification", "educational", "education", "degrees", "academic":
			w = "degree"
		case "gpa", "grades", "marks":
			w = "grade"
		case "developed", "develop", "built", "building":
			w = "build"
		case "managed", "manage", "manager", "management", "managing":
			w = "management"
		case "lead", "led", "leading", "leadership":
			w = "leadership"
		case "achievements", "achieved", "impact", "results", "improved":
			w = "impact"
		}
		out[w] = true
	}
	return out
}
