.DEFAULT_GOAL := test
.PHONY: test setup smoke
test:
	go test ./...

setup:
	bash scripts/setup.sh

# Make command-line assignments override .env, which overrides the shell.
ifneq ($(filter setup smoke,$(MAKECMDGOALS)),)
-include .env
export
endif

smoke:
	go run ./cmd/smoke

# Pending later milestones: run, index, eval, eval-full, eval-semantic.
