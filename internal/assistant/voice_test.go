package assistant

import (
	"strings"
	"testing"
)

func TestInterviewClaim(t *testing.T) {
	for _, tc := range []struct{ quote, want string }{
		{"Name: Ana Pérez", "My name is Ana Pérez."},
		{"Role: Operations Lead (acting)", "My CV lists my role as Operations Lead (acting)."},
		{"Period: May 2015 – Present (as of July 2016)", "My CV lists the period as May 2015 – Present (as of July 2016)."},
		{"- Location: Remote.", "My CV lists the location as Remote."},
		{"- Led a team that delivered the pilot, not the final rollout.", "I led a team that delivered the pilot, not the final rollout."},
		{"- Led design and delivery of the pilot with two colleagues.", "I led design and delivery of the pilot with two colleagues."},
		{"I might try a pilot;", "I might try a pilot;"},
		{"I’ve never managed that system.", "I’ve never managed that system."},
		{"- We built it together.", "We built it together."},
		{"My team did the implementation, not me.", "My team did the implementation, not me."},
		{"The candidate did not manage this team.", "I did not manage this team."},
		{"The candidate would consult both engineers first.", "I would consult both engineers first."},
		{"Impact stated in the CV: Built a small team.", "I built a small team."},
		{"- Achieved sub-2-second page load times via CDN, lazy loading, and query optimization, improving conversion rates by 35%.", "I achieved sub-2-second page load times via CDN, lazy loading, and query optimization, improving conversion rates by 35%."},
		{"The notes do not establish an exact duration.", "The notes do not establish an exact duration."},
		{"- The organization built the service.", "The organization built the service."},
		{"If a pilot were funded, we would test the design.", "If a pilot were funded, we would test the design."},
	} {
		if got := interviewClaim(tc.quote, "cv.md"); got != tc.want {
			t.Errorf("interviewClaim(%q) = %q, want %q", tc.quote, got, tc.want)
		}
	}
}

func TestInterviewClaimQuotesAmbiguousEvidence(t *testing.T) {
	for _, quote := range []string{
		"The candidate's colleague said, “I led that team.”",
		"- Lead a team by setting clear goals.",
		"- Led by the partner, the team delivered the pilot.",
		"- Led a full rollout?",
		"- Achieved by the vendor, the improvement was temporary.",
		"- Achieved 99% uptime?",
		"- Achieved the goal,” the director recalled.",
		"- Achieved the goal,’ the director recalled.",
		"Achieved sub-2-second page loads.",
		"- Company milestone: launched in two regions.",
		"I might propose the",
		"I made the changes,” the director recalled.",
	} {
		if got, want := interviewClaim(quote, "cv.md"), "“"+strings.TrimPrefix(quote, "- ")+"”"; got != want {
			t.Errorf("interviewClaim(%q) = %q, want %q", quote, got, want)
		}
	}
}

func TestInterviewClaimRespectsSourceOwnership(t *testing.T) {
	for _, quote := range []string{"- Managed a support team.", "Name: Another Person", "We delivered the rollout."} {
		if got, want := interviewClaim(quote, "review.md"), "“"+strings.TrimPrefix(quote, "- ")+"” (review.md)"; got != want {
			t.Errorf("outside source: got %q, want %q", got, want)
		}
	}
	const bullet = "- Led an assessment."
	if got, want := interviewClaim(bullet, "interview-qa.md"), "“Led an assessment.”"; got != want {
		t.Errorf("interview bullet: got %q, want %q", got, want)
	}
	const narrative = "Our team delivered the rollout."
	if got := interviewClaim(narrative, "interview-qa.md"); got != narrative {
		t.Errorf("team account: got %q, want %q", got, narrative)
	}
}
