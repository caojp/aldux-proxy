# Aldux Proxy Desktop — Windows 构建脚本
# 用法:
#   .\build.ps1              # 默认构建 Windows
#   .\build.ps1 win          # 构建 Windows NSIS
#   .\build.ps1 mac          # 构建 macOS DMG (交叉编译 Go, 需要 electron-builder --mac)
#   .\build.ps1 linux        # 构建 Linux AppImage
#   .\build.ps1 all          # 构建全部平台
param(
    [Parameter(Position=0)]
    [ValidateSet("win","mac","linux","all")]
    [string]$Target = "win"
)

$ErrorActionPreference = "Stop"

Set-Location $PSScriptRoot

# ─── 依赖检查 ───
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "   Aldux Proxy Desktop Build ($Target)" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan

$missing = @()
if (-not (Test-Path "node_modules/electron")) { $missing += "electron (run: npm install)" }
if (-not (Test-Path "node_modules/typescript")) { $missing += "typescript (run: npm install)" }
if (-not (Test-Path "node_modules/vite")) { $missing += "vite (run: npm install)" }
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { $missing += "Go toolchain (install Go >= 1.21)" }
if ($missing.Count -gt 0) {
    Write-Host "[ERROR] Missing dependencies:" -ForegroundColor Red
    $missing | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    exit 1
}
Write-Host "   All dependencies OK." -ForegroundColor Green

# ─── 镜像加速 (国内环境) ───
$env:ELECTRON_MIRROR = "https://npmmirror.com/mirrors/electron/"
$env:ELECTRON_BUILDER_BINARIES_MIRROR = "https://npmmirror.com/mirrors/electron-builder-binaries/"

# ─── 清理旧产物 ───
Write-Host "[1] Cleaning old build files..." -ForegroundColor Yellow
$ErrorActionPreference = "SilentlyContinue"
if (Test-Path "dist") { Remove-Item -Recurse -Force "dist" }
if (Test-Path "release") { Remove-Item -Recurse -Force "release" }
Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue
$ErrorActionPreference = "Stop"
Write-Host "   Done!" -ForegroundColor Green

# ─── 构建前端 ───
Write-Host "[2] Building renderer..." -ForegroundColor Yellow
& npm run build:renderer
if ($LASTEXITCODE -ne 0) { Write-Host "   Renderer build failed!" -ForegroundColor Red; exit 1 }

Write-Host "[3] Building main process..." -ForegroundColor Yellow
& npm run build:main
if ($LASTEXITCODE -ne 0) { Write-Host "   Main process build failed!" -ForegroundColor Red; exit 1 }
Write-Host "   Done!" -ForegroundColor Green

# ─── 确定目标平台 ───
$platforms = @()
switch ($Target) {
    "win"   { $platforms = @("win") }
    "mac"   { $platforms = @("mac") }
    "linux" { $platforms = @("linux") }
    "all"   { $platforms = @("win","mac","linux") }
}

$total = $platforms.Count
$step = 0
$rootDir = (Get-Item "..").FullName

foreach ($platform in $platforms) {
    $step++
    Write-Host ""
    Write-Host "==========================================" -ForegroundColor Cyan
    Write-Host "  [$step/$total] Building $platform" -ForegroundColor Cyan
    Write-Host "==========================================" -ForegroundColor Cyan

    # 清理上一轮的 Go 二进制
    $ErrorActionPreference = "SilentlyContinue"
    Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
    Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
    Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
    Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue
    $ErrorActionPreference = "Stop"

    Push-Location $rootDir

    switch ($platform) {
        "win" {
            Write-Host "  -> Building Go binaries (windows/amd64)..." -ForegroundColor Gray
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend.exe" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Host "  Go backend build failed!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client.exe" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Host "  Go client build failed!" -ForegroundColor Red; exit 1 }
            Pop-Location
            $ebFlag = "--win"
        }
        "mac" {
            Write-Host "  -> Cross-compiling Go binaries (darwin/arm64)..." -ForegroundColor Gray
            $env:GOOS = "darwin"; $env:GOARCH = "arm64"
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go backend build failed!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go client build failed!" -ForegroundColor Red; exit 1 }
            $env:GOOS = ""; $env:GOARCH = ""
            Pop-Location
            $ebFlag = "--mac"
        }
        "linux" {
            Write-Host "  -> Cross-compiling Go binaries (linux/amd64)..." -ForegroundColor Gray
            $env:GOOS = "linux"; $env:GOARCH = "amd64"
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go backend build failed!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go client build failed!" -ForegroundColor Red; exit 1 }
            $env:GOOS = ""; $env:GOARCH = ""
            Pop-Location
            $ebFlag = "--linux"
        }
    }

    # 验证产物
    $artifacts = @()
    if ($platform -eq "win") {
        $artifacts = @(
            @{ p = "aldux-proxy-backend.exe"; what = "Go backend" },
            @{ p = "aldux-proxy-client.exe"; what = "Go client" }
        )
    } else {
        $artifacts = @(
            @{ p = "aldux-proxy-backend"; what = "Go backend" },
            @{ p = "aldux-proxy-client"; what = "Go client" }
        )
    }
    foreach ($a in $artifacts) {
        if (-not (Test-Path $a.p)) {
            Write-Host "  [ERROR] Missing: $($a.what) ($($a.p))" -ForegroundColor Red
            exit 1
        }
    }
    Write-Host "  Artifacts OK." -ForegroundColor Green

    Write-Host "  -> Running electron-builder $ebFlag..." -ForegroundColor Gray
    & npx electron-builder $ebFlag --publish never
    if ($LASTEXITCODE -ne 0) {
        Write-Host "  electron-builder $ebFlag failed! (exit=$LASTEXITCODE)" -ForegroundColor Red
        exit 1
    }
    Write-Host "  $platform build complete." -ForegroundColor Green
}

# ─── 清理临时 Go 二进制 ───
$ErrorActionPreference = "SilentlyContinue"
Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue

# ─── 汇总 ───
Write-Host ""
Write-Host "==========================================" -ForegroundColor Cyan
Write-Host "  Build complete! Output: release\" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Get-ChildItem "release\" -File 2>$null | ForEach-Object {
    Write-Host ("  {0,-45} {1:N1} MB" -f $_.Name, ($_.Length / 1MB)) -ForegroundColor Gray
}
