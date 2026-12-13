SHELL := bash
.ONESHELL:
.SHELLFLAGS := -euo pipefail -c

GO ?= go
BIN ?= dredge
CMD ?= ./cmd/dredge/main.go
OUT ?= ./bin/$(BIN)

.PHONY: help run build test clean

help:
	@echo "Targets:"
	@echo "  make run -- [flags]        Run app (passes flags after --)"
	@echo "  make build                 Build binary into ./bin/"
	@echo "  make test                  Run tests"
	@echo "  make clean                 Remove ./bin/"
	@echo ""
	@echo "Examples:"
	@echo "  make run -- --help"
	@echo "  make run -- --version"
	@echo "  make build && ./bin/$(BIN) --help"

run:
	$(GO) run $(CMD) $(filter-out $@,$(MAKECMDGOALS))

build:
	mkdir -p ./bin
	$(GO) build -o $(OUT) $(CMD)

test:
	$(GO) test ./...

clean:
	rm -rf ./bin

%:
	@: