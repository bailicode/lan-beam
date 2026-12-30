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
  node --check internal/share/web/ui-icons.js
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
if ! grep -Eq 'opts\.NoDirShare[[:space:]]*=[[:space:]]*true' main.go; then
  echo 'ERROR: desktop startup must default to no shared directory (opts.NoDirShare = true)' >&2
  exit 1
fi
if ! grep -Eq 'PutAreDefaultContextMenusEnabled\(false\)' internal/desktop/webview2_mem_windows.go ||
  grep -Eq 'PutAreDefaultContextMenusEnabled\(true\)' internal/desktop/webview2_mem_windows.go; then
  echo 'ERROR: WebView2 default context menus must stay disabled (PutAreDefaultContextMenusEnabled(false))' >&2
  exit 1
fi

for forbidden in 'http.Get' 'http.Post' 'http.Client' 'net.Dial' 'net/http'; do
  if grep -Fq "$forbidden" internal/share/network.go; then
    echo "ERROR: network detector must stay local-only and outbound-free; found '$forbidden' in network.go" >&2
    exit 1
  fi
done
if ! grep -Fq 'id="network-guard-modal"' internal/share/web/index.html ||
  ! grep -Fq '/api/host/network' internal/share/web/app.js; then
  echo 'ERROR: host network guard modal and /api/host/network wiring must remain present' >&2
  exit 1
fi

if ! grep -Fq 'actions/deploy-pages@v5' .github/workflows/pages.yml ||
  ! grep -Fq 'cloudflare/wrangler-action@v4' .github/workflows/cloudflare-pages.yml ||
  ! grep -Fq 'CLOUDFLARE_API_TOKEN' .github/workflows/cloudflare-pages.yml ||
  ! grep -Fq 'CLOUDFLARE_ACCOUNT_ID' .github/workflows/cloudflare-pages.yml ||
  ! grep -Fq 'pages deploy ./landing --project-name=lanbeam' .github/workflows/cloudflare-pages.yml ||
  ! grep -Fq 'lanbeam.bailicode.com' .github/workflows/cloudflare-pages.yml; then
  echo 'ERROR: GitHub Pages + Cloudflare Pages dual deployment guardrails violated' >&2
  exit 1
fi
if ! grep -Fq '"https://lanbeam.bailicode.com/"' internal/share/manager.go ||
  grep -Fq '"http://lanbeam.bailicode.com/"' internal/share/manager.go; then
  echo 'ERROR: official website allowlist must use https://lanbeam.bailicode.com/' >&2
  exit 1
fi
if command -v python3 >/dev/null 2>&1 && python3 -c 'import yaml' >/dev/null 2>&1; then
  python3 -c 'import yaml,sys; [yaml.safe_load(open(p,encoding="utf-8")) for p in sys.argv[1:]]' \
    .github/workflows/pages.yml .github/workflows/cloudflare-pages.yml
else
  echo "  [skip] python3/PyYAML not found; skipping workflow YAML syntax check"
fi

echo "==> [4/4] Unit & integration tests"
go test -race -count=1 ./...

echo "ALL CHECKS PASSED"
