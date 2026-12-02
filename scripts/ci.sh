#!/bin/bash
# Local CI quality gates for DragonCloudSync.
# Keep in sync with .github/workflows/ci.yml — both must pass before merge.
set -euo pipefail

echo "==> Checking formatting"
test -z "$(gofmt -l .)"

echo "==> Vetting"
go vet ./...

echo "==> Building"
go build ./...

echo "==> Testing (with coverage)"
go test -coverprofile=coverage.out ./...

echo "==> All CI checks passed"
