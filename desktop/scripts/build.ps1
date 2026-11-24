# Aldux Proxy Desktop - Windows Build Script
# Usage:
#   .\scripts\build.ps1 -Help
#   .\scripts\build.ps1 win      # Build Windows NSIS installer
#   .\scripts\build.ps1 mac      # Build macOS DMG (cross-compile Go)
#   .\scripts\build.ps1 linux    # Build Linux AppImage
#   .\scripts\build.ps1 all      # Build all platforms
param(
    [Parameter(Position=0)]
    [ValidateSet("win","mac","linux","all")]
    [string]$Target = "win",

    [Alias("h")]
    [switch]$Help
)

# --- Help (handled first: never run a build when help is requested) ---
if ($Help) {
    @"
Usage: .\scripts\build.ps1 <target> [-Help]

Targets:
  win     Build Windows NSIS installer (default)
  mac     Build macOS DMG
  linux   Build Linux AppImage
  all     Build all platforms (win + mac + linux)

Options:
  -h, -Help, --help   Show this help message and exit

Examples:
  .\scripts\build.ps1
  .\scripts\build.ps1 win
  .\scripts\build.ps1 all
"@
    exit 0
}

$ErrorActionPreference = "Stop"

# --- Locate the desktop directory ---
# This script lives in desktop/scripts/, so switch to desktop/ as working dir
$scriptDir = $PSScriptRoot
$desktopDir = (Get-Item (Join-Path $scriptDir "..")).FullName
Set-Location $desktopDir

# --- Platform ownership ---
# electron-builder can only build DMG / AppImage on the target OS:
#   - Non-Windows: delegate everything to build.sh (macOS produces arm64 + x64 DMGs)
#   - Windows: only the win installer
if ($env:OS -ne "Windows_NT") {
    Write-Host "Delegating to build.sh ($Target)..." -ForegroundColor Yellow
    & bash (Join-Path $scriptDir "build.sh") $Target
    exit $LASTEXITCODE
}
if ($Target -ne "win") {
    if ($Target -eq "all") {
        Write-Host "[WARN] Windows only builds the win installer. Run ./scripts/build.sh on macOS / Linux for those targets." -ForegroundColor Yellow
    } else {
        Write-Host "[ERROR] Windows can only package the win installer." -ForegroundColor Red
        Write-Host "        macOS DMG      : run ./scripts/build.sh mac on macOS" -ForegroundColor Yellow
        Write-Host "        Linux AppImage : run ./scripts/build.sh linux on Linux" -ForegroundColor Yellow
        exit 1
    }
}

# --- Dependency check ---
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "   Aldux Proxy Desktop Build ($Target)" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan

$missing = @()
if (-not (Test-Path "node_modules/electron")) { $missing += "electron (run: npm install)" }
if (-not (Test-Path "node_modules/typescript")) { $missing += "typescript (run: npm install)" }
if (-not (Test-Path "node_modules/vite")) { $missing += "vite (run: npm install)" }
if (-not (Test-Path "node_modules/.bin/electron-builder")) { $missing += "electron-builder (run: npm install)" }
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { $missing += "Go toolchain (install Go >= 1.21)" }
if ($missing.Count -gt 0) {
    Write-Host "[ERROR] Missing dependencies:" -ForegroundColor Red
    $missing | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    exit 1
}
Write-Host "   Dependency check passed" -ForegroundColor Green

# --- Mirror acceleration (for slow networks) ---
$env:ELECTRON_MIRROR = "https://npmmirror.com/mirrors/electron/"
$env:ELECTRON_BUILDER_BINARIES_MIRROR = "https://npmmirror.com/mirrors/electron-builder-binaries/"

# --- Auto-update publish URL ---
# electron-builder resolves publish.url at build time; use a placeholder default
# when unset. Override for real releases via:
#   $env:UPDATE_SERVER_URL="https://your-server/updates"
if (-not $env:UPDATE_SERVER_URL) { $env:UPDATE_SERVER_URL = "https://aldux-proxy.com/updates" }

# --- Clean old build artifacts ---
Write-Host "[1/3] Cleaning old build artifacts..." -ForegroundColor Yellow
$ErrorActionPreference = "SilentlyContinue"
if (Test-Path "dist") { Remove-Item -Recurse -Force "dist" }
if (Test-Path "release") { Remove-Item -Recurse -Force "release" }
Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue
$ErrorActionPreference = "Stop"
Write-Host "   Done" -ForegroundColor Green

# --- Build frontend ---
Write-Host "[2/3] Building frontend (renderer + main process)..." -ForegroundColor Yellow
& npm run build:renderer
if ($LASTEXITCODE -ne 0) { Write-Host "   Renderer build failed!" -ForegroundColor Red; exit 1 }

