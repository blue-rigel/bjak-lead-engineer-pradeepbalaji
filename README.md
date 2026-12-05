# BJAK interview assistant

A local Go assistant for interview questions about the candidate. Each question is independent. The full-context service passes the complete reviewed corpus to LFM2.5; it neither searches the web nor stores a conversation.

Run `make test` with Go 1.27.4. The corpus loader has synthetic unit fixtures; the evaluation contract is checked against the real corpus. Unit tests do not require models or credentials.

## Local generation smoke test

On Linux x86-64, run `make setup` from the repository root to install the pinned CPU runtime and LFM2.5-1.2B-Instruct Q4_K_M weights in [`models.lock.json`](models.lock.json). Setup needs Go, Bash, curl, jq, GNU tar and coreutils; the runtime needs glibc, libstdc++, libgomp and libffi. The model alone is 731 MB. Downloads are checksum-verified and stay out of Git. The lockfile identifies each license; review Liquid’s model terms before redistribution or commercial use.

Run `make smoke` for a local compatibility check. On Linux 7.3.7 x86-64 (Ryzen 7 5700X, two inference threads), yzma v1.35.0 and llama.cpp b12921 returned `Violet`, `amber` and grammar-constrained `{"color":"blue"}` on three independent requests. The loaded library reports `1.1.0-dev`; the release archive hash pins the build. Only the weights are reused; each request gets a fresh context and sampler. Timeouts are checked between native calls and cannot interrupt a call already running.

The defaults need no `.env`. To customize them, copy `.env.example` to `.env`: runtime Make targets use command-line settings ahead of `.env`, which overrides the shell. For example, `make smoke MODEL_THREADS=4`. Direct Go invocations read only the process environment.

Run `make smoke-assistant` to send two non-evaluation questions through the production service and its real model. Full-context mode reserves 384 output tokens plus a safety margin in a 12,288-token window, with a 180-second deadline for CPU inference. If the complete prompt cannot fit, the service fails explicitly rather than dropping evidence.

A curated issue can resolve a known gap or conflict without a model call. Otherwise a short, corpus-free call to the same model classifies the request as interview-related or unrelated. An unrelated request receives a fixed refusal without exposing the CV to generation. Both stages share one deadline and one service slot; an invalid classification is a system failure, not a successful refusal.

The complete evidence and the interview question occupy separate chat turns in a fresh model context. Answers are **extractive**: the model selects source sentences or labelled field values, each paired with its own ID and exact quote. It cannot freely embellish those claims. The backend independently validates each reference before delivery. Malformed output and invented citations are system failures, not successful refusals. A real passage may still be irrelevant or misleading in context. The [evaluation contract](evaluation/README.md) separates automated checks from human review. The HTTP server and semantic index are later milestones.

## Offline evaluation

`make eval-full EVAL_ARGS="-split development"` exercises the same service on the development split. `make eval` and `make eval-full` reserve the held-out split for owner-confirmed labels. The runner saves per-case inputs, responses, validation diagnostics, timings, and fingerprints before returning failure for a failed run. See the [evaluation run and review commands](evaluation/README.md#running-and-reviewing) to recompute scores without inference. No held-out baseline is recorded at this milestone.

## Knowledge sources

`knowledge.Load(dir)` reads the owner-supplied October 2026 CV snapshot and the candidate-provided or CV-derived sections of the interview Q&A (`KNOWLEDGE_DIR` defaults to `./knowledge`). Draft hypothetical answers and the fictional interview fixture are excluded. See [`internal/knowledge/testdata/synthetic`](internal/knowledge/testdata/synthetic) for test-only source examples.

- `cv.md`: redacted CV. `interview-qa.md`: independently useful approved answers; distinguish hypothetical approaches from past work. Add other reviewed Markdown files only if intended for citation. The loader reads every visible top-level `.md` file in filename order.
- Start a document with `# Title`. Give each passage a `## Section` followed by `<!-- evidence-id: stable-slug -->` and its body. IDs are unique across sources. Citations retain the filename, heading, exact body line range (one-based, inclusive), and SHA-256 of the entire source after CRLF-to-LF normalization.
- Sections above 300 words split at paragraph boundaries. The first chunk keeps the section ID; continuations add `-p2`, `-p3`, etc. Break up any individual paragraph over the limit; no evidence is truncated.
- `issues.json` links a real `gap`, `conflict`, or `stale` fact to evidence IDs, with its topic and response policy. A conflict must cite both sides. Passing validation establishes that the references exist, not that a claim is true.

**Privacy and provenance:** the supplied CV omits direct contact details and external profile links. Keep raw documents, private identifiers, internal URLs, and confidential employer details out of reviewed inputs: exact source text can become a citation. The overlapping Bhutan engagement is explicitly concurrent, not a conflict. The known gap is exact Go tenure: both sources distinguish overall career length from time spent using an individual technology.