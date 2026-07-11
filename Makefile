APP_NAME := vblog
VERSION ?= 0.1.0
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)

.PHONY: run test build fmt tidy migrate proto-lint proto-generate proto-check

run:
	go run ./cmd/vblog server start --config configs/config.json

test:
	go test ./...

build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/$(APP_NAME) ./cmd/vblog

fmt:
	gofmt -w $(shell find . -name '*.go' -not -path './vendor/*')

tidy:
	go mod tidy

migrate:
	go run ./cmd/vblog server migrate --config configs/config.json

proto-lint:
	buf lint

proto-generate:
	buf generate

proto-check: proto-lint proto-generate
	git diff --exit-code -- api/proto gen
