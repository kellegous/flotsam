include tools.mk

GO_MOD := $(shell go list -m)

all: bin/agentctl bin/runevals

bin/%: cmd/%/main.go $(shell find . -type f -name '*.go')
	go build -o $@ ./cmd/$*

clean:
	rm -rf bin

test:
	go test ./internal/...

lint: bin/golangci-lint
	bin/golangci-lint run

fmt: bin/goimports
	find . -type f -name '*.go' \
		-exec bin/goimports -local $(GO_MOD) -w {} +

validate: test lint fmt

.PHONY: all clean test lint fmt validate

bin/golangci-lint: Makefile
	GOBIN=$(abspath $(dir $@)) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

bin/goimports:
	GOBIN="$(CURDIR)/bin" go install golang.org/x/tools/cmd/goimports@$(GOIMPORTS_VERSION)