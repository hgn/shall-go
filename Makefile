.PHONY: check build test lint vuln

check:
	./scripts/check.sh

build:
	mkdir -p bin
	go build -o ./bin/shall ./cmd/shall

test:
	go test -race ./...

lint:
	golangci-lint run ./...

vuln:
	govulncheck ./...
