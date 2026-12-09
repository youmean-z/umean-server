.PHONY: run build web tidy

export PATH := /usr/local/go/bin:$(PATH)
export GOPROXY ?= https://goproxy.cn,direct

run:
	go run ./cmd/server

build: web
	go build -o bin/umean-server ./cmd/server

web:
	cd web && npm install && npm run build

tidy:
	go mod tidy
