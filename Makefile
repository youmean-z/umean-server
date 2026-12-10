.PHONY: run build build-linux build-linux-arm64 web tidy

export PATH := /usr/local/go/bin:$(PATH)
export GOPROXY ?= https://goproxy.cn,direct

run:
	go run ./cmd/server

# Local OS/arch → bin/umean-server
build: web
	go build -o bin/umean-server ./cmd/server

# Cross-compile: always name the binary umean-server, separate by platform dir
build-linux: web
	mkdir -p bin/linux-amd64
	GOOS=linux GOARCH=amd64 go build -o bin/linux-amd64/umean-server ./cmd/server

build-linux-arm64: web
	mkdir -p bin/linux-arm64
	GOOS=linux GOARCH=arm64 go build -o bin/linux-arm64/umean-server ./cmd/server

web:
	cd web && npm install && npm run build

tidy:
	go mod tidy
