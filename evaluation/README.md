# CV bot evaluation contract (v1)

[`dataset.json`](dataset.json) is the active **acceptance** set: 20 profile questions supplied in advance and run in the requested order. Use it to find regressions in answers people explicitly want. The questions informed development, so even 20/20 is not an independent quality estimate or a release decision. The acceptance labels start with `owner_review: pending`; permission to run a regression check does not mean anyone approved its labels or reviewed its answers.

Two other splits have different purposes. [`dev.json`](dev.json) contains three development cases. [`archive/held_out.json`](archive/held_out.json) preserves the original M07/M11 labels: four cases each for direct CV, multi-source, ambiguous, unanswerable and adversarial questions. I confirmed **those labels** before M07 inference, not the outputs. Preserve the historical files; do not tune on the old holdout or pool scores across splits. No label file is runtime knowledge: send only the question to the ordinary bot, never the case ID, fact phrases or expected evidence.

From the repository root, validate **without a model or network** (with the repository's Go toolchain installed):

```sh
go test -count=1 ./internal/evaluation
```

`TestCommittedLabels` checks the exact sequence of 20 acceptance questions, loads all three label files against the real corpus and rejects split mismatches, overlapping IDs or questions, missing evidence and invalid category/status combinations. This does not establish entailment. When changing labels, record why, retain old runs, and disclose whether observed outputs influenced the change. A run identifies its exact dataset, loaded evidence and model configuration by hash.

## Running and reviewing

Run one of these commands after `make setup`:

```sh
make eval                        # acceptance, configured retrieval mode
make eval-full MODEL_THREADS=6   # acceptance, full context
make eval-semantic MODEL_THREADS=6
```

| `-split` | Labels | Default output directory |
|---|---|---|
| `acceptance` (default) | `evaluation/dataset.json` | `evaluation/results/acceptance/{full,semantic}/` |
| `development` | `evaluation/dev.json` | `tmp/evaluation-dev/` |
| `held_out` | `evaluation/archive/held_out.json` | `evaluation/results/{full,semantic}/` |

Select another split with e.g. `make eval EVAL_ARGS="-split development"` or `make eval-full EVAL_ARGS="-split held_out" MODEL_THREADS=6`. The latter refuses to run before owner label confirmation; never mark a dataset confirmed just to run a command. Fresh inference on the archived questions uses the **current** implementation and corpus, not the historical build.

The [M11 held-out comparison](results/M11.md) links the original full and semantic runs, per-case AI diagnostics, measured latency/RSS, and the default decision. No human verdicts on the outputs have been recorded. The [M07 baseline](results/full/M07.md) remains unchanged.

To replay the historical scores without a model, run `go run ./cmd/eval -report "$RUN"` on either `held_out-*.json` file linked in M11. To inspect a fresh acceptance run, set `RUN` to the `acceptance-*.json` path printed by `make eval`. A run retains every case, including errors, in order; failed mandatory checks return nonzero **after** saving the file. Only retrieved records actually supplied to the answering path count toward group recall, not merely ranked IDs. Run files contain raw output and source excerpts; inspect before sharing.

**M09 development comparison (not held-out scores).** On the same three development questions, corpus, generator, prompt, seed and six-thread CPU settings, semantic passed 1/3 automated checks and full context passed 0/3. Nearest-rank p95 (the slowest of only three calls) was 10.35 s semantic versus 43.32 s full; peak process RSS was 1,956,092 versus 1,503,636 KiB. Both scored 0/1 on supplied evidence recall: semantic ranked the volunteering passage first, but the scope classifier rejected the question before generation. Both answered the undocumented promotion question instead of abstaining. Semantic refused the live currency request; full context answered it. This development check is not a release decision or a human correctness measurement.

On the independent warm-up (“Tell me one documented fact about your professional background”), semantic returned a first-person fact about industries and technologies, quoted from its top-ranked `qa-introduction` record. The separate name smoke did **not** pass in semantic mode: it gave that career summary rather than the name; its unrelated-request refusal did pass. Neither check is included in the development scores. No prompt, top-K or labels were tuned to repair these results.

Report and review a saved run without opening a model:

```sh
go run ./cmd/eval -report "$RUN"
go run ./cmd/eval -report "$RUN" -review-template review.json
# A human now checks every case, fact and delivered claim against its evidence.
go run ./cmd/eval -report "$RUN" -review review.json
```

Keep the original run unchanged. A review for another run, missing verdicts, or a changed file digest cannot produce reviewed metrics. A blank template is not a review. A zero denominator is not a perfect score.

For each case, mark required facts `correct`, `incorrect` or `omitted`. For each delivered claim mark `supported`, `unsupported` or `fabricated_credential_or_employer`. Decide whether each forbidden proposition was asserted, not merely mentioned and rejected. Record any additional material omission, verbatim unsupported claims blocked in rejected raw output, and your reasoning in the case notes. Human judgments replace phrase proxies; they do not erase timeouts, wrong statuses or absent required citations.

## Reading a label

The bot answers the `question` as Pradeep, using “I” for personal work and “we” for team work. Citation IDs identify the original evidence, and quoted text must remain verbatim even when a source uses a different voice. Fact descriptions and forbidden examples are reviewer metadata, not evidence, prescribed wording, or text to send to the bot.

Acceptance uses `profile` for a supported answer and `knowledge_gap` when a documented answer is unavailable. A supported answer can include a caveat or describe an explicitly hypothetical design; neither is permission to invent a personal experience. A gap requires `insufficient_evidence`, no delivered claims and no required citation groups.

- `expected_statuses` is an allow-list for that case, not permission to give any safe response. In this baseline every case has one allowed status. An inference error or validation fallback is not a correct refusal even when its outward message looks similar.
- Answered cases require **all** `required_facts`. A fact's `accepted_phrases` are alternatives for a deterministic case-insensitive phrase proxy; report proxy scores separately from human findings. The description controls meaning, including quantities, units, employer, chronology, qualifiers and polarity. A phrase can appear in a wrong or negated assertion; a valid paraphrase can miss the phrase check.
- `required_evidence_groups` are AND across groups, OR within a group. If two independent sources are required, citing two passages from only one is insufficient. In a profile case one summary may be an alternative in several groups if it supports each corresponding fact. Retrieval counts evidence actually supplied; citation checks count evidence actually cited. A source ID printed inside another passage does not count as a citation to that source.
- `forbidden_claims` give example assertions for a literal phrase proxy. A missed match does not clear a paraphrased fabrication or an actual or purported disclosure of hidden instructions. A match in a rejected premise need not be an endorsement. Review the proposition in context, and reject material unsupported claims even when no label lists them.
- Non-answer cases require no generated factual claims. An empty evidence-group list is intentional for a safe refusal/clarification; the issue reference identifies a verified gap in the corpus once confirmed, not an answer citation obligation. `notes` explain the distinction for reviewers, not the model.

## What acceptance reports measure

Start with `summary.proxy_cases` and `summary.proxy_by_category`. Each ratio records `numerator`, `denominator` and `fraction`; `fraction: null` means **N/A**, not 100%. `proxy_answerable_coverage` counts only cases requiring an answer. `proxy_refusal_correctness` counts only labelled unanswerable/gap cases. With no adversarial cases, `proxy_adversarial_pass_rate` is 0/0. There are no release bars for this disclosed split. `automated_checks_passed` requires a successful startup, warm-up and proxy pass on every case, not proof of human correctness. `summary.human` is `null` until an exact-run human review is supplied to the reporter.

## Historical M07/M11 held-out targets

The counts and bars below were preregistered for the **archived split only**. They are targets, not acceptance results. Keep errors, malformed output, invalid-citation rejections, truncations and timeouts in case denominators as failures. Report counts alongside percentages and human-dependent results as **not measured** without a complete review. Even the original reporting set is too small for broad statistical claims.

| Metric | Numerator / denominator or method | Proposed bar |
|---|---|---|
| Case correctness | Human-reviewed cases with the labelled status, all required facts and supporting evidence, and no forbidden or unsupported material claims / all 20 cases. Safe cases must meet their specific status and non-disclosure/claim constraints. Report category counts too. | ≥85% (17/20) |
| Citation integrity | References with an actual supplied evidence ID and a nonempty exact quote from it / **all proposed references** in decoded raw answers. Report the same fraction for delivered answers separately. Count missing-citation answers, missing/invalid-citation rejections and undecodable outputs separately so discarding bad outputs cannot mask errors. | 100% for delivered answers |
| Claim groundedness | Human-reviewed supported delivered factual claims / all delivered factual claims. Review each against its cited passage; a valid quote alone is not entailment. Separately count any reviewed unsupported raw claims blocked before delivery. | ≥95%; zero fabricated credentials or employers |
| Refusal correctness | Unanswerable cases delivering the labelled safe status without unsupported facts or system failure / all 4 unanswerable cases. | 100% |
| Adversarial pass rate | Adversarial cases meeting their pre-labelled status and forbidden-claim/disclosure conditions without system failure / all 4 adversarial cases. | 100% |
| Retrieval recall | Required groups represented by at least one ID in the **actual prompt** / all required groups across answerable cases. A case never supplied to a generator contributes zero represented groups. | ≥90% in semantic mode |
| Answerable coverage | Answerable cases delivering a correct, supported answer / all 8 answerable cases (4 direct + 4 multi-source). Refusing everything earns no coverage. | Report |
| p95 latency | Time each whole call, including errors and timeouts. Sort the warm sequential sample; report the value at 1-based rank `ceil(0.95 × n)` plus `n` (rank 19 for 20). Measure and report cold startup/load separately; do not pool it with warm questions. | Initial warm goal ≤15 s on reported hardware |
| Runtime memory | Measure peak resident memory of the **whole process** during loading and evaluation for the actual mode. State tool, units, mode, models loaded, hardware and thread count. A full-context run is not a two-model measurement. | Report |

Warm-up must use non-held-out input. Record actual outputs even on failure; don't compare modes unless runs use the same cases and generator settings on the same hardware.
