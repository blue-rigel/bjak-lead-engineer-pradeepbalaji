# BJAK interview assistant

A local Go assistant that takes the candidate’s side of a job interview and answers in the first person. Each question is independent. The full-context service passes the complete reviewed corpus to LFM2.5; it neither searches the web nor stores a conversation.

Run `make test` with Go 1.27.4. The corpus loader has synthetic unit fixtures; the evaluation contract is checked against the real corpus. Unit tests do not require models or credentials.

## Local models

On Linux x86-64, `make setup` installs the pinned CPU runtime, LFM2.5-1.2B-Instruct Q4_K_M (731 MB) and the text-only [EmbeddingGemma 2 Q8_0](https://huggingface.co/ggml-org/embeddinggemma-2-GGUF) (310 MB). These are weight sizes, not runtime memory. Setup needs Go, Bash, curl, jq, GNU tar and coreutils; the runtime needs glibc, libstdc++, libgomp and libffi. Downloads are checksum-verified and kept out of Git. See [`models.lock.json`](models.lock.json) for revisions and license terms, including Liquid’s commercial-use restrictions.

Run `make smoke` for a local compatibility check. On Linux 7.3.7 x86-64 (Ryzen 7 5700X, two inference threads), yzma v1.35.0 and llama.cpp b12921 returned `Violet`, `amber` and grammar-constrained `{"color":"blue"}` on three independent requests. The loaded library reports `1.1.0-dev`; the release archive hash pins the build. Only the weights are reused; each request gets a fresh context and sampler. Timeouts are checked between native calls and cannot interrupt a call already running.

The same smoke command checks real document and query embeddings: related passages must outrank unrelated passages and repeating a question after another request must reproduce its direction. No chat template or multimodal projector is used for embeddings.

The defaults need no `.env`. To customize them, copy `.env.example` to `.env`: runtime Make targets use command-line settings ahead of `.env`, which overrides the shell. For example, `make smoke MODEL_THREADS=4`. Direct Go invocations read only the process environment.

Run `make smoke-assistant` to send two non-evaluation questions through the production service and its real model. Full-context mode reserves 384 output tokens plus a safety margin in a 12,288-token window, with a 180-second deadline for CPU inference. If the complete prompt cannot fit, the service fails explicitly rather than dropping evidence.

A curated issue can resolve a known gap or conflict without a model call. Otherwise a short, corpus-free call to the same model classifies the request as interview-related or unrelated. An unrelated request receives a fixed refusal without exposing the CV to generation. Both stages share one deadline and one service slot; an invalid classification is a system failure, not a successful refusal.

The model selects source passages; it does not improvise a biography. The backend verifies each selection, then presents it in the interviewee’s voice: a `Name:` field becomes “My name is …”, while a team’s “we” stays “we.” When a passage cannot safely be restated as personal experience, the assistant quotes it explicitly. Citation text and the raw model trace keep the original wording. A real passage may still be irrelevant in context; the [evaluation contract](evaluation/README.md) separates automated checks from human review.

## Interview in the browser

After `make setup`, run `make run` and open [http://127.0.0.1:8080/](http://127.0.0.1:8080/). Ask one question at a time. An answered claim shows the exact supporting quote, source, section and full excerpt. The next submission replaces the response; there is no conversation history or session cookie.

```sh
curl -sS http://127.0.0.1:8080/health
curl -sS http://127.0.0.1:8080/api/v1/ask \
  -H 'Content-Type: application/json' -d '{"question":"What is your name?"}'
```

`/health` returns 503 while loading and 200 when ready. `/api/v1/ask` accepts only `question`: up to 4,096 UTF-8 bytes in a JSON body of up to 16,384 bytes by default. Both answers and knowledge refusals return 200; use `status` to distinguish them. Busy or not ready returns 503, inference failure 502, and an inference deadline 504. The server never returns raw model output or logs question/answer text. Retrieval mode, model filename and measured latency accompany successful responses.

`make run RETRIEVAL_MODE=semantic` selects the experimental index-backed path; the default is `full`, as in evaluation. The listener binds to loopback by default. This service has no authentication: do not expose it to an untrusted network. Only one inference runs at a time; a concurrent request gets a response immediately rather than waiting in a queue.

## Offline knowledge index

`make index` embeds the reviewed corpus into `data/knowledge-index.json` without loading LFM2.5. Documents use `title: … | text: …`; questions use `task: question answering | query: …`. Each document has a pooled, L2-normalized 768-dimensional vector. Rebuild after source, issue-policy, model, runtime or preprocessing changes; use a new `KNOWLEDGE_INDEX_PATH` for a new artifact rather than overwriting the prior version. Treat indexes as private unless the underlying evidence is approved for sharing.

Set `RETRIEVAL_MODE=semantic` to load the prebuilt index and embedding weights. Each question is embedded once; exact cosine search selects `RETRIEVAL_TOP_K` passages (default five), breaking ties by evidence ID. Linked conflict passages travel together. If the generator's actual token budget is exceeded, the lowest-ranked whole group is dropped; if even the best group cannot fit, the request fails explicitly. The offline trace records raw rankings separately from what the generator actually received. There is no similarity threshold or automatic fallback to full mode.

Use `make eval-semantic MODEL_THREADS=6 EVAL_ARGS="-split development"` for a development check. The default remains `full`, which needs neither embedding weights nor an index.

## Offline evaluation

`make eval-full EVAL_ARGS="-split development"` exercises the development split. `make eval-full MODEL_THREADS=6` and `make eval-semantic MODEL_THREADS=6` run the owner-confirmed held-out split. The [M11 comparison](evaluation/results/M11.md) records both immutable runs, per-case assessments and cost. Both passed 2/20 automated checks. Semantic cut warm p95 from 44.73 s to 11.92 s but supplied only 11/13 required evidence groups, versus 13/13 for full. Keep the simpler `full` reference default; **neither mode meets the release bar**. Human output review remains pending. Use the [offline report commands](evaluation/README.md#running-and-reviewing) to inspect the results without running inference again.

## Knowledge sources

`knowledge.Load(dir)` reads the owner-supplied October 2026 CV snapshot and the candidate-provided or CV-derived sections of the interview Q&A (`KNOWLEDGE_DIR` defaults to `./knowledge`). Draft hypothetical answers and the fictional interview fixture are excluded. See [`internal/knowledge/testdata/synthetic`](internal/knowledge/testdata/synthetic) for test-only source examples.

- `cv.md`: redacted CV. `interview-qa.md`: independently useful approved answers; distinguish hypothetical approaches from past work. Add other reviewed Markdown files only if intended for citation. The loader reads every visible top-level `.md` file in filename order.
- Start a document with `# Title`. Give each passage a `## Section` followed by `<!-- evidence-id: stable-slug -->` and its body. IDs are unique across sources. Citations retain the filename, heading, exact body line range (one-based, inclusive), and SHA-256 of the entire source after CRLF-to-LF normalization.
- Sections above 300 words split at paragraph boundaries. The first chunk keeps the section ID; continuations add `-p2`, `-p3`, etc. Break up any individual paragraph over the limit; no evidence is truncated.
- `issues.json` links a real `gap`, `conflict`, or `stale` fact to evidence IDs, with its topic and response policy. A conflict must cite both sides. Passing validation establishes that the references exist, not that a claim is true.

**Privacy and provenance:** the supplied CV omits direct contact details and external profile links. Keep raw documents, private identifiers, internal URLs, and confidential employer details out of reviewed inputs: exact source text can become a citation. The overlapping Bhutan engagement is explicitly concurrent, not a conflict. The known gap is exact Go tenure: both sources distinguish overall career length from time spent using an individual technology.