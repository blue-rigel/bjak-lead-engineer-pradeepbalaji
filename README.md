# BJAK interview assistant

A planned local Go application for answering interview questions from an owner-reviewed CV and interview Q&A. Answers should cite their sources and say when the evidence is missing or contradictory.

Run `make test` with Go 1.27.4 to check configuration and knowledge ingestion. Tests use synthetic documents, not candidate records. No models or credentials are needed. `.env.example` lists the active settings; configuration reads the process environment, not `.env`. Full context (`RETRIEVAL_MODE=full`) is the only accepted mode.

Model setup, smoke tests, indexing, the HTTP server, and evaluation are pending. `test` is the only Make target implemented.

## Knowledge sources

`knowledge.Load(dir)` reads the owner-supplied October 2026 CV snapshot and the candidate-provided or CV-derived sections of the interview Q&A (`KNOWLEDGE_DIR` defaults to `./knowledge`). Draft hypothetical answers and the fictional interview fixture are excluded. See [`internal/knowledge/testdata/synthetic`](internal/knowledge/testdata/synthetic) for test-only source examples.

- `cv.md`: redacted CV. `interview-qa.md`: independently useful approved answers; distinguish hypothetical approaches from past work. Add other reviewed Markdown files only if intended for citation. The loader reads every visible top-level `.md` file in filename order.
- Start a document with `# Title`. Give each passage a `## Section` followed by `<!-- evidence-id: stable-slug -->` and its body. IDs are unique across sources. Citations retain the filename, heading, exact body line range (one-based, inclusive), and SHA-256 of the entire source after CRLF-to-LF normalization.
- Sections above 300 words split at paragraph boundaries. The first chunk keeps the section ID; continuations add `-p2`, `-p3`, etc. Break up any individual paragraph over the limit; no evidence is truncated.
- `issues.json` links a real `gap`, `conflict`, or `stale` fact to evidence IDs, with its topic and response policy. A conflict must cite both sides. Passing validation establishes that the references exist, not that a claim is true.

**Privacy and provenance:** the supplied CV omits direct contact details and external profile links. Keep raw documents, private identifiers, internal URLs, and confidential employer details out of reviewed inputs: exact source text can become a citation. The overlapping Bhutan engagement is explicitly concurrent, not a conflict. The known gap is exact Go tenure: both sources distinguish overall career length from time spent using an individual technology.