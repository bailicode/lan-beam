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

Write-Host "==> [4/4] Unit & integration tests" -ForegroundColor Cyan
& go test -count=1 ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed" }

Write-Host "ALL CHECKS PASSED" -ForegroundColor Green
