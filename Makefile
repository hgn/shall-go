# The CI runs the same targets, so whatever fails there can be tried here.

GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
ACTIONLINT := go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
GORELEASER := go run github.com/goreleaser/goreleaser/v2@v2.20.7

# the systems that .goreleaser.yaml builds for
PLATFORMS := linux/amd64 linux/arm64 darwin/arm64 windows/amd64
JOBS ?= 4
SEEDS ?= 1-5
FUZZTIME ?= 20s
# where the runs leave what they covered, and how the program is built for that
COVER := $(CURDIR)/bin/cover
COVERED := go build -trimpath -cover -covermode=atomic -coverpkg=./... -o bin/covered/ ./cmd/shall

.DEFAULT_GOAL := help
.DELETE_ON_ERROR:
.PHONY: all help build check lint platforms $(PLATFORMS) vuln test cover cases scenarios \
	coverage fuzz anchors coverage.md snapshot hooks clean distclean

all: build

help:
	@echo "Usage: make <target>"
	@echo
	@echo "help       this list, also without a target"
	@echo "build      build bin/shall"
	@echo "check      everything that has to be green before a commit"
	@echo "lint       formatting, go.mod, vet, golangci-lint, workflows, release configuration"
	@echo "platforms  compile and vet for every system that gets a release"
	@echo "vuln       known vulnerabilities in the code that is used"
	@echo "test       unit tests"
	@echo "cover      unit tests with race detector"
	@echo "cases      the shared cases of shall-tests"
	@echo "scenarios  the stories of shall-tests with several people, SEEDS=1-20 for more"
	@echo "coverage   of the last cover, and of cases and scenarios run with MEASURE=1"
	@echo "fuzz       parsers with random input, FUZZTIME=5m for longer"
	@echo "anchors    every requirement named in the code is still current, and so is coverage.md"
	@echo "coverage.md  which test names which requirement"
	@echo "snapshot   build all release archives into dist/ without releasing"
	@echo "hooks      check formatting and vet before a commit, and tests before a push"
	@echo "clean      remove what was built, distclean does the same"

build:
	go build -trimpath -o bin/ ./cmd/shall

check: MEASURE = 1
check: lint platforms vuln cover cases scenarios anchors
	$(MAKE) coverage

lint:
	@test -z "$$(gofmt -l cmd internal skills)" || { gofmt -d cmd internal skills; exit 1; }
	go mod tidy -diff
	go mod verify
	go vet ./...
	$(GOLANGCI_LINT) run ./...
	$(ACTIONLINT)
	scripts/test-coverage.py
	scripts/test-requirements.py
	$(GORELEASER) check

platforms: $(PLATFORMS)

$(PLATFORMS):
	CGO_ENABLED=0 GOOS=$(@D) GOARCH=$(@F) go vet ./...

vuln:
	$(GOVULNCHECK) ./...

test:
	# the shared Windows runners need up to ten minutes for one package, the default limit of Go
	go test -timeout 25m ./...

cover:
	rm -rf $(COVER)/go
	mkdir -p $(COVER)/go
	go test -race -covermode=atomic -coverpkg=./... ./... -args -test.gocoverdir=$(COVER)/go

# With MEASURE=1 the shared tests run a program that records what they cover.
TRIED = $(if $(MEASURE),bin/covered/shall,bin/shall)
measured = $(if $(MEASURE),set -e; rm -rf $(COVER)/$(1); mkdir -p $(COVER)/$(1); $(COVERED); \
	export GOCOVERDIR=$(COVER)/$(1);)

cases: build
	$(call measured,cases) tests/run.py -j $(JOBS) $(TRIED)

scenarios: build
	$(call measured,scenarios) tests/run-scenarios.py -j $(JOBS) --seeds $(SEEDS) $(TRIED)

# Go tests, cases and scenarios together, REPORT can name a base to compare with
coverage:
	go tool covdata textfmt -i=$$(ls -d $(COVER)/* | paste -sd,) -o bin/coverage.out
	scripts/coverage.py bin/coverage.out --min .coverage-min $(REPORT)

# Go fuzzes one target at a time
fuzz:
	git grep -oE 'func Fuzz[A-Za-z]+' -- '*_test.go' | sed 's|/[^/]*:func | |' | \
		while read -r dir name; do \
			go test ./$$dir -run '^$$' -fuzz "^$$name$$" -fuzztime $(FUZZTIME) || exit 1; \
		done

anchors: build
	git grep -hoE '[ghjkmnpqrstvwxyz]{16}:[0-9a-f]{64}' -- cmd internal skills '*.md' | sort -u | \
		(cd requirements && ../bin/shall outdated -)
	scripts/requirements.py bin/shall --check

coverage.md: build
	scripts/requirements.py bin/shall

snapshot:
	$(GORELEASER) release --snapshot --clean

hooks:
	git config core.hooksPath .githooks

clean:
	rm -rf bin dist

distclean: clean
