$ErrorActionPreference = "Stop"

Set-Location (Split-Path -Parent $PSScriptRoot)

Write-Host "==> [1/4] Format check (gofmt)" -ForegroundColor Cyan
$unformatted = & gofmt -l .
if ($LASTEXITCODE -ne 0) { throw "gofmt failed" }
if ($unformatted) {
    Write-Host "ERROR: The following Go files need gofmt:" -ForegroundColor Red
    $unformatted | ForEach-Object { Write-Host "  $_" -ForegroundColor Red }
    exit 1
}

Write-Host "==> [2/4] Static check (go vet)" -ForegroundColor Cyan
& go vet ./...
if ($LASTEXITCODE -ne 0) { throw "go vet failed" }

Write-Host "==> [3/4] Frontend & boundary check" -ForegroundColor Cyan
$node = Get-Command node -ErrorAction SilentlyContinue
if ($node) {
    & $node.Source --check "internal/share/web/i18n.js"
    if ($LASTEXITCODE -ne 0) { throw "frontend i18n.js syntax check failed" }
    & $node.Source --check "internal/share/web/sensitive.js"
    if ($LASTEXITCODE -ne 0) { throw "frontend sensitive.js syntax check failed" }
    & $node.Source --check "internal/share/web/webrtc.js"
    if ($LASTEXITCODE -ne 0) { throw "frontend webrtc.js syntax check failed" }
    & $node.Source --check "internal/share/web/ui-icons.js"
    if ($LASTEXITCODE -ne 0) { throw "frontend ui-icons.js syntax check failed" }
    & $node.Source --check "internal/share/web/app.js"
    if ($LASTEXITCODE -ne 0) { throw "frontend JS syntax check failed" }
} else {
    Write-Host "  [skip] node not found; skipping JS syntax check" -ForegroundColor Yellow
}

$serverGo = Get-Content -Raw "internal/share/server.go"
if ($serverGo -notmatch "ReadTimeout:\s*0" -or $serverGo -notmatch "WriteTimeout:\s*0") {
    Write-Host "ERROR: internal/share/server.go must keep ReadTimeout: 0 and WriteTimeout: 0 for large transfers/SSE" -ForegroundColor Red
    exit 1
}
$managerPath = "internal/share/manager.go"
if (Test-Path $managerPath) {
    $managerGo = Get-Content -Raw $managerPath
    if ($managerGo -notmatch "ReadTimeout:\s*0" -or $managerGo -notmatch "WriteTimeout:\s*0") {
        Write-Host "ERROR: internal/share/manager.go must keep ReadTimeout: 0 and WriteTimeout: 0 for large transfers/SSE" -ForegroundColor Red
        exit 1
    }
}

$configGo = Get-Content -Raw "internal/share/config.go"
if ($configGo -notmatch 'const\s+DefaultPort\s*=\s*7010' -or $configGo -notmatch 'const\s+DefaultHost\s*=\s*"lan"') {
    Write-Host 'ERROR: internal/share/config.go must keep DefaultPort = 7010 and DefaultHost = "lan"' -ForegroundColor Red
    exit 1
}
$mainGo = Get-Content -Raw "main.go"
if ($configGo -match '"0\.0\.0\.0"' -or $mainGo -match '"0\.0\.0\.0"') {
    Write-Host 'ERROR: security red-line violated: wildcard bind "0.0.0.0" must not appear in config.go or main.go' -ForegroundColor Red
    exit 1
}
if ($mainGo -notmatch 'opts\.NoDirShare\s*=\s*true') {
    Write-Host 'ERROR: desktop startup must default to no shared directory (opts.NoDirShare = true)' -ForegroundColor Red
    exit 1
}
$webviewMemGo = Get-Content -Raw "internal/desktop/webview2_mem_windows.go"
if ($webviewMemGo -notmatch 'PutAreDefaultContextMenusEnabled\(false\)' -or $webviewMemGo -match 'PutAreDefaultContextMenusEnabled\(true\)') {
    Write-Host 'ERROR: WebView2 default context menus must stay disabled (PutAreDefaultContextMenusEnabled(false))' -ForegroundColor Red
    exit 1
}

$networkGo = Get-Content -Raw "internal/share/network.go"
foreach ($forbidden in @('http.Get', 'http.Post', 'http.Client', 'net.Dial', 'net/http')) {
    if ($networkGo -match [regex]::Escape($forbidden)) {
        Write-Host "ERROR: network detector must stay local-only and outbound-free; found '$forbidden' in network.go" -ForegroundColor Red
        exit 1
    }
}
$indexHtml = Get-Content -Raw "internal/share/web/index.html"
$appJs = Get-Content -Raw "internal/share/web/app.js"
if ($indexHtml -notmatch 'id="network-guard-modal"' -or $appJs -notmatch '/api/host/network') {
    Write-Host 'ERROR: host network guard modal and /api/host/network wiring must remain present' -ForegroundColor Red
    exit 1
}

$pagesYml = Get-Content -Raw ".github/workflows/pages.yml"
$cfPagesYml = Get-Content -Raw ".github/workflows/cloudflare-pages.yml"
if ($pagesYml -notmatch 'actions/deploy-pages@v5' -or
    $cfPagesYml -notmatch 'cloudflare/wrangler-action@v4' -or
    $cfPagesYml -notmatch 'CLOUDFLARE_API_TOKEN' -or
    $cfPagesYml -notmatch 'CLOUDFLARE_ACCOUNT_ID' -or
    $cfPagesYml -notmatch 'pages deploy \./landing --project-name=lanbeam' -or
    $cfPagesYml -notmatch 'lanbeam.bailicode.com') {
    Write-Host 'ERROR: GitHub Pages + Cloudflare Pages dual deployment guardrails violated' -ForegroundColor Red
    exit 1
}
if ($managerGo -notmatch '"https://lanbeam.bailicode.com/"' -or $managerGo -match '"http://lanbeam.bailicode.com/"') {
    Write-Host 'ERROR: official website allowlist must use https://lanbeam.bailicode.com/' -ForegroundColor Red
    exit 1
}
$python = Get-Command python -ErrorAction SilentlyContinue
if (-not $python) { $python = Get-Command python3 -ErrorAction SilentlyContinue }
if ($python) {
    & $python.Source -c 'import yaml' 2>$null
    if ($LASTEXITCODE -eq 0) {
        & $python.Source -c 'import yaml,sys; [yaml.safe_load(open(p,''rb'')) for p in sys.argv[1:]]' ".github/workflows/pages.yml" ".github/workflows/cloudflare-pages.yml"
        if ($LASTEXITCODE -ne 0) { throw "workflow YAML syntax check failed" }
    } else {
        Write-Host "  [skip] PyYAML not installed; skipping workflow YAML syntax check" -ForegroundColor Yellow
    }
} else {
    Write-Host "  [skip] python not found; skipping workflow YAML syntax check" -ForegroundColor Yellow
}

Write-Host "==> [4/4] Unit & integration tests" -ForegroundColor Cyan
& go test -count=1 ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed" }

Write-Host "ALL CHECKS PASSED" -ForegroundColor Green
