PORT ?= 8083

.PHONY: dev build test lint health-check

dev:
	go run ./cmd/server

build:
	go build -o ./bin/server ./cmd/server

test:
	go test ./...

lint:
	go vet ./...

health-check:
	curl --fail --silent http://localhost:$(PORT)/health
