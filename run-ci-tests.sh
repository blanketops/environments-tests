#!/usr/bin/env bash
# Local test runner that mimics CI (fake-grpc-suite.yml)
# Usage: ./run-ci-tests.sh [test_path] [test_run_filter]
#   test_path: defaults to "./tests/fake/... ./tests/grpc/... ./tests/benchmark/... ./tests/profile/... ./tests/data/..."
#   test_run_filter: optional -run filter for go test

set -euo pipefail

TEST_PATH="${1:-./tests/fake/... ./tests/grpc/... ./tests/benchmark/... ./tests/profile/... ./tests/data/...}"
TEST_RUN="${2:-}"

echo "Running tests with:"
echo "  TEST_PATH: $TEST_PATH"
echo "  TEST_RUN:  $TEST_RUN"

mkdir -p reports
: > reports/test-output.json

RUN_ARGS=()
if [ -n "$TEST_RUN" ]; then
  RUN_ARGS=(-run "$TEST_RUN")
fi

# shellcheck disable=SC2086 # TEST_PATH may list several patterns
GINKGO_PKGS=$(go list -f '{{.ImportPath}} {{join .TestImports " "}} {{join .XTestImports " "}}' $TEST_PATH \
  | awk '/ github.com\/onsi\/ginkgo\/v2( |$)/ {print $1}')
# shellcheck disable=SC2086
OTHER_PKGS=$(go list $TEST_PATH | grep -vxF -e "${GINKGO_PKGS:-^}" || true)

run_tests() {
  # Run grpc tests sequentially to avoid concurrent modification race conditions
  local extra_args=()
  if [[ "$*" == *"/tests/grpc/"* ]]; then
    extra_args+=(-p=1)
  fi
  go test "$@" "${RUN_ARGS[@]}" "${extra_args[@]}" -v -count=1 -timeout 10m -json 2>&1 \
    | tee -a reports/test-output.json
  return "${PIPESTATUS[0]}"
}

run_tests_sequential() {
  # Run each package sequentially (one at a time)
  # Separate packages from flags (flags start with -)
  local pkgs=()
  local flags=()
  for arg in "$@"; do
    if [[ "$arg" == -* ]]; then
      flags+=("$arg")
    else
      pkgs+=("$arg")
    fi
  done
  for pkg in "${pkgs[@]}"; do
    run_tests "$pkg" "${flags[@]}" || return 1
  done
}

status=0
if [ -n "$GINKGO_PKGS" ]; then
  # shellcheck disable=SC2086 # one argument per package
  # Run grpc ginkgo packages sequentially to avoid race conditions
  if echo "$GINKGO_PKGS" | grep -q "/tests/grpc/"; then
    run_tests_sequential $GINKGO_PKGS -ginkgo.json-report=ginkgo-report.json || status=1
  else
    run_tests $GINKGO_PKGS -ginkgo.json-report=ginkgo-report.json || status=1
  fi
fi
if [ -n "$OTHER_PKGS" ]; then
  # shellcheck disable=SC2086
  # Run grpc packages sequentially to avoid race conditions
  if echo "$OTHER_PKGS" | grep -q "/tests/grpc/"; then
    run_tests_sequential $OTHER_PKGS || status=1
  else
    run_tests $OTHER_PKGS || status=1
  fi
fi

exit "$status"