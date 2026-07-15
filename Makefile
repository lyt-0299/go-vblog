APP_NAME := vblog
# VERSION 可由 make build VERSION=0.6.0 覆盖；其余构建证据在执行 make 时计算。
VERSION ?= 0.1.0
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)

# 这些名称表示动作，不表示同名文件。
.PHONY: run test build fmt tidy check-config migrate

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

check-config:
	# 只校验配置并输出脱敏摘要，不连接数据库。
	go run ./cmd/vblog server check-config --config configs/config.json

migrate:
	go run ./cmd/vblog server migrate --config configs/config.json
