# Aldux Proxy Desktop — Windows 构建脚本
# 用法:
#   .\scripts\build.ps1 -Help
#   .\scripts\build.ps1 win      # 构建 Windows NSIS
#   .\scripts\build.ps1 mac      # 构建 macOS DMG (交叉编译 Go)
#   .\scripts\build.ps1 linux    # 构建 Linux AppImage
#   .\scripts\build.ps1 all      # 构建全部平台
param(
    [Parameter(Position=0)]
    [ValidateSet("win","mac","linux","all")]
    [string]$Target = "win",

    [Alias("h")]
    [switch]$Help
)

# ─── 帮助（最先处理：任何情况下都不做构建）───
if ($Help) {
    @"
用法: .\scripts\build.ps1 <目标> [-Help]

目标:
  win     构建 Windows NSIS 安装包 (默认)
  mac     构建 macOS DMG
  linux   构建 Linux AppImage
  all     构建全部平台 (win + mac + linux)

选项:
  -h, -Help, --help   显示本帮助并退出

示例:
  .\scripts\build.ps1
  .\scripts\build.ps1 win
  .\scripts\build.ps1 all
"@
    exit 0
}

$ErrorActionPreference = "Stop"

# ─── 定位 desktop 目录 ───
# 脚本位于 desktop/scripts/，需切到 desktop/ 作为工作目录
$scriptDir = $PSScriptRoot
$desktopDir = (Get-Item (Join-Path $scriptDir "..")).FullName
Set-Location $desktopDir

# ─── 依赖检查 ───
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
    Write-Host "[ERROR] 缺少依赖:" -ForegroundColor Red
    $missing | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    exit 1
}
Write-Host "   依赖检查通过" -ForegroundColor Green

# ─── 镜像加速 (国内环境) ───
$env:ELECTRON_MIRROR = "https://npmmirror.com/mirrors/electron/"
$env:ELECTRON_BUILDER_BINARIES_MIRROR = "https://npmmirror.com/mirrors/electron-builder-binaries/"

# ─── 自动更新发布地址 ───
# electron-builder 需要在构建时解析 publish.url，未设置则用占位默认值。
# 实际发布时通过环境变量覆盖: $env:UPDATE_SERVER_URL="https://your-server/updates"
if (-not $env:UPDATE_SERVER_URL) { $env:UPDATE_SERVER_URL = "https://aldux-proxy.com/updates" }

# ─── 清理旧产物 ───
Write-Host "[1/3] 清理旧产物..." -ForegroundColor Yellow
$ErrorActionPreference = "SilentlyContinue"
if (Test-Path "dist") { Remove-Item -Recurse -Force "dist" }
if (Test-Path "release") { Remove-Item -Recurse -Force "release" }
Remove-Item -Force "aldux-proxy-backend" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue
Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue
$ErrorActionPreference = "Stop"
Write-Host "   完成" -ForegroundColor Green

# ─── 构建前端 ───
Write-Host "[2/3] 构建前端 (renderer + main process)..." -ForegroundColor Yellow
& npm run build:renderer
if ($LASTEXITCODE -ne 0) { Write-Host "   renderer 构建失败!" -ForegroundColor Red; exit 1 }

& npm run build:main
if ($LASTEXITCODE -ne 0) { Write-Host "   main process 构建失败!" -ForegroundColor Red; exit 1 }
Write-Host "   完成" -ForegroundColor Green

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

Write-Host "[3/3] 打包平台: $($platforms -join ', ')" -ForegroundColor Yellow

foreach ($platform in $platforms) {
    $step++
    Write-Host ""
    Write-Host "==========================================" -ForegroundColor Cyan
    Write-Host "  [$step/$total] 构建 $platform" -ForegroundColor Cyan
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
            Write-Host "  → 交叉编译 Go 二进制 (windows/amd64)..." -ForegroundColor Gray
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend.exe" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Host "  Go backend 构建失败!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client.exe" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Host "  Go client 构建失败!" -ForegroundColor Red; exit 1 }
            Pop-Location
            $ebFlag = "--win"
        }
        "mac" {
            Write-Host "  → 交叉编译 Go 二进制 (darwin/arm64)..." -ForegroundColor Gray
            $env:GOOS = "darwin"; $env:GOARCH = "arm64"
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go backend 构建失败!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go client 构建失败!" -ForegroundColor Red; exit 1 }
            $env:GOOS = ""; $env:GOARCH = ""
            Pop-Location
            $ebFlag = "--mac"
        }
        "linux" {
            Write-Host "  → 交叉编译 Go 二进制 (linux/amd64)..." -ForegroundColor Gray
            $env:GOOS = "linux"; $env:GOARCH = "amd64"
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-backend" ".\desktop\go-backend"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go backend 构建失败!" -ForegroundColor Red; exit 1 }
            & go build -ldflags="-s -w" -o "desktop\aldux-proxy-client" ".\client\cmd\cli"
            if ($LASTEXITCODE -ne 0) { $env:GOOS=""; $env:GOARCH=""; Pop-Location; Write-Host "  Go client 构建失败!" -ForegroundColor Red; exit 1 }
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
            Write-Host "  [ERROR] 缺少产物: $($a.what) ($($a.p))" -ForegroundColor Red
            exit 1
        }
    }
    Write-Host "  产物验证通过" -ForegroundColor Green

    Write-Host "  → 运行 electron-builder $ebFlag..." -ForegroundColor Gray
    & npx electron-builder $ebFlag --publish never
    if ($LASTEXITCODE -ne 0) {
        Write-Host "  electron-builder $ebFlag 失败! (exit=$LASTEXITCODE)" -ForegroundColor Red
        exit 1
    }
    Write-Host "  ✓ $platform 构建完成" -ForegroundColor Green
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
Write-Host "  构建完成! 产物目录: release\" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Get-ChildItem "release\" -File 2>$null | ForEach-Object {
    Write-Host ("  {0,-45} {1:N1} MB" -f $_.Name, ($_.Length / 1MB)) -ForegroundColor Gray
}
