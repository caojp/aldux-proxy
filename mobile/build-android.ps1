<#
.SYNOPSIS
    Builds the Aldux Proxy Android application.

.DESCRIPTION
    This script compiles the Go core library to AAR and builds the Flutter APK.

.PARAMETER BuildMode
    Build mode: debug, profile, or release. Default is debug.

.PARAMETER SkipGoBuild
    Skip building the Go core library.

.PARAMETER SkipFlutterBuild
    Skip building the Flutter APK.

.NOTES
    Prerequisites:
    1. Go (amd64, NOT 386) - https://go.dev/dl/
    2. Flutter - https://flutter.dev/docs/get-started/install
    3. Android Studio (with Android SDK + NDK)
    4. JDK 17+

    Environment variables required:
    - ANDROID_HOME: Path to Android SDK
    - JAVA_HOME: Path to JDK 17+
#>

param(
    [string]$BuildMode = "debug",
    [switch]$SkipGoBuild,
    [switch]$SkipFlutterBuild
)

$ErrorActionPreference = "Stop"
$ProjectRoot = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$MobileDir = Join-Path $ProjectRoot "mobile"
$CoreDir = Join-Path $MobileDir "mobile_core"
$FlutterDir = Join-Path $MobileDir "flutter_app"
$AarOutput = Join-Path $FlutterDir "android\app\libs\mobilecore.aar"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Aldux Proxy Android Build Script" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "Project Root: $ProjectRoot"
Write-Host "Build Mode: $BuildMode"
Write-Host ""

function Check-Command {
    param([string]$Name, [string]$InstallHint)
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        Write-Host "[ERROR] $Name not found. Please install: $InstallHint" -ForegroundColor Red
        return $false
    }
    Write-Host "[OK] $Name is installed" -ForegroundColor Green
    return $true
}

Write-Host "--- Environment Check ---" -ForegroundColor Yellow
$goOk = Check-Command "go" "Go (amd64): https://go.dev/dl/"
$flutterOk = Check-Command "flutter" "Flutter: https://flutter.dev/docs/get-started/install"
$gomobileOk = Check-Command "gomobile" "Run: go install golang.org/x/mobile/cmd/gomobile@latest"

if (-not $goOk -or -not $flutterOk) {
    Write-Host "`n[ERROR] Missing required tools, please install them first" -ForegroundColor Red
    exit 1
}

$goArch = (go env GOARCH)
Write-Host "Go Architecture: $goArch" -ForegroundColor Yellow
if ($goArch -ne "amd64") {
    Write-Host "[ERROR] Go architecture is $goArch, gomobile requires amd64." -ForegroundColor Red
    Write-Host "        Download: https://go.dev/dl/" -ForegroundColor Yellow
    exit 1
}

$androidHome = $env:ANDROID_HOME
if (-not $androidHome) {
    Write-Host "[ERROR] ANDROID_HOME is not set" -ForegroundColor Red
    Write-Host "        Set ANDROID_HOME environment variable pointing to Android SDK directory" -ForegroundColor Yellow
    Write-Host "        Example: C:\Users\<username>\AppData\Local\Android\Sdk" -ForegroundColor Yellow
    exit 1
}
Write-Host "[OK] ANDROID_HOME: $androidHome" -ForegroundColor Green

$ndkPath = Join-Path $androidHome "ndk"
if (-not (Test-Path $ndkPath)) {
    Write-Host "[WARNING] Android NDK not found, installing..." -ForegroundColor Yellow
    & sdkmanager "ndk;27.0.12077973"
}

Write-Host ""

if (-not $gomobileOk) {
    Write-Host "--- Installing gomobile ---" -ForegroundColor Yellow
    & go install golang.org/x/mobile/cmd/gomobile@latest
    & gomobile init
    Write-Host "[OK] gomobile installed" -ForegroundColor Green
    Write-Host ""
}

if (-not $SkipGoBuild) {
    Write-Host "--- Building Go Core to AAR ---" -ForegroundColor Yellow

    $libsDir = Join-Path $FlutterDir "android\app\libs"
    if (-not (Test-Path $libsDir)) {
        New-Item -ItemType Directory -Path $libsDir -Force | Out-Null
    }

    Push-Location $CoreDir
    & go mod tidy

    Write-Host "Compiling AAR (may take several minutes)..."
    $targetParam = "android/arm64,android/arm,android/386"
    & gomobile bind -target $targetParam -androidapi 21 -o $AarOutput .
    Pop-Location

    if (Test-Path $AarOutput) {
        Write-Host "[OK] AAR generated: $AarOutput" -ForegroundColor Green
    } else {
        Write-Host "[ERROR] AAR compilation failed" -ForegroundColor Red
        exit 1
    }
    Write-Host ""
} else {
    Write-Host "[SKIP] Skipping Go core build" -ForegroundColor Yellow
    Write-Host ""
}

if (-not $SkipFlutterBuild) {
    Write-Host "--- Building Flutter APK ---" -ForegroundColor Yellow

    Push-Location $FlutterDir

    & flutter pub get

    if ($BuildMode -eq "release") {
        & flutter build apk --release
    } elseif ($BuildMode -eq "profile") {
        & flutter build apk --profile
    } else {
        & flutter build apk --debug
    }

    Pop-Location

    $apkPath = Join-Path $FlutterDir "build\app\outputs\flutter-apk\app-$BuildMode.apk"
    if (Test-Path $apkPath) {
        Write-Host "[OK] APK generated: $apkPath" -ForegroundColor Green
        Write-Host ""
        Write-Host "========================================" -ForegroundColor Cyan
        Write-Host "  BUILD SUCCESS!" -ForegroundColor Green
        Write-Host "========================================" -ForegroundColor Cyan
        Write-Host "APK Path: $apkPath"
        Write-Host "Install to device: adb install `"$apkPath`""
    } else {
        Write-Host "[ERROR] APK compilation failed" -ForegroundColor Red
        exit 1
    }
} else {
    Write-Host "[SKIP] Skipping Flutter build" -ForegroundColor Yellow
}

Write-Host ""
Write-Host "Done!" -ForegroundColor Green
