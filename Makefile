# The CI runs the same targets, so whatever fails there can be tried here.

GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
ACTIONLINT := go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
GORELEASER := go run github.com/goreleaser/goreleaser/v2@v2.20.7

# the systems that .goreleaser.yaml builds for
PLATFORMS := linux/amd64 linux/arm64 darwin/arm64 windows/amd64
JOBS ?= 4
SEEDS ?= 1-5

.DELETE_ON_ERROR:
.PHONY: all help build check lint platforms $(PLATFORMS) vuln test cover cases scenarios anchors \
	snapshot clean distclean

all: build

help:
	@echo "build      build bin/shall"
	@echo "check      everything that has to be green before a commit"
	@echo "lint       formatting, go.mod, vet, golangci-lint, workflows, release configuration"
	@echo "platforms  compile and vet for every system that gets a release"
	@echo "vuln       known vulnerabilities in the code that is used"
	@echo "test       unit tests"
	@echo "cover      unit tests with race detector, coverage must not fall"
	@echo "cases      the shared cases of shall-tests"
	@echo "scenarios  the stories of shall-tests with several people, SEEDS=1-20 for more"
	@echo "anchors    every requirement named in the code is still current"
	@echo "snapshot   build all release archives into dist/ without releasing"
	@echo "clean      remove what was built"

build:
	go build -trimpath -o bin/ ./cmd/shall

check: lint platforms vuln cover cases scenarios anchors

lint:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -d cmd internal; exit 1; }
	go mod tidy -diff
	go mod verify
	go vet ./...
	$(GOLANGCI_LINT) run ./...
	$(ACTIONLINT)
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
	mkdir -p bin
	go test -race -coverpkg=./... -coverprofile=bin/coverage.out ./...
	@go tool cover -func=bin/coverage.out | awk -v min="$$(cat .coverage-min)" '/^total:/ { \
		sub("%", "", $$3); print "coverage " $$3 " %, at least " min " %"; exit $$3 + 0 < min + 0 }'

cases: build
	tests/run.py -j $(JOBS) bin/shall

scenarios: build
	tests/run-scenarios.py -j $(JOBS) --seeds $(SEEDS) bin/shall

anchors: build
	git grep -hoE '[ghjkmnpqrstvwxyz]{16}:[0-9a-f]{64}' -- cmd internal '*.md' | sort -u | \
		(cd requirements && ../bin/shall outdated -)

snapshot:
	$(GORELEASER) release --snapshot --clean

clean:
	rm -rf bin dist

distclean: clean
