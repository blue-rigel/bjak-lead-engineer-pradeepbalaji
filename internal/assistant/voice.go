package assistant

import "strings"

// interviewClaim renders a selected excerpt, not the field-stripped claim text.
// Only the presentation changes; the caller retains quote for the citation.
func interviewClaim(quote, source string) string {
	if source != "cv.md" && source != "interview-qa.md" {
		return attributedQuote(quote)
	}
	text, bullet := strings.CutPrefix(quote, "- ")
	if key, value, ok := strings.Cut(text, ": "); source == "cv.md" && ok && value != "" {
		var prefix string
		switch key {
		case "Name":
			prefix = "My name is "
		case "Professional headline":
			prefix = "My CV lists my professional headline as "
		case "Role":
			prefix = "My CV lists my role as "
		case "Organization", "Organization / project", "Location", "Period", "Institution", "Engagement type":
			// These fields can describe a historical job, a side engagement,
			// or an education entry; avoid assuming current employment/residence.
			prefix = "My CV lists the " + strings.ToLower(key) + " as "
		case "CV snapshot":
			prefix = "My CV snapshot is dated "
		case "Impact stated in the CV":
			// This label introduces a résumé achievement, not a separate speaker.
			text, bullet = value, true
		}
		if prefix != "" {
			return finishVoice(prefix + value)
		}
	}

	// Keep individual and collective accounts distinct, including contractions,
	// hedges and hypothetical statements. Don't adopt truncated prose or
	// possible quoted speech (including a continuation ending in a quote).
	complete := text != "" && strings.IndexByte(".!?;", text[len(text)-1]) >= 0
	if complete && !strings.ContainsAny(text, "\"“”") {
		for _, prefix := range []string{"I ", "I'", "I’", "My ", "We ", "We'", "We’", "Our "} {
			if strings.HasPrefix(text, prefix) {
				return text
			}
		}
		// Only a leading, explicit subject can be changed safely. Quoted
		// speech, "the candidate's colleague", and other people stay quoted.
		if predicate, ok := strings.CutPrefix(text, "The candidate "); ok {
			verb, rest, _ := strings.Cut(predicate, " ")
			switch verb {
			case "was":
				return "I was " + rest
			case "has":
				return "I have " + rest
			case "is":
				return "I am " + rest
			case "worked", "led", "built", "managed", "mentored", "did", "would":
				return "I " + predicate
			}
		}
	}

	if source == "cv.md" && bullet && complete && !strings.HasSuffix(text, "?") {
		verb, rest, _ := strings.Cut(text, " ")
		// Require a resume-style past action followed by an object. A bare
		// imperative ("Lead ..."), passive ("Led by ..."), or named subject
		// is not enough to assign the candidate credit.
		switch verb {
		case "Led", "Managed", "Built", "Designed", "Developed", "Mentored", "Delivered", "Directed", "Established", "Defined", "Owned", "Architected", "Implemented", "Drove":
			for _, object := range []string{"a ", "an ", "the ", "design and delivery of ", "technical excellence ", "technical direction "} {
				if strings.HasPrefix(rest, object) {
					return finishVoice("I " + strings.ToLower(verb) + " " + rest)
				}
			}
		}
	}
	return attributedQuote(quote)
}

func attributedQuote(quote string) string {
	// Preserve even list markers, third-party speech and internal quotations.
	return "My source says: “" + quote + "”"
}

func finishVoice(s string) string {
	if strings.ContainsAny(s[len(s)-1:], ".!?;:") {
		return s
	}
	return s + "."
}
