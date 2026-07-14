APP_NAME := vblog
VERSION ?= 0.1.0
COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
BUILD_TIME := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)

.PHONY: run test test-race vet fmt-check fuzz bench frontend-test frontend-typecheck frontend-build quality build fmt tidy migrate doctor delivery

run:
	go run ./cmd/vblog server start --config configs/config.json

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt-check:
	@files="$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))"; \
		test -z "$$files" || (printf '%s\n' "$$files" 'gofmt is required' && exit 1)

fuzz:
	go test -run '^$$' -fuzz FuzzSanitizeJSON -fuzztime 5s ./internal/audit

bench:
	go test -run '^$$' -bench BenchmarkSanitizeJSON -benchmem ./internal/audit

frontend-test:
	npm --prefix frontend test

frontend-typecheck:
	npm --prefix frontend run typecheck

frontend-build:
	npm --prefix frontend run build

quality: fmt-check test vet test-race frontend-test frontend-typecheck frontend-build

build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/$(APP_NAME) ./cmd/vblog

fmt:
	gofmt -w $(shell find . -name '*.go' -not -path './vendor/*')

tidy:
	go mod tidy

migrate:
	go run ./cmd/vblog server migrate --config configs/config.json

doctor:
	go run ./cmd/vblog doctor --offline --config configs/config.json

delivery: quality build doctor
