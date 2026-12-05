# BJAK interview assistant

A planned local Go application for answering interview questions from an owner-reviewed CV and interview Q&A. Answers should cite their sources and say when the evidence is missing or contradictory.

**M01: configuration only.** Run `make test` with Go 1.27.4 to check the configuration parser. No models, credentials, or source documents are needed. `.env.example` lists the active settings; the parser reads the process environment and does not load `.env`. Full-context retrieval (`RETRIEVAL_MODE=full`) is the only accepted mode.

Model setup, smoke tests, indexing, the HTTP server, and evaluation are pending. `test` is the only Make target implemented.