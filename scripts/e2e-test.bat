@echo off
echo ========================================
echo Aldux Proxy End-to-End Test Script
echo ========================================
echo.

REM 设置颜色
set "GREEN=[92m"
set "RED=[91m"
set "YELLOW=[93m"
set "NC=[0m"

set TEST_PASSED=0
set TEST_FAILED=0

echo [INFO] Checking Go installation...
go version >nul 2>&1
if %errorlevel% neq 0 (
    echo %RED%[FAIL] Go is not installed or not in PATH%NC%
    set /a TEST_FAILED+=1
    goto :end
)
echo %GREEN%[PASS] Go is installed%NC%
set /a TEST_PASSED+=1
echo.

echo ========================================
echo Step 1: Build All Components
echo ========================================
echo.

echo [INFO] Building Manager Server...
cd /d "%~dp0.."
go build -o manager-server.exe ./manager/cmd/main.go
if %errorlevel% neq 0 (
    echo %RED%[FAIL] Manager Server build failed%NC%
    set /a TEST_FAILED+=1
) else (
    echo %GREEN%[PASS] Manager Server build successful%NC%
    set /a TEST_PASSED+=1
)
echo.

echo [INFO] Building Node Server...
go build -o node-server.exe ./node/cmd/main.go
if %errorlevel% neq 0 (
    echo %RED%[FAIL] Node Server build failed%NC%
    set /a TEST_FAILED+=1
) else (
    echo %GREEN%[PASS] Node Server build successful%NC%
    set /a TEST_PASSED+=1
)
echo.

echo [INFO] Building Proxy Client...
go build -o aldux-proxy-client.exe ./client/cmd/cli/main.go
if %errorlevel% neq 0 (
    echo %RED%[FAIL] Proxy Client build failed%NC%
    set /a TEST_FAILED+=1
) else (
    echo %GREEN%[PASS] Proxy Client build successful%NC%
    set /a TEST_PASSED+=1
)
echo.

echo [INFO] Building Desktop Backend...
go build -o desktop-backend.exe ./desktop/go-backend/main.go
if %errorlevel% neq 0 (
    echo %RED%[FAIL] Desktop Backend build failed%NC%
    set /a TEST_FAILED+=1
) else (
    echo %GREEN%[PASS] Desktop Backend build successful%NC%
    set /a TEST_PASSED+=1
)
echo.

echo ========================================
echo Step 2: Code Quality Check
echo ========================================
echo.

echo [INFO] Running go vet on Manager...
go vet ./manager/...
if %errorlevel% neq 0 (
    echo %YELLOW%[WARN] Manager has vet warnings%NC%
) else (
    echo %GREEN%[PASS] Manager vet passed%NC%
)
echo.

echo [INFO] Running go vet on Node...
go vet ./node/...
if %errorlevel% neq 0 (
    echo %YELLOW%[WARN] Node has vet warnings%NC%
) else (
    echo %GREEN%[PASS] Node vet passed%NC%
)
echo.

echo [INFO] Running go vet on Client...
go vet ./client/...
if %errorlevel% neq 0 (
    echo %YELLOW%[WARN] Client has vet warnings%NC%
) else (
    echo %GREEN%[PASS] Client vet passed%NC%
)
echo.

echo ========================================
echo Step 3: Binary Files Check
echo ========================================
echo.

if exist manager-server.exe (
    echo %GREEN%[OK] manager-server.exe exists%NC%
    for %%I in (manager-server.exe) do echo        Size: %%~zI bytes
) else (
    echo %RED%[MISSING] manager-server.exe not found%NC%
)
echo.

if exist node-server.exe (
    echo %GREEN%[OK] node-server.exe exists%NC%
    for %%I in (node-server.exe) do echo        Size: %%~zI bytes
) else (
    echo %RED%[MISSING] node-server.exe not found%NC%
)
echo.

if exist aldux-proxy-client.exe (
    echo %GREEN%[OK] aldux-proxy-client.exe exists%NC%
    for %%I in (aldux-proxy-client.exe) do echo        Size: %%~zI bytes
) else (
    echo %RED%[MISSING] aldux-proxy-client.exe not found%NC%
)
echo.

if exist desktop-backend.exe (
    echo %GREEN%[OK] desktop-backend.exe exists%NC%
    for %%I in (desktop-backend.exe) do echo        Size: %%~zI bytes
) else (
    echo %RED%[MISSING] desktop-backend.exe not found%NC%
)
echo.

echo ========================================
echo Test Summary
echo ========================================
echo.
set /a TOTAL_TESTS=TEST_PASSED+TEST_FAILED
echo Total Tests: %TOTAL_TESTS%
echo %GREEN%Passed: %TEST_PASSED%%NC%
echo %RED%Failed: %TEST_FAILED%%NC%
echo.

if %TEST_FAILED% equ 0 (
    echo %GREEN%========================================%NC%
    echo %GREEN%All build tests PASSED!%NC%
    echo %GREEN%========================================%NC%
) else (
    echo %RED%========================================%NC%
    echo %RED%Some tests FAILED. Please check the errors above.%NC%
    echo %RED%========================================%NC%
)
echo.

echo Next steps for full E2E testing:
echo 1. Start MySQL database and run init_db.sql
echo 2. Run: start-manager.bat
echo 3. Run: start-node.bat
echo 4. Start desktop-backend.exe
echo 5. Test the desktop client UI
echo.

:end
pause
