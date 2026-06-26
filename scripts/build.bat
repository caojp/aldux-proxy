@echo off
setlocal

echo Building Aldux Proxy...

set GOOS=windows
set GOARCH=amd64

if not exist "dist" mkdir dist

echo Building Manager backend...
go build -ldflags="-s -w" -o dist\aldux-proxy-backend.exe .\manager\cmd
if %errorlevel% neq 0 exit /b 1

echo Building Node service...
go build -ldflags="-s -w" -o dist\aldux-proxy-node.exe .\node\cmd
if %errorlevel% neq 0 exit /b 1

echo Building Client CLI...
go build -ldflags="-s -w" -o aldux-proxy-client.exe .\client\cmd\cli
if %errorlevel% neq 0 exit /b 1

echo Build completed. Output in dist\

endlocal