# Ask Pradeep

I’m Pradeep Balaji. This is my CV bot: ask about a system I built, a team I led, or a role I held. It answers in my voice using my CV and work notes, and shows the source so you can check what it says. It can’t look up current facts, remember a previous question or act on my behalf.

The [saved full-context run](evaluation/results/acceptance/full/acceptance-20261205T132041.488497657Z-f54c47b0de8c.json) passed automated checks on all [20 published questions](evaluation/dataset.json). These questions guided development; the score does not measure accuracy on unseen questions. The [earlier held-out evaluation](evaluation/results/M11.md) used different questions and an earlier version of the bot.

## Run my CV bot locally

Tested on Linux x86-64 with glibc, AMD Ryzen 7 5700X, Go 1.27.4. Install GNU Make, Bash, curl, jq, GNU tar/coreutils, libstdc++, libgomp and libffi. Only the Linux amd64 CPU runtime is pinned; macOS, Windows, ARM, musl, GPU and containers are not verified paths.

From the repository root:

```sh
make test                 # Go tests; no model downloads or inference credentials
cp -n .env.example .env   # optional; preserve any existing settings
make setup                # verifies pinned weights, licenses, CLI and native libraries
make smoke                # real generation across independent requests + real embeddings
make run MODEL_THREADS=6  # leave running; Ctrl-C to stop
```

Open [127.0.0.1:8080](http://127.0.0.1:8080/). You can type while the model starts; Send unlocks automatically when the server is ready. From another terminal, check `/health` and wait for `ready` before sending a question:

```sh
curl -sS http://127.0.0.1:8080/health
curl -sS http://127.0.0.1:8080/api/v1/ask \
  -H 'Content-Type: application/json' -d '{"question":"Hi, tell me about yourself"}'
```

The introduction above gives my name and professional background in my own voice, with a source you can inspect. A greeting doesn’t change what the evidence supports: “Hi, tell me about your salary” still gets an insufficient-evidence reply. In the chat, that reply includes an optional WhatsApp link with your question prefilled. Opening it shares the question with WhatsApp; the bot does not send a message for you. The browser keeps no transcript or session cookie.

`make setup` fetches about **1.04 GB of weights** (731 MB LFM2.5 + 310 MB EmbeddingGemma), plus the native archive, Go dependencies and notices. First-run transfer time depends on the connection. Setup checks hashes on reuse; inference requires neither a network connection nor an API key. [The lockfile](models.lock.json) pins revisions, hashes and licenses, including Liquid’s commercial-use restriction. Runtime Make targets apply command-line assignments ahead of `.env`, which overrides the shell; direct Go commands use only the process environment. Defaults are two CPU threads and `RETRIEVAL_MODE=full`; six threads reproduce the benchmark settings.

Full mode processes the shared instructions and all CV records **at startup** and keeps the model state in RAM. `/health` returns `503` during preparation and `200` when the first chat can use the cache. Each question gets a fresh context; no question, reply or sampler state is saved. A restart rebuilds the snapshot from the current records. Semantic mode skips this step. To trade slower replies for faster startup and lower memory use, run `make run FULL_CONTEXT_CACHE=false`.

To measure the tradeoff on your machine, run `CVBOT_COMPARE_CACHE=1 MODEL_THREADS=6 go test -count=1 -v -run '^TestFullContextCacheComparison$' ./internal/app`. It times startup and individual questions separately, checks that the first grounded request restores cached tokens, and compares answers, citations and all ordered evidence IDs with the uncached run.

## Inspect or reproduce the evaluation

**Current acceptance:** run `make eval-full MODEL_THREADS=6` or `make eval-semantic MODEL_THREADS=6` after setup. `make eval` follows `RETRIEVAL_MODE`, as does `make run`. All three default to [the requested 20 questions](evaluation/dataset.json), in order. They write immutable runs under `evaluation/results/acceptance/{full,semantic}/` and exit nonzero after saving if mandatory checks fail. Replay an artifact without inference with `go run ./cmd/eval -report "$RUN"` (`RUN` is the printed JSON path). Inspect each response and citation; passing a disclosed question’s phrase and evidence checks is not independent validation or human review.

**Historical M07/M11 results:** replay the original runs without models or network:

```sh
for run in evaluation/results/full/held_out-*.json evaluation/results/semantic/held_out-*.json; do
  go run ./cmd/eval -report "$run"
done
```

For fresh inference on a different split use `make eval EVAL_ARGS="-split development"` or `make eval-full MODEL_THREADS=6 EVAL_ARGS="-split held_out"`. The archived [held-out labels](evaluation/archive/held_out.json) were owner-confirmed before the original runs; the evaluator still enforces that gate. Fresh inference is not a reproduction of historical outputs unless the corpus, prompt, model and settings also match. See the [scorer](internal/evaluation/score.go), [human review procedure](evaluation/README.md#running-and-reviewing) and [original run hashes](evaluation/results/M11.md).

| Historical M07/M11 held-out measurement (six CPU threads) | Full context | Semantic |
|---|---:|---:|
| Automated case passes | 2/20 | 2/20 |
| Required evidence groups supplied | 13/13 | 11/13 |
| Exact references in delivered answers | 34/34 | 23/23 |
| Warm p95, rank 19 of 20 | 44.733 s | 11.925 s |
| Peak process RSS | 1.55 GiB | 1.95 GiB |
| Entire command wall time, including warm-up | 806 s | 196.355 s |
| Estimated allocated compute per run | $0.1119 | $0.0273 |

Historical API spend was $0. The estimate assumes one machine reserved at a hypothetical $0.50/hour for the entire command, no extra idle time; it excludes downloads and index construction. It is not an invoice or a throughput measurement. I confirmed the **historical expected labels**, not the outputs; human correctness and groundedness remain **unmeasured** for those runs. Only 3/20 in either mode had both the required status and citations, already below the historical 17/20 release bar.

Two failures explain why we kept the gate: asked about the last Engineering Manager role, semantic ranked the right passage first but answered about an SPH authentication service. Asked about purported Google employment, it described a GovTech lead role without naming GovTech; full context listed Google-issued certifications instead. Conversely, the phrase scorer missed a valid GovTech impact answer (“incidents” vs “incident”). A citation match is not a relevance or entailment judgment.

## Architecture and evidence

```mermaid
flowchart TD
    UI[Browser or curl] --> API[Chi HTTP server]
    API --> A[Single-slot stateless assistant]
    E[Offline evaluator: question only] --> A
    K[Approved Markdown and issue register] --> R[Full corpus or semantic top K]
    K --> I[Offline embedding index]
    I --> R
    A --> R
    R --> P[Issue rules and scope check]
    P -->|Question about my background| G[Local LFM2.5 with selected records]
    P -->|Known gap or out of scope| S[Fixed status and message]
    G --> V[Validate each claim and quote]
    V --> S
    V --> C[Cited first-person answer]
```

The bot draws on [my October 2026 CV](knowledge/cv.md) and [my work notes](knowledge/interview-qa.md). Drafts, fictional examples, contact details and external profile links were excluded. [Synthetic fixtures](internal/knowledge/testdata/synthetic) are tests, not my experience. The [issue register](knowledge/issues.json) distinguishes my overall career length from exact Go tenure; it does not assert no Go experience. My Bhutan engagement was a concurrent freelance role, not a conflicting employment date.

Within a source section, put a short `**Topic:**` line directly above a `**Summary:**` line to make a facet easier to retrieve and quote. Use descriptive topics (not evaluation questions) and short, self-contained statements supported by that section. Preserve names, units and limits: a largest *documented* team is not a lifetime maximum. Distinguish a design proposal from a system I actually shipped. Keep case IDs, expected phrases and evaluation labels out of these notes.

To update the corpus, review and redact the source first. Give each `##` section a stable `<!-- evidence-id: slug -->`; the loader normalizes CRLF, hashes the source and records its line range. Sections over 300 words split at paragraph boundaries; oversized paragraphs and duplicate IDs fail rather than silently truncating. Rerun the corpus/label checks and restart the service. Full mode needs no index. For semantic mode `make index KNOWLEDGE_INDEX_PATH=./data/knowledge-index-v2.json` builds a new immutable artifact; use that same path when serving. No rebuild is needed for the committed corpus and index.

Semantic documents use `title: … | text: …` and queries `task: question answering | query: …`, with mean pooling and L2 normalization of 768 dimensions. Exact cosine search selects five passages by default, breaking ties by ID. Linked conflict passages stay together when trimming to budget. Startup rejects a stale or incompatible index; there is no silent fallback. Try it with `make run RETRIEVAL_MODE=semantic`.

### Five decisions and their costs

| Decision | Alternative and reason | Consequence |
|---|---|---|
| Run LFM2.5-1.2B Q4_K_M locally via yzma and llama.cpp. | A cloud model would transmit my source material; a larger local model was not benchmarked. The pinned small model ran on the available CPU. | No provider key or inference charge, but measured answer quality is inadequate. |
| Keep **full** context as the reference. | Semantic search cut latency but lost two required evidence groups without improving case passes. | One model, all evidence and no index dependency at runtime. The original uncached full-context p95 missed the 15 s goal. |
| Use immutable files, not a database or vector service. | The corpus is small and changes offline; exact search is sufficient. | Evidence and runs can be reproduced by hash; changes require deliberate rebuild/reload. |
| Validate constrained selections instead of returning raw generation. | Fluency and valid JSON alone do not bind claims to evidence. | The validator checks supplied IDs and verbatim quotes before first-person rendering. It blocks invented references, not wrong-employer implications. |
| Use one inference slot, no sessions. | An unbounded queue or shared chat history would obscure deadlines and risk mixing conversations. | Weights are reused, request contexts are fresh. Busy callers receive 503; one slow request occupies the replica. |

## Failure and privacy boundaries

`/health` reports 503 during initialization, 200 when ready. `POST /api/v1/ask` accepts only a JSON `question` (default 4,096 UTF-8 bytes; body 16,384 bytes). Knowledge outcomes, including refusals, return 200 with a distinct `status`. Invalid input returns 400, oversized input 413, unsupported media 415. An invalid generation or exhausted context returns 502, busy/not ready 503, and an inference deadline 504. Raw output is not returned on failure. The default generator budget is 12,288 context tokens, 384 output tokens and a 180 s request deadline. Cancellation cannot guarantee that an in-flight native call stops immediately.

Local bind and same-origin checks are not authentication. Do not expose the service to an untrusted network. The model has no tools and cannot execute actions; text from users and sources remains untrusted. The UI renders text, not model-provided HTML. Responses are `no-store`; the service does not log or save questions, answers or excerpts. **Offline evaluation is the exception:** saved runs contain questions, raw output and approved excerpts. Review them before sharing, and treat the derived index as private whenever its source is private.

## What would change in production?

**Persistent CV cache (out of scope for this assessment).** Build the full-context snapshot once per approved knowledge-base version and save it to disk. On restart, load it only if the records, prompt, model and runtime settings still match; otherwise rebuild it. This would shorten the wait for the server to become ready without dropping evidence or storing conversations. Once the server is ready, replies already use the in-memory cache.

**At 100× traffic**, measure sustained throughput, CPU saturation, queue delay, busy rate, p95 and peak RSS under realistic concurrent requests before choosing replica count. Each process needs warm weights and memory for its live context; a second model raised measured RSS. Retain bounded admission and deadlines, rate-limit and authenticate before the replicas, and scale warmed stateless workers serving the same versioned artifacts. Track counts and timings, not chat text. Move native inference out of the HTTP process if crash isolation or hard cancellation is required: Go recovery cannot isolate a native fault. No 100× load test was performed.

**For money movement**, a grounded sentence is not authorization. Keep the model read-only: deterministic ledger rules must verify identity, permissions, balance, exact amount/currency/rounding and idempotency. Test duplicate requests, stale or missing data, concurrent debits, rejection and rollback against ledger invariants. Require independent approval, reconciliation and an access-controlled audit trail. Gate model, prompt, retrieval and corpus changes on frozen regression cases, shadow replay and a tested rollback. None of these payment capabilities is implemented here.

**Cuts:** no hosting, Docker, account system, persistent conversations, alternative-generator comparison or human output scores. Next three improvements, in order:

1. Independently review each claim and omission against the cited employer, role and time period; record judgments against the immutable run hashes.
2. On fresh development cases, require evidence for each part of compound questions and reject unsupported premises. Measure coverage as well as abstention before touching the default.
3. Re-test the validated path with a stronger local generator on a newly frozen split; compare correctness, latency and memory, not a single impressive reply.

