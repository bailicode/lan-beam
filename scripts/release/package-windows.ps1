param(
    [string]$Version = "1.1.0",
    [ValidateSet("x64", "arm64", "all")]
    [string]$Arch = "all",
    [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Set-Location $RepoRoot

$Version = $Version.Trim()
if ($Version.StartsWith("v")) {
    $Version = $Version.Substring(1)
}
if ([string]::IsNullOrWhiteSpace($Version)) {
    throw "Version cannot be empty"
}

$ViVersion = (& go run ./cmd/release-helper winver --version $Version).Trim()
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($ViVersion)) {
    throw "Failed to normalize Windows VIProductVersion from '$Version'"
}

function Find-MakeNSIS {
    $cmd = Get-Command makensis -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $candidates = @(
        "C:\Program Files (x86)\NSIS\makensis.exe",
        "C:\Program Files\NSIS\makensis.exe"
    )
    foreach ($c in $candidates) {
        if (Test-Path $c) { return $c }
    }
    throw "makensis not found. Install NSIS 3 (e.g. 'choco install nsis -y' or 'scoop install nsis')."
}

$MakeNSIS = Find-MakeNSIS
$OutDirFull = [System.IO.Path]::GetFullPath((Join-Path $RepoRoot $OutDir))
New-Item -ItemType Directory -Force -Path $OutDirFull | Out-Null

$StageRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("lanbeam-win-pkg-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $StageRoot | Out-Null

$Targets = @()
if ($Arch -eq "all" -or $Arch -eq "x64") {
    $Targets += @{ Name = "x64"; GoArch = "amd64" }
}
if ($Arch -eq "all" -or $Arch -eq "arm64") {
    $Targets += @{ Name = "arm64"; GoArch = "arm64" }
}

try {
    $sysoArch = if ($Arch -eq "x64") { "amd64" } else { $Arch }
    Write-Host "==> [Windows] Generating COFF icon resources (.syso)..." -ForegroundColor Cyan
    & go run ./cmd/release-helper syso --ico (Join-Path $RepoRoot "internal\desktop\assets\lanbeam.ico") --arch $sysoArch --out-dir $RepoRoot
    if ($LASTEXITCODE -ne 0) { throw "syso generation failed" }

    foreach ($t in $Targets) {
        $archName = $t.Name
        $goArch = $t.GoArch
        $binDir = Join-Path $StageRoot $archName
        New-Item -ItemType Directory -Force -Path $binDir | Out-Null
        $binPath = Join-Path $binDir "LanBeam.exe"

        Write-Host "==> [Windows/$archName] Building LanBeam.exe v$Version (zero CGO)..." -ForegroundColor Cyan
        $env:CGO_ENABLED = "0"
        $env:GOOS = "windows"
        $env:GOARCH = $goArch
        $ldflags = "-s -w -H=windowsgui -X main.appVersion=$Version"
        & go build -trimpath -ldflags $ldflags -o $binPath .
        if ($LASTEXITCODE -ne 0) { throw "go build failed for windows/$goArch" }
        Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue

        Write-Host "==> [Windows/$archName] Packaging Portable ZIP..." -ForegroundColor Cyan
        & go run ./cmd/release-helper portable `
            --os windows `
            --arch $archName `
            --version $Version `
            --binary $binPath `
            --license (Join-Path $RepoRoot "LICENSE") `
            --out-dir $OutDirFull
        if ($LASTEXITCODE -ne 0) { throw "portable packaging failed for windows/$archName" }

        $setupFile = Join-Path $OutDirFull "LanBeam-$Version-windows-$archName-Setup.exe"
        Write-Host "==> [Windows/$archName] Building NSIS installer: $setupFile" -ForegroundColor Cyan
        & $MakeNSIS `
            /V2 `
            /INPUTCHARSET UTF8 `
            "/DAPP_NAME=LanBeam" `
            "/DAPP_VERSION=$Version" `
            "/DVI_VERSION=$ViVersion" `
            "/DARCH=$archName" `
            "/DBINARY_PATH=$binPath" `
            "/DICON_PATH=$(Join-Path $RepoRoot 'internal\desktop\assets\lanbeam.ico')" `
            "/DLICENSE_PATH=$(Join-Path $RepoRoot 'LICENSE')" `
            "/DOUT_FILE=$setupFile" `
            (Join-Path $RepoRoot "packaging\windows\installer.nsi")
        if ($LASTEXITCODE -ne 0) { throw "makensis failed for windows/$archName" }
    }
}
finally {
    Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
    Remove-Item -Force (Join-Path $RepoRoot "resource_windows_amd64.syso"), (Join-Path $RepoRoot "resource_windows_arm64.syso") -ErrorAction SilentlyContinue
    if (Test-Path $StageRoot) {
        Remove-Item -Recurse -Force $StageRoot -ErrorAction SilentlyContinue
    }
}

Write-Host "==> Windows artifacts generated in $OutDirFull" -ForegroundColor Green
Get-ChildItem $OutDirFull -Filter "LanBeam-$Version-windows-*" | ForEach-Object {
    Write-Host ("    {0} ({1:N0} bytes)" -f $_.Name, $_.Length)
}
