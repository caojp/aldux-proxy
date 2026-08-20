# Aldux Proxy Desktop App Build Script
# Build with electron-builder

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "   Aldux Proxy Desktop App Build" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

$ErrorActionPreference = "Continue"

# ============================================================
# Pre-flight: verify dependencies
# ============================================================
Write-Host "Pre-flight checks..." -ForegroundColor Yellow
$missing = @()
if (-not (Test-Path "node_modules\electron")) { $missing += "electron (run: npm install)" }
if (-not (Test-Path "node_modules\typescript")) { $missing += "typescript (run: npm install)" }
if (-not (Test-Path "node_modules\vite")) { $missing += "vite (run: npm install)" }
if (-not (Test-Path "node_modules\@types\node")) { $missing += "@types/node (run: npm install --save-dev @types/node)" }
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { $missing += "Go toolchain (install Go >= 1.21)" }
if ($missing.Count -gt 0) {
    Write-Host "[ERROR] Missing dependencies:" -ForegroundColor Red
    $missing | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    pause
    exit 1
}
Write-Host "   All dependencies OK." -ForegroundColor Green
Write-Host ""

try {
    # Step 1: Kill existing processes
    Write-Host "[1/6] Killing existing processes..." -ForegroundColor Yellow
    $ErrorActionPreference = "SilentlyContinue"
    taskkill /f /im "Aldux Proxy.exe" /t 2>$null
    taskkill /f /im electron.exe /t 2>$null
    taskkill /f /im aldux-proxy-backend.exe /t 2>$null
    taskkill /f /im aldux-proxy-client.exe /t 2>$null
    $ErrorActionPreference = "Continue"
    Start-Sleep -Seconds 1
    Write-Host "   Done!" -ForegroundColor Green

    # Clear stale system proxy (leftover from previous Aldux Proxy runs can break Go module downloads)
    Write-Host "   Clearing stale system proxy..." -ForegroundColor Gray
    reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyEnable /t REG_DWORD /d 0 /f | Out-Null
    reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyServer /t REG_SZ /d "" /f | Out-Null
    $env:HTTP_PROXY = $null
    $env:HTTPS_PROXY = $null
    $env:http_proxy = $null
    $env:https_proxy = $null
    Write-Host "   Done!" -ForegroundColor Green

    # Step 2: Clean old build files
    Write-Host "[2/6] Cleaning old build files..." -ForegroundColor Yellow
    $ErrorActionPreference = "SilentlyContinue"
    if (Test-Path "dist") { Remove-Item -Recurse -Force "dist" -ErrorAction SilentlyContinue }
    if (Test-Path ".vite") { Remove-Item -Recurse -Force ".vite" -ErrorAction SilentlyContinue }
    if (Test-Path "release") { Remove-Item -Recurse -Force "release" -ErrorAction SilentlyContinue }
    if (Test-Path "release-new") { Remove-Item -Recurse -Force "release-new" -ErrorAction SilentlyContinue }
    if (Test-Path "build-output") { Remove-Item -Recurse -Force "build-output" -ErrorAction SilentlyContinue }
    # Clean stale Go binaries in desktop root (will be rebuilt in step 3)
    if (Test-Path "aldux-proxy-backend.exe") { Remove-Item -Force "aldux-proxy-backend.exe" -ErrorAction SilentlyContinue }
    if (Test-Path "aldux-proxy-client.exe") { Remove-Item -Force "aldux-proxy-client.exe" -ErrorAction SilentlyContinue }
    $ErrorActionPreference = "Continue"
    Write-Host "   Done!" -ForegroundColor Green

    # Step 3: Build Go backend and client
    Write-Host "[3/6] Building Go backend and client..." -ForegroundColor Yellow

    # Build Go backend
    Write-Host "   Building Go backend..." -ForegroundColor Gray
    Push-Location ..
    & go build -ldflags="-s -w" -o desktop\aldux-proxy-backend.exe .\desktop\go-backend
    if ($LASTEXITCODE -ne 0) {
        Pop-Location
        Write-Host "   Go backend build failed!" -ForegroundColor Red
        exit 1
    }

    # Build Client CLI
    Write-Host "   Building Client CLI..." -ForegroundColor Gray
    & go build -ldflags="-s -w" -o desktop\aldux-proxy-client.exe .\client\cmd\cli
    if ($LASTEXITCODE -ne 0) {
        Pop-Location
        Write-Host "   Client CLI build failed!" -ForegroundColor Red
        exit 1
    }
    Pop-Location
    Write-Host "   Done!" -ForegroundColor Green

    # Step 4: Build frontend (renderer + main process)
    Write-Host "[4/6] Compiling frontend..." -ForegroundColor Yellow

    # Build renderer
    Write-Host "   Building renderer process..." -ForegroundColor Gray
    & npm run build:renderer
    if ($LASTEXITCODE -ne 0) {
        Write-Host "   Renderer build failed!" -ForegroundColor Red
        exit 1
    }

    # Build main process
    Write-Host "   Building main process..." -ForegroundColor Gray
    & npm run build:main
    if ($LASTEXITCODE -ne 0) {
        Write-Host "   Main process build failed!" -ForegroundColor Red
        exit 1
    }
    Write-Host "   Done!" -ForegroundColor Green

    # Step 5: Build installer with electron-builder
    Write-Host "[5/6] Packaging with electron-builder..." -ForegroundColor Yellow

    # -----------------------------------------------------------
    # 5a. Pre-flight: verify that all artifacts electron-builder
    #     needs (dist/** + Go binaries) are actually present.
    # -----------------------------------------------------------
    Write-Host "   Validating build artifacts before packaging..." -ForegroundColor Gray
    $artifacts = @(
        @{ p = "dist/main/index.js";          what = "main process JS" },
        @{ p = "dist/main/preload.js";        what = "preload JS" },
        @{ p = "dist/renderer/index.html";    what = "renderer HTML" },
        @{ p = "aldux-proxy-backend.exe";     what = "Go backend"   },
        @{ p = "aldux-proxy-client.exe";      what = "Go client"    }
    )
    $missingArt = @()
    foreach ($a in $artifacts) {
        if (-not (Test-Path $a.p)) { $missingArt += $a }
    }
    if ($missingArt.Count -gt 0) {
        Write-Host "   [ERROR] Missing required artifacts:" -ForegroundColor Red
        $missingArt | ForEach-Object { Write-Host "      - $($_.what): $($_.p)" -ForegroundColor Red }
        exit 1
    }
    # Ensure build/icon.ico exists; if not, create a placeholder directory so
    # electron-builder doesn't abort with a confusing "file not found" error.
    New-Item -ItemType Directory -Path "build" -Force | Out-Null
    if (-not (Test-Path "build/icon.ico")) {
        Write-Host "   [WARN] build/icon.ico not found; falling back to Electron default icon" -ForegroundColor Yellow
    }
    Write-Host "   All artifacts OK." -ForegroundColor Green

    # Clear proxy env vars to prevent electron-builder from using stale proxy
    Write-Host "   Clearing proxy environment variables..." -ForegroundColor Gray
    $env:HTTP_PROXY = $null
    $env:HTTPS_PROXY = $null
    $env:http_proxy = $null
    $env:https_proxy = $null
    $env:NO_PROXY = "*"
    $env:no_proxy = "*"
    Write-Host "   Done!" -ForegroundColor Green

    # Use npmmirror for electron-builder binaries (GitHub is blocked/slow in China)
    Write-Host "   Setting electron-builder mirror + local cache redirect..." -ForegroundColor Gray
    $env:ELECTRON_BUILDER_BINARIES_MIRROR = "https://npmmirror.com/mirrors/electron-builder-binaries/"
    $env:ELECTRON_MIRROR = "https://npmmirror.com/mirrors/electron/"

    # Redirect electron-builder cache to a project-local folder.
    #   Default: %LOCALAPPDATA%\electron-builder\Cache  — often not writable in sandbox /
    #   restricted accounts, causing "mkdir ...\Cache: Access is denied".
    #   By placing cache under the project directory we stay fully portable/writable.
    $projectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
    $ebCache = Join-Path $projectRoot ".cache\electron-builder"
    New-Item -ItemType Directory -Path $ebCache -Force | Out-Null
    $env:ELECTRON_BUILDER_CACHE = $ebCache
    # Also redirect the electron binary cache (used by @electron/get) to the same tree
    $eCache = Join-Path $ebCache "electron"
    New-Item -ItemType Directory -Path $eCache -Force | Out-Null
    $env:ELECTRON_CACHE = $eCache

    Write-Host "     ELECTRON_BUILDER_CACHE   = $ebCache" -ForegroundColor Gray
    Write-Host "     ELECTRON_CACHE           = $eCache" -ForegroundColor Gray
    Write-Host "   Done!" -ForegroundColor Green

    Write-Host "   Building NSIS installer (this may take several minutes on first run, while NSIS/WinCodeSign binaries are cached)..." -ForegroundColor Gray
    $ebLog = Join-Path $env:TEMP "electron-builder-$([int](Get-Date -UFormat %s)).log"
    $env:DEBUG = "electron-builder"
    & npx electron-builder --win --publish never 2>&1 | Tee-Object -FilePath $ebLog
    $env:DEBUG = $null
    $rc = $LASTEXITCODE
    if ($rc -ne 0) {
        Write-Host "   electron-builder packaging failed! (exit=$rc)" -ForegroundColor Red
        Write-Host "   Full log saved to: $ebLog" -ForegroundColor Gray
        Write-Host "   --- last 60 lines ---"
        Get-Content $ebLog -Tail 60
        Write-Host "   ---------------------"
        Write-Host "   Typical fix when NSIS binary download fails:" -ForegroundColor Yellow
        Write-Host "   1. Download nsis-3.0.4.1.7z from https://npmmirror.com/mirrors/electron-builder-binaries/" -ForegroundColor Gray
        Write-Host "   2. Extract to: $env:LOCALAPPDATA\electron-builder\Cache\nsis\nsis-3.0.4.1\" -ForegroundColor Gray
        Write-Host "   3. Re-run this script" -ForegroundColor Gray
        exit 1
    }
    Write-Host "   Done!" -ForegroundColor Green

    # Post-packaging sanity: run node --check on the packaged main entry to catch
    # encoding/corruption issues before the user launches the app.
    Write-Host "   Sanity-checking packaged main entry..." -ForegroundColor Gray
    $sanityEntry = Join-Path "release/win-unpacked/resources" "app.asar"
    if (Test-Path $sanityEntry) {
        Write-Host "   [WARN] app.asar is packed; cannot run node --check directly. Run: npx asar extract $sanityEntry C:\tmp\asar and verify" -ForegroundColor Yellow
    } else {
        # If asar is disabled by config (asar:false), check the flat folder
        $flatEntry = Join-Path "release/win-unpacked/resources/app" "index.js"
        if (Test-Path $flatEntry) {
            & node --check $flatEntry
            if ($LASTEXITCODE -eq 0) {
                Write-Host "   [OK] Packaged main entry has valid syntax" -ForegroundColor Green
            } else {
                Write-Host "   [WARN] Syntax check of packaged main entry returned non-zero; inspect $flatEntry manually" -ForegroundColor Yellow
            }
        }
    }

    # Step 6: Done
    Write-Host "[6/6] Build completed successfully!" -ForegroundColor Green
    Write-Host ""
    Write-Host "========================================" -ForegroundColor Cyan
    Write-Host "   Output directory: release\" -ForegroundColor Cyan
    Write-Host "========================================" -ForegroundColor Cyan
    Write-Host ""
    Write-Host "   Portable build (no installer):" -ForegroundColor White
    Write-Host "     release\win-unpacked\Aldux Proxy.exe" -ForegroundColor Green
    Write-Host ""
    Write-Host "   NSIS installer (for distribution):" -ForegroundColor White
    Write-Host "     release\Aldux Proxy Setup 1.0.0.exe" -ForegroundColor Green
    Write-Host ""
    Write-Host "   Internal layout (win-unpacked):" -ForegroundColor White
    Write-Host "     release\win-unpacked\" -ForegroundColor Gray
    Write-Host "       Aldux Proxy.exe                 (Electron-based UI)" -ForegroundColor Gray
    Write-Host "       resources\app\                   (UI source code)" -ForegroundColor Gray
    Write-Host "       resources\go-backend\" -ForegroundColor Gray
    Write-Host "         aldux-proxy-backend.exe        (HTTP API on :18080)" -ForegroundColor Gray
    Write-Host "         aldux-proxy-client.exe         (Proxy client)" -ForegroundColor Gray
    Write-Host ""

    # Verify build results
    Write-Host "Verifying build results..." -ForegroundColor Yellow
    $exePath = Join-Path "release/win-unpacked" "Aldux Proxy.exe"
    $goBackendDir = Join-Path "release/win-unpacked/resources" "go-backend"
    $backendPath = Join-Path $goBackendDir "aldux-proxy-backend.exe"
    $clientPath = Join-Path $goBackendDir "aldux-proxy-client.exe"
    $installerPath = Join-Path "release" "Aldux Proxy Setup 1.0.0.exe"

    if (Test-Path $installerPath) { Write-Host "   [OK] Aldux Proxy Setup 1.0.0.exe exists" -ForegroundColor Green }
    else { Write-Host "   [FAIL] Aldux Proxy Setup 1.0.0.exe missing" -ForegroundColor Red }

    if (Test-Path $exePath) { Write-Host "   [OK] Aldux Proxy.exe exists" -ForegroundColor Green }
    else { Write-Host "   [FAIL] Aldux Proxy.exe missing" -ForegroundColor Red }

    if (Test-Path $goBackendDir) { Write-Host "   [OK] resources/go-backend directory exists" -ForegroundColor Green }
    else { Write-Host "   [FAIL] resources/go-backend directory missing" -ForegroundColor Red }

    if (Test-Path $backendPath) { Write-Host "   [OK] aldux-proxy-backend.exe exists" -ForegroundColor Green }
    else { Write-Host "   [FAIL] aldux-proxy-backend.exe missing" -ForegroundColor Red }

    if (Test-Path $clientPath) { Write-Host "   [OK] aldux-proxy-client.exe exists" -ForegroundColor Green }
    else { Write-Host "   [FAIL] aldux-proxy-client.exe missing" -ForegroundColor Red }
    Write-Host ""

    # Ask whether to launch
    $choice = Read-Host "Launch app now? (Y/N)"
    if ($choice -eq "Y" -or $choice -eq "y") {
        Write-Host "Launching app..." -ForegroundColor Green
        Start-Process $exePath
    }
}
catch {
    Write-Host "`nError occurred: $_" -ForegroundColor Red
    Write-Host "Stack trace: $($_.ScriptStackTrace)" -ForegroundColor Red
    pause
    exit 1
}
