@echo off
setlocal

echo ========================================
echo  Aldux Proxy build
echo  Target: windows/amd64
echo ========================================
echo.

set GOOS=windows
set GOARCH=amd64

if not exist "dist" mkdir dist

rem Clean stale artifacts. The aldux-proxy-* names are historical
rem (manager used to be aldux-proxy-backend, node aldux-proxy-node,
rem and there was also an aldux-proxy-server). They must not be left
rem behind in dist\ where they could be shipped by mistake.
for %%F in (manager node client initdb aldux-proxy-backend aldux-proxy-node aldux-proxy-client aldux-proxy-server) do (
  if exist "dist\%%F.exe" del /q "dist\%%F.exe"
)

echo [1/2] Building binaries...
call :build manager .\manager\cmd
if errorlevel 1 exit /b 1
call :build node .\node\cmd
if errorlevel 1 exit /b 1
call :build client .\client\cmd\cli
if errorlevel 1 exit /b 1
call :build initdb .\manager\cmd\initdb
if errorlevel 1 exit /b 1

echo.
echo [2/2] Done
echo.
dir /b dist
echo.
echo Output directory: dist\
echo.
echo Note: the desktop client is packaged separately, see desktop\scripts\build.ps1
exit /b 0

:build
echo   -^> %~1 (%~2)
go build -ldflags="-s -w" -o "dist\%~1.exe" "%~2"
if errorlevel 1 (
  echo.
  echo [ERROR] build failed: %~1
  exit /b 1
)
exit /b 0
