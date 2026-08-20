@echo off
setlocal enabledelayedexpansion
chcp 65001 >nul 2>&1

cd /d "%~dp0"

echo ========================================
echo    Aldux Proxy Desktop App Build Tool
echo ========================================
echo.

REM ============================================================
REM Pre-flight: verify dependencies are installed
REM ============================================================
if not exist "node_modules\electron" (
    echo [ERROR] node_modules not found or electron missing.
    echo         Please run: npm install
    pause
    exit /b 1
)
if not exist "node_modules\typescript" (
    echo [ERROR] typescript missing in node_modules.
    echo         Please run: npm install
    pause
    exit /b 1
)
if not exist "node_modules\vite" (
    echo [ERROR] vite missing in node_modules.
    echo         Please run: npm install
    pause
    exit /b 1
)
if not exist "node_modules\@types\node" (
    echo [ERROR] @types/node missing. Required by tsconfig.main.json.
    echo         Please run: npm install --save-dev @types/node
    pause
    exit /b 1
)

where go >nul 2>&1
if %errorlevel% neq 0 (
    echo [ERROR] Go toolchain not found in PATH.
    echo         Please install Go ^>= 1.21 and ensure 'go' is in PATH.
    pause
    exit /b 1
)

echo [1/8] Terminating related processes...
taskkill /f /im "Aldux Proxy.exe" /t >nul 2>&1
taskkill /f /im electron.exe /t >nul 2>&1
taskkill /f /im aldux-proxy-backend.exe /t >nul 2>&1
taskkill /f /im aldux-proxy-client.exe /t >nul 2>&1
timeout /t 2 /nobreak >nul

REM Clear stale system proxy (leftover from previous Aldux Proxy runs can break Go module downloads)
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyEnable /t REG_DWORD /d 0 /f >nul 2>&1
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings" /v ProxyServer /t REG_SZ /d "" /f >nul 2>&1
set "HTTP_PROXY="
set "HTTPS_PROXY="
set "http_proxy="
set "https_proxy="

echo [2/8] Cleaning up old files...
rmdir /s /q dist >nul 2>&1
rmdir /s /q .vite >nul 2>&1
rmdir /s /q build-output >nul 2>&1
del /q aldux-proxy-backend.exe >nul 2>&1
del /q aldux-proxy-client.exe >nul 2>&1

echo [3/8] Building Go backend and client...
pushd ..
go build -ldflags="-s -w" -o desktop\aldux-proxy-backend.exe .\desktop\go-backend
if %errorlevel% neq 0 (
    popd
    echo Go backend build failed!
    pause
    exit /b 1
)
go build -ldflags="-s -w" -o desktop\aldux-proxy-client.exe .\client\cmd\cli
if %errorlevel% neq 0 (
    popd
    echo Go client build failed!
    pause
    exit /b 1
)
popd
echo     Go binaries built successfully.

echo [4/8] Compiling TypeScript (renderer)...
call npx tsc
if %errorlevel% neq 0 (
    echo Renderer TypeScript compilation failed!
    pause
    exit /b 1
)

echo [5/8] Compiling TypeScript (main process)...
call npx tsc -p tsconfig.main.json
if %errorlevel% neq 0 (
    echo Main process TypeScript compilation failed!
    pause
    exit /b 1
)

echo [6/8] Building frontend with Vite...
call npx vite build
if %errorlevel% neq 0 (
    echo Frontend build failed!
    pause
    exit /b 1
)

echo [7/8] Packaging Electron app...
set "outputDir=build-output"
mkdir "%outputDir%" 2>nul

REM Resolve electron installation path
set "electronPath="
for /f "delims=" %%i in ('node -e "console.log(require('electron'))" 2^>nul') do set "electronPath=%%i"
if not defined electronPath (
    echo Failed to resolve electron path! Run "npm install" first.
    pause
    exit /b 1
)
if not exist "%electronPath%" (
    echo Electron executable not found: %electronPath%
    pause
    exit /b 1
)
for %%i in ("%electronPath%") do set "electronDir=%%~dpi"
echo     Electron dir: %electronDir%

