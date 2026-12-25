#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

echo "==> [1/4] Format check (gofmt)"
unformatted="$(gofmt -l .)"
if [[ -n "$unformatted" ]]; then
  echo "ERROR: The following Go files need gofmt:" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "==> [2/4] Static check (go vet)"
go vet ./...

echo "==> [3/4] Frontend & boundary check"
if command -v node >/dev/null 2>&1; then
  node --check internal/share/web/i18n.js
  node --check internal/share/web/sensitive.js
  node --check internal/share/web/webrtc.js
  node --check internal/share/web/app.js
else
  echo "  [skip] node not found; skipping JS syntax check"
fi

if ! grep -Eq 'ReadTimeout:[[:space:]]*0' internal/share/server.go || ! grep -Eq 'WriteTimeout:[[:space:]]*0' internal/share/server.go; then
  echo "ERROR: internal/share/server.go must keep ReadTimeout: 0 and WriteTimeout: 0 for large transfers/SSE" >&2
  exit 1
fi
if [[ -f internal/share/manager.go ]]; then
  if ! grep -Eq 'ReadTimeout:[[:space:]]*0' internal/share/manager.go || ! grep -Eq 'WriteTimeout:[[:space:]]*0' internal/share/manager.go; then
    echo "ERROR: internal/share/manager.go must keep ReadTimeout: 0 and WriteTimeout: 0 for large transfers/SSE" >&2
    exit 1
  fi
fi

if ! grep -Eq 'const[[:space:]]+DefaultPort[[:space:]]*=[[:space:]]*7010' internal/share/config.go || ! grep -Eq 'const[[:space:]]+DefaultHost[[:space:]]*=[[:space:]]*"lan"' internal/share/config.go; then
  echo 'ERROR: internal/share/config.go must keep DefaultPort = 7010 and DefaultHost = "lan"' >&2
  exit 1
fi
if grep -Fq '"0.0.0.0"' internal/share/config.go main.go; then
  echo 'ERROR: security red-line violated: wildcard bind "0.0.0.0" must not appear in config.go or main.go' >&2
  exit 1
fi

echo "==> [4/4] Unit & integration tests"
go test -race -count=1 ./...

echo "ALL CHECKS PASSED"
