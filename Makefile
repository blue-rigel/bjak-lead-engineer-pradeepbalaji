.DEFAULT_GOAL := test
.PHONY: test setup run smoke smoke-assistant index eval eval-full eval-semantic
test:
	go test ./...

setup:
	bash scripts/setup.sh

# Make command-line assignments override .env, which overrides the shell.
ifneq ($(filter setup run smoke smoke-assistant index eval eval-full eval-semantic,$(MAKECMDGOALS)),)
-include .env
export
endif

smoke:
	go run ./cmd/smoke

smoke-assistant:
	go run ./cmd/smoke -assistant

index:
	go run ./cmd/index

eval-full: override export RETRIEVAL_MODE := full
eval-semantic: override export RETRIEVAL_MODE := semantic
eval eval-full eval-semantic:
	go run ./cmd/eval $(EVAL_ARGS)

run:
	go run ./cmd/server
