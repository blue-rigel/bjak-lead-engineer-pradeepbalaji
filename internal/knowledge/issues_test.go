package knowledge

import (
	"reflect"
	"strings"
	"testing"
)

// All issue records and evidence identifiers below are synthetic test fixtures.
const syntheticGap = `{"id":"synthetic-gap","type":"gap","topic":"Synthetic topic","policy":"Synthetic policy","evidence_ids":["synthetic-a"]}`

func TestParseIssuesFileOrder(t *testing.T) {
	conflict := strings.NewReplacer("synthetic-gap", "synthetic-conflict", `"gap"`, `"conflict"`, `"synthetic-a"]`, `"synthetic-b","synthetic-a"],"note":"Synthetic note"`).Replace(syntheticGap)
	stale := strings.Replace(strings.ReplaceAll(syntheticGap, "gap", "stale"), `"topic":`, `"match_groups":[["field","domain"],["duration"]],"topic":`, 1)
	got, err := parseIssues([]byte(`{"issues":[`+conflict+`,`+syntheticGap+`,`+stale+`]}`), map[string]struct{}{"synthetic-a": {}, "synthetic-b": {}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Issue{
		{ID: "synthetic-conflict", Type: "conflict", Topic: "Synthetic topic", Policy: "Synthetic policy", Note: "Synthetic note", EvidenceIDs: []string{"synthetic-b", "synthetic-a"}},
		{ID: "synthetic-gap", Type: "gap", Topic: "Synthetic topic", Policy: "Synthetic policy", EvidenceIDs: []string{"synthetic-a"}},
		{ID: "synthetic-stale", Type: "stale", Topic: "Synthetic topic", Policy: "Synthetic policy", EvidenceIDs: []string{"synthetic-a"}, MatchGroups: [][]string{{"field", "domain"}, {"duration"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v; want %#v", got, want)
	}
}

func TestParseIssuesRejectsInvalidInput(t *testing.T) {
	wrap := func(records string) string { return `{"issues":[` + records + `]}` }
	change := func(from, to string) string { return wrap(strings.Replace(syntheticGap, from, to, 1)) }
	for _, tc := range []struct{ name, raw, message string }{
		{"malformed", `{"issues":`, "issues document"},
		{"trailing value", wrap(syntheticGap) + `{}`, "issues document"},
		{"extra top-level field", `{"issues":[],"synthetic":true}`, "synthetic"},
		{"missing issues", `{}`, "nonempty array"},
		{"empty issues", wrap(""), "nonempty array"},
		{"wrong issues shape", `{"issues":{}}`, "array"},
		{"extra issue field", change(`"id":`, `"synthetic":1,"id":`), "unknown field"},
		{"wrong field case", change(`"topic"`, `"Topic"`), "unknown field"},
		{"invalid slug", change("synthetic-gap", "Synthetic--gap"), "slug"},
		{"duplicate id", wrap(syntheticGap + "," + syntheticGap), "duplicate issue id"},
		{"invalid type", change(`"gap"`, `"synthetic"`), "type"},
		{"blank topic", change("Synthetic topic", "  "), "topic"},
		{"missing policy", change(`"policy":"Synthetic policy",`, ""), "policy"},
		{"null note", change(`"id":`, `"note":null,"id":`), "note"},
		{"null groups", change(`"id":`, `"match_groups":null,"id":`), "match_groups"},
		{"broad single group", change(`"id":`, `"match_groups":[["field"]],"id":`), "match_groups"},
		{"empty group", change(`"id":`, `"match_groups":[["field"],[]],"id":`), "empty group"},
		{"blank phrase", change(`"id":`, `"match_groups":[["field"],["  "]],"id":`), "blank phrase"},
		{"wrong group type", change(`"id":`, `"match_groups":["field","duration"],"id":`), "match_groups"},
		{"empty refs", change(`"synthetic-a"`, ""), "nonempty"},
		{"wrong refs shape", change(`["synthetic-a"]`, `"synthetic-a"`), "array"},
		{"unknown ref", change("synthetic-a", "synthetic-b"), "unknown chunk"},
		{"duplicate refs", change(`"synthetic-a"`, `"synthetic-a","synthetic-a"`), "duplicate chunk"},
		{"one conflict ref", change(`"gap"`, `"conflict"`), "two distinct"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIssues([]byte(tc.raw), map[string]struct{}{"synthetic-a": {}})
			if err == nil || !strings.Contains(err.Error(), tc.message) || got != nil {
				t.Errorf("got (%v, %v); want nil and error containing %q", got, err, tc.message)
			}
		})
	}
}
