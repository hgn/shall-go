#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

require_tool() {
  local name="$1"
  local path="${2:-}"
  if [ -z "$path" ] || ! command -v "$path" >/dev/null 2>&1; then
    echo "ERROR: required tool '$name' not found in PATH${path:+ (checked: $path)}" >&2
    exit 1
  fi
}

find_go_tool() {
  local name="$1"
  local override="${2:-}"
  if [ -n "$override" ]; then
    echo "$override"
    return
  fi
  if command -v "$name" >/dev/null 2>&1; then
    command -v "$name"
    return
  fi
  local gobin
  gobin="$(go env GOBIN)"
  if [ -n "$gobin" ] && [ -x "$gobin/$name" ]; then
    echo "$gobin/$name"
    return
  fi
  local gopath
  gopath="$(go env GOPATH)"
  if [ -n "$gopath" ] && [ -x "$gopath/bin/$name" ]; then
    echo "$gopath/bin/$name"
    return
  fi
  echo ""
}

run_lint() {
  local linter
  linter="$(find_go_tool golangci-lint "${GOLANGCI_LINT:-}")"
  require_tool golangci-lint "$linter"

  echo "==> gofmt"
  local unformatted
  unformatted="$(gofmt -l cmd internal)"
  if [ -n "$unformatted" ]; then
    echo "Unformatted files:" >&2
    echo "$unformatted" >&2
    exit 1
  fi

  echo "==> go vet"
  go vet ./...

  echo "==> golangci-lint"
  "$linter" run ./...
}

run_vuln() {
  local vuln
  vuln="$(find_go_tool govulncheck "${GOVULNCHECK:-}")"
  require_tool govulncheck "$vuln"

  echo "==> govulncheck"
  "$vuln" ./...
}

run_test() {
  echo "==> go test -race with coverage"
  local cov_file total_cov min_cov
  cov_file="$(mktemp)"
  trap 'rm -f "$cov_file"' RETURN
  go test -race -coverpkg=./... -coverprofile="$cov_file" ./...
  total_cov="$(go tool cover -func="$cov_file" | awk '/^total:/ {gsub("%", "", $3); print $3}')"
  min_cov="$(tr -d '[:space:]' < .coverage-min)"
  echo "Total coverage: ${total_cov}% (minimum: ${min_cov}%)"
  awk -v cur="$total_cov" -v min="$min_cov" 'BEGIN { if (cur + 0 < min + 0) { exit 1 } }' || {
    echo "FAIL: coverage ${total_cov}% is below minimum ${min_cov}%" >&2
    exit 1
  }
}

build_shall() {
  mkdir -p bin
  go build -o ./bin/shall ./cmd/shall
}

run_conformance() {
  local py
  py="$(command -v python3 || true)"
  require_tool python3 "$py"

  if [ ! -f tests/run.py ]; then
    echo "ERROR: tests/run.py not found (is the tests submodule initialized?)" >&2
    exit 1
  fi

  echo "==> build & shared conformance tests"
  build_shall
  "$py" tests/run.py ./bin/shall
}

run_outdated() {
  if ! { [ -d requirements/.git ] || [ -f requirements/.git ]; }; then
    echo "ERROR: requirements/ submodule is not initialized" >&2
    exit 1
  fi

  echo "==> build & shall outdated (all anchors)"
  build_shall
  grep -rhoE '[ghjkmnpqrstvwxyz]{16}:[0-9a-f]{64}' cmd/ internal/ questions.md progress.md coverage.md \
    | sort -u \
    | (cd requirements && ../bin/shall outdated - --json)
}

cmd="${1:-all}"
case "$cmd" in
  lint)
    run_lint
    ;;
  vuln)
    run_vuln
    ;;
  test)
    run_test
    ;;
  conformance)
    run_conformance
    ;;
  outdated)
    run_outdated
    ;;
  all)
    run_lint
    run_vuln
    run_test
    run_conformance
    run_outdated
    echo "==> all checks passed"
    ;;
  *)
    echo "Usage: $0 [lint|vuln|test|conformance|outdated|all]" >&2
    exit 1
    ;;
esac
