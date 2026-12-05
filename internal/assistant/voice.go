package assistant

import "strings"

// interviewClaim renders a selected excerpt, not the field-stripped claim text.
// Only the presentation changes; the caller retains quote for the citation.
func interviewClaim(quote, source string) string {
	text, bullet := strings.CutPrefix(quote, "- ")
	if source != "cv.md" && source != "interview-qa.md" {
		// An unknown narrator's "I" or "we" isn't the interviewee.
		return "“" + text + "” (" + source + ")"
	}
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
	unquoted := !strings.ContainsAny(text, "\"“”‘") && !strings.Contains(text, "’ ") && !strings.Contains(text, "' ")
	if complete && unquoted {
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
		// Keep a stated subject (including a third party) and its predicate
		// together. A project or team's outcome needn't become an "I" claim.
		for _, prefix := range []string{"The ", "It ", "These ", "This ", "Both "} {
			if strings.HasPrefix(text, prefix) {
				return text
			}
		}
		// Context before the speaker is part of the fact: conditions, dates
		// and collaborators shouldn't be dropped to get an "I" sentence.
		if !bullet && (strings.Contains(text, ", I ") || strings.Contains(text, ", we ")) {
			return text
		}
	}

	if source == "cv.md" && bullet && complete && unquoted && !strings.HasSuffix(text, "?") {
		verb, rest, _ := strings.Cut(text, " ")
		// Require a resume-style past action followed by an object. A bare
		// imperative ("Lead ..."), passive ("Led by ..."), or named subject
		// is not enough to assign the candidate credit.
		switch verb {
		case "Achieved", "Led", "Managed", "Built", "Designed", "Developed", "Mentored", "Delivered", "Directed", "Established", "Defined", "Owned", "Architected", "Implemented", "Drove":
			for _, object := range []string{"a ", "an ", "the ", "design and delivery of ", "technical excellence ", "technical direction "} {
				if strings.HasPrefix(rest, object) {
					return finishVoice("I " + strings.ToLower(verb) + " " + rest)
				}
			}
			// Quantified outcomes often start with a number rather than an
			// article ("99% uptime", "sub-2-second page load times").
			metric := strings.TrimPrefix(rest, "sub-")
			if verb == "Achieved" && len(metric) > 0 && metric[0] >= '0' && metric[0] <= '9' {
				return "I achieved " + rest
			}
		}
	}
	// Show an ambiguous fragment as a quotation, not as the speaker's
	// assertion. Its original list marker belongs in evidence, not in prose.
	return "“" + text + "”"
}

func finishVoice(s string) string {
	if strings.ContainsAny(s[len(s)-1:], ".!?;:") {
		return s
	}
	return s + "."
}
