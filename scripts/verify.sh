#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${repo_root}"

unformatted="$(gofmt -l .)"
if [[ -n "${unformatted}" ]]; then
  echo "unformatted Go files:" >&2
  echo "${unformatted}" >&2
  exit 1
fi

go vet ./...
go test -count=1 ./...
go build -o /tmp/terraform-provider-nimbus-verify .
rm -f /tmp/terraform-provider-nimbus-verify
echo "provider verification passed"
