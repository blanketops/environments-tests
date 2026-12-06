#!/usr/bin/env bash
# Quick test runner for fake environments tests (the main fix)
# Usage: ./run-env-fake-tests.sh

set -euo pipefail

TEST_PATH="./tests/fake/environments/..."

echo "Running fake/environments tests..."

mkdir -p reports
: > reports/test-output.json

# shellcheck disable=SC2086
GINKGO_PKGS=$(go list -f '{{.ImportPath}} {{join .TestImports " "}} {{join .XTestImports " "}}' $TEST_PATH \
  | awk '/ github.com\/onsi\/ginkgo\/v2( |$)/ {print $1}')
# shellcheck disable=SC2086
OTHER_PKGS=$(go list $TEST_PATH | grep -vxF -e "${GINKGO_PKGS:-^}" || true)

run_tests() {
  go test "$@" -v -count=1 -timeout 10m -json 2>&1 \
    | tee -a reports/test-output.json
  return "${PIPESTATUS[0]}"
}

status=0
if [ -n "$GINKGO_PKGS" ]; then
  # shellcheck disable=SC2086 # one argument per package
  run_tests $GINKGO_PKGS -ginkgo.json-report=ginkgo-report.json || status=1
fi
if [ -n "$OTHER_PKGS" ]; then
  # shellcheck disable=SC2086
  run_tests $OTHER_PKGS || status=1
fi

exit "$status"