.DEFAULT_GOAL := test
.PHONY: test setup smoke smoke-assistant eval eval-full
test:
	go test ./...

setup:
	bash scripts/setup.sh

# Make command-line assignments override .env, which overrides the shell.
ifneq ($(filter setup smoke smoke-assistant eval eval-full,$(MAKECMDGOALS)),)
-include .env
export
endif

smoke:
	go run ./cmd/smoke

smoke-assistant:
	go run ./cmd/smoke -assistant

eval-full: override export RETRIEVAL_MODE := full
eval eval-full:
	go run ./cmd/eval $(EVAL_ARGS)

# Pending later milestones: run, index, eval-semantic.