& npm run build:main
if ($LASTEXITCODE -ne 0) { Write-Host "   Main process build failed!" -ForegroundColor Red; exit 1 }
Write-Host "   Done" -ForegroundColor Green

# --- Target platforms ---
$platforms = @("win")

$total = $platforms.Count
$step = 0
$rootDir = (Get-Item "..").FullName

Write-Host "[3/3] Packaging platforms: $($platforms -join ', ')" -ForegroundColor Yellow

foreach ($platform in $platforms) {
    $step++
    Write-Host ""
    Write-Host "==========================================" -ForegroundColor Cyan
    Write-Host "  [$step/$total] Building $platform" -ForegroundColor Cyan
    Write-Host "==========================================" -ForegroundColor Cyan

    # Clean Go binaries from the previous round
    $ErrorActionPreference = "SilentlyContinue"
    Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
    Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
    Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
    Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue
    $ErrorActionPreference = "Stop"

    Push-Location $rootDir

    switch ($platform) {
        "win" {
            Write-Host "  -> Cross-compiling Go binaries (windows/amd64)..." -ForegroundColor Gray
            # Console subsystem is kept: the elevated helper hides its own console
            # window at startup (see console_windows.go), so no black window lingers.
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend.exe" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Host "  Go backend build failed!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client.exe" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Host "  Go client build failed!" -ForegroundColor Red; exit 1 }
            Pop-Location
            $ebFlag = "--win"

            # --- wintun.dll (Windows TUN driver): not tracked in git, fetched and verified on demand ---
            # Must sit next to aldux-proxy-backend.exe so the helper can load it via LoadLibraryEx.
            $wintunDll = Join-Path $desktopDir "assets\wintun\wintun.dll"
            if (-not (Test-Path $wintunDll)) {
                Write-Host "  -> Fetching wintun 0.14.1 (TUN driver)..." -ForegroundColor Gray
                $wintunTmp = Join-Path $env:TEMP "aldux-wintun-0.14.1"
                $wintunZip = Join-Path $wintunTmp "wintun.zip"
                New-Item -ItemType Directory -Force -Path $wintunTmp | Out-Null
                try {
                    Invoke-WebRequest -Uri "https://www.wintun.net/builds/wintun-0.14.1.zip" -OutFile $wintunZip -UseBasicParsing
                    $hash = (Get-FileHash $wintunZip -Algorithm SHA256).Hash.ToLower()
                    if ($hash -ne "07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51") {
                        Write-Host "  [ERROR] wintun.zip SHA256 mismatch: $hash" -ForegroundColor Red
                        exit 1
                    }
                    Expand-Archive -Path $wintunZip -DestinationPath $wintunTmp -Force
                    New-Item -ItemType Directory -Force -Path (Split-Path $wintunDll) | Out-Null
                    Copy-Item (Join-Path $wintunTmp "wintun\bin\amd64\wintun.dll") $wintunDll -Force
                } catch {
                    Write-Host "  [ERROR] Failed to fetch wintun.dll: $_" -ForegroundColor Red
                    Write-Host "          Manually place wintun 0.14.1 amd64 DLL at: $wintunDll" -ForegroundColor Red
                    exit 1
                }
            }
            if (-not (Test-Path $wintunDll)) {
                Write-Host "  [ERROR] Missing wintun.dll: $wintunDll" -ForegroundColor Red
                exit 1
            }
            Write-Host "  wintun.dll ready" -ForegroundColor Green
        }
    }

    # Verify build artifacts
    $artifacts = @(
        @{ p = "aldux-proxy-backend.exe"; what = "Go backend" },
        @{ p = "aldux-proxy-client.exe"; what = "Go client" }
    )
    foreach ($a in $artifacts) {
        if (-not (Test-Path $a.p)) {
            Write-Host "  [ERROR] Missing artifact: $($a.what) ($($a.p))" -ForegroundColor Red
            exit 1
        }
    }
    Write-Host "  Artifact verification passed" -ForegroundColor Green

    Write-Host "  -> Running electron-builder $ebFlag..." -ForegroundColor Gray
    & npx electron-builder $ebFlag --publish never
    if ($LASTEXITCODE -ne 0) {
        Write-Host "  electron-builder $ebFlag failed! (exit=$LASTEXITCODE)" -ForegroundColor Red
        exit 1
    }
    Write-Host "  [OK] $platform build complete" -ForegroundColor Green
}

# --- Clean up temporary Go binaries ---
$ErrorActionPreference = "SilentlyContinue"
Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue

# --- Summary ---
Write-Host ""
Write-Host "==========================================" -ForegroundColor Cyan
Write-Host "  Build complete! Output directory: release\" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Get-ChildItem "release\" -File 2>$null | ForEach-Object {
    Write-Host ("  {0,-45} {1:N1} MB" -f $_.Name, ($_.Length / 1MB)) -ForegroundColor Gray
}