REM Copy electron runtime files (use %%~dpi trailing backslash directly, avoid double backslash)
xcopy /e /y "%electronDir%*" "%outputDir%\" >nul
if %errorlevel% neq 0 (
    echo Failed to copy Electron resources!
    pause
    exit /b 1
)

REM Create app directory and copy main process + renderer outputs
mkdir "%outputDir%\resources\app" 2>nul
xcopy /e /y "dist\main\*" "%outputDir%\resources\app\" >nul
if %errorlevel% neq 0 (
    echo Failed to copy main process output!
    pause
    exit /b 1
)
xcopy /e /y "dist\renderer\*" "%outputDir%\resources\app\" >nul
if %errorlevel% neq 0 (
    echo Failed to copy renderer output!
    pause
    exit /b 1
)

REM Copy package.json and fix entry path for packaged layout
copy "package.json" "%outputDir%\resources\app\" >nul

REM NOTE: main/index.ts now resolves renderer path dynamically at runtime, so NO index.js patching needed.
REM Only package.json "main" still needs to point to flat layout index.js.
REM Use [System.IO.File]::ReadAllText/WriteAllText with explicit UTF-8 to avoid GBK mangling on PS5.
set "pkgFile=%outputDir%\resources\app\package.json"
powershell -NoProfile -Command "$p = [System.IO.Path]::GetFullPath('%pkgFile%'); $c = [System.IO.File]::ReadAllText($p, [System.Text.UTF8Encoding]::new($false)); $c = $c -replace 'dist/main/index.js', 'index.js'; [System.IO.File]::WriteAllText($p, $c, [System.Text.UTF8Encoding]::new($false))"

REM Copy Go backend and client to resources/go-backend/ (where main/index.ts findBackendPath expects them)
mkdir "%outputDir%\resources\go-backend" 2>nul
copy /y "aldux-proxy-backend.exe" "%outputDir%\resources\go-backend\aldux-proxy-backend.exe" >nul
if %errorlevel% neq 0 (
    echo Failed to copy aldux-proxy-backend.exe!
    pause
    exit /b 1
)
copy /y "aldux-proxy-client.exe" "%outputDir%\resources\go-backend\aldux-proxy-client.exe" >nul
if %errorlevel% neq 0 (
    echo Failed to copy aldux-proxy-client.exe!
    pause
    exit /b 1
)

REM Rename electron.exe to final app name
rename "%outputDir%\electron.exe" "Aldux Proxy.exe"
if %errorlevel% neq 0 (
    echo Failed to rename electron.exe to "Aldux Proxy.exe"!
    pause
    exit /b 1
)

echo.
echo [8/8] Build completed!
echo ========================================
echo   App name:      Aldux Proxy
echo   Executable:    %outputDir%\Aldux Proxy.exe
echo   Backend exe:   %outputDir%\resources\go-backend\aldux-proxy-backend.exe
echo   Client exe:    %outputDir%\resources\go-backend\aldux-proxy-client.exe
echo   App code:      %outputDir%\resources\app\
echo ========================================
echo.

REM Verify build outputs
if not exist "%outputDir%\Aldux Proxy.exe" (
    echo [VERIFY FAIL] Aldux Proxy.exe missing
    pause
    exit /b 1
)
if not exist "%outputDir%\resources\go-backend\aldux-proxy-backend.exe" (
    echo [VERIFY FAIL] aldux-proxy-backend.exe missing
    pause
    exit /b 1
)
if not exist "%outputDir%\resources\go-backend\aldux-proxy-client.exe" (
    echo [VERIFY FAIL] aldux-proxy-client.exe missing
    pause
    exit /b 1
)
echo [VERIFY OK] All required files are present.
echo.

set /p "startApp=Launch the app now? (Y/N): "
if /i "%startApp%"=="Y" (
    start "" "%outputDir%\Aldux Proxy.exe"
)

endlocal
pause
