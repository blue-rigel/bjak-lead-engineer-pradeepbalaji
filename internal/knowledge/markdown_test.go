package knowledge

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const syntheticHeader = "# Synthetic fixture\n## Example section\n<!-- evidence-id: fixture-a -->\n"

func TestMarkdownProvenance(t *testing.T) {
	const source = "synthetic.md"
	const normalized = "\n# Synthetic document\n\n## What is the example?\n\n<!-- evidence-id: fixture-a -->\n\n  First synthetic line.  \nSecond synthetic line: café.\n \t\nAnother paragraph.\n\n## Other example\n<!-- evidence-id: fixture-b -->\nLast line."
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(normalized)))
	want := []Chunk{
		{ID: "fixture-a", Source: source, Section: "What is the example?", Text: "  First synthetic line.  \nSecond synthetic line: café.\n \t\nAnother paragraph.", StartLine: 8, EndLine: 11, SourceSHA256: digest},
		{ID: "fixture-b", Source: source, Section: "Other example", Text: "Last line.", StartLine: 15, EndLine: 15, SourceSHA256: digest},
	}
	for _, raw := range []string{normalized, strings.ReplaceAll(normalized, "\n", "\r\n")} {
		got, err := parseMarkdown(source, []byte(raw))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("parseMarkdown() = %#v, %v; want %#v", got, err, want)
		}
	}
}

func TestMarkdownParagraphSplits(t *testing.T) {
	a := strings.Repeat("one ", 299)
	b := "two"
	c := strings.Repeat("three ", 300)
	d := "four"
	chunks, err := parseMarkdown("synthetic.md", []byte(syntheticHeader+a+"\n\n"+b+"\n\n"+c+"\n\n"+d+"\n"))
	if err != nil || len(chunks) != 3 {
		t.Fatalf("got %d chunks, %v; want 3", len(chunks), err)
	}
	for i, want := range []struct {
		id, text   string
		start, end int
	}{
		{"fixture-a", a + "\n\n" + b, 4, 6}, {"fixture-a-p2", c, 8, 8}, {"fixture-a-p3", d, 10, 10},
	} {
		g := chunks[i]
		if g.ID != want.id || g.Text != want.text || g.StartLine != want.start || g.EndLine != want.end || g.Section != "Example section" {
			t.Errorf("chunk %d: unexpected %s, %q, lines %d-%d, or text", i, g.ID, g.Section, g.StartLine, g.EndLine)
		}
	}
}

func TestMarkdownRejectsInvalidSources(t *testing.T) {
	const another = "\n## Another section\n<!-- evidence-id: fixture-a -->\nMore synthetic text."
	for name, raw := range map[string]string{
		"empty": "", "title only": "# Title", "empty title": "# \n" + syntheticHeader,
		"missing title":  strings.TrimPrefix(syntheticHeader, "# Synthetic fixture\n") + "Text",
		"repeated title": syntheticHeader + "Text\n# Second", "preamble": "# Title\nUnexpected\n" + syntheticHeader,
		"empty heading": syntheticHeader + "Text\n## ", "nested heading": syntheticHeader + "### Unsupported\nText",
		"fenced code": syntheticHeader + "```go\nfoo()\n```", "quote": syntheticHeader + "> quote",
		"missing marker": "# Title\n## Section\nBody", "unlabelled empty section": "# Title\n## Section\n" + another,
		"invalid slug":   strings.ReplaceAll(syntheticHeader, "fixture-a", "Fixture--A") + "Text",
		"broken comment": syntheticHeader + "Text\n<!-- evidence-id: extra", "inline comment": syntheticHeader + "text <!-- evidence-id: x -->",
		"repeated marker": syntheticHeader + "<!-- evidence-id: extra -->\nText", "duplicate id": syntheticHeader + "Text" + another,
		"blank": syntheticHeader + "  \n\t", "bracket templates": syntheticHeader + "[Owner-approved text goes here.]\n\n[Owner-verified addition.]",
		"draft notes": syntheticHeader + "TODO\n\nTBD.", "invalid encoding": syntheticHeader + "\xff", "bare CR": syntheticHeader + "A\rB",
		"long paragraph":   syntheticHeader + strings.Repeat("word ", 300) + "\nstill-same-paragraph",
		"suffix collision": syntheticHeader + strings.Repeat("word ", 300) + "\n\nmore" + strings.ReplaceAll(another, "fixture-a", "fixture-a-p2"),
	} {
		t.Run(name, func(t *testing.T) {
			chunks, err := parseMarkdown("synthetic.md", []byte(raw))
			if err == nil || !strings.Contains(err.Error(), "synthetic.md") || chunks != nil {
				t.Fatalf("got %d chunks and error %v; want source-specific rejection", len(chunks), err)
			}
		})
	}
}
