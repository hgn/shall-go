#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

GOLANGCI_LINT="${GOLANGCI_LINT:-$(command -v golangci-lint || echo "$(go env GOBIN)/golangci-lint")}"
GOVULNCHECK="${GOVULNCHECK:-$(command -v govulncheck || echo "$(go env GOBIN)/govulncheck")}"

echo "==> gofmt"
unformatted="$(gofmt -l cmd internal)"
if [ -n "$unformatted" ]; then
  echo "Unformatted files:"
  echo "$unformatted"
  exit 1
fi

echo "==> go vet"
go vet ./...

echo "==> golangci-lint"
"$GOLANGCI_LINT" run ./...

echo "==> govulncheck"
"$GOVULNCHECK" ./...

echo "==> go test -race with coverage"
cov_file="$(mktemp)"
trap 'rm -f "$cov_file"' EXIT
go test -race -coverpkg=./... -coverprofile="$cov_file" ./...
total_cov="$(go tool cover -func="$cov_file" | awk '/^total:/ {gsub("%", "", $3); print $3}')"
min_cov="$(tr -d '[:space:]' < .coverage-min)"
echo "Total coverage: ${total_cov}% (minimum: ${min_cov}%)"
awk -v cur="$total_cov" -v min="$min_cov" 'BEGIN { if (cur + 0 < min + 0) { exit 1 } }' || {
  echo "FAIL: coverage ${total_cov}% is below minimum ${min_cov}%"
  exit 1
}

echo "==> build & shared conformance tests"
mkdir -p bin
go build -o ./bin/shall ./cmd/shall
tests/run.py ./bin/shall

if command -v shall >/dev/null 2>&1 && { [ -d requirements/.git ] || [ -f requirements/.git ]; }; then
  echo "==> shall outdated (all anchors)"
  grep -rhoE '[ghjkmnpqrstvwxyz]{16}:[0-9a-f]{64}' cmd/ internal/ questions.md progress.md coverage.md \
    | sort -u \
    | (cd requirements && shall outdated - --json)
fi

echo "==> all checks passed"
