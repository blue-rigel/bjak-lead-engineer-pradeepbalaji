.DEFAULT_GOAL := test
.PHONY: test setup smoke smoke-assistant
test:
	go test ./...

setup:
	bash scripts/setup.sh

# Make command-line assignments override .env, which overrides the shell.
ifneq ($(filter setup smoke smoke-assistant,$(MAKECMDGOALS)),)
-include .env
export
endif

smoke:
	go run ./cmd/smoke

smoke-assistant:
	go run ./cmd/smoke -assistant

# Pending later milestones: run, index, eval, eval-full, eval-semantic.
