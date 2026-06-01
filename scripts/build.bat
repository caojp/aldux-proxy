@echo off
setlocal

echo ========================================
echo Aldux Proxy 交叉编译脚本
echo ========================================
echo.

REM 设置 Go 环境
set GOOS=windows
set GOARCH=amd64

REM 创建输出目录
if not exist "dist" mkdir dist

echo.
echo [1/4] 清理旧构建...
if exist "dist\aldux-proxy.exe" del "dist\aldux-proxy.exe"
if exist "dist\aldux-proxy-client.exe" del "dist\aldux-proxy-client.exe"
if exist "dist\aldux-proxy-server.exe" del "dist\aldux-proxy-server.exe"

echo.
echo [2/4] 构建服务端...
call go build -ldflags="-s -w" -o dist\aldux-proxy-server.exe .\internal\server
if %errorlevel% neq 0 (
    echo 服务端构建失败！
    exit /b 1
)
echo 服务端构建成功: dist\aldux-proxy-server.exe

echo.
echo [3/4] 构建客户端...
call go build -ldflags="-s -w" -o dist\aldux-proxy-client.exe .\internal\client
if %errorlevel% neq 0 (
    echo 客户端构建失败！
    exit /b 1
)
echo 客户端构建成功: dist\aldux-proxy-client.exe

echo.
echo [4/4] 清理临时文件...
if exist aldux-server-test.exe del aldux-server-test.exe
if exist aldux-client-test.exe del aldux-client-test.exe

echo.
echo ========================================
echo 构建完成！
echo 输出目录: dist\
echo ========================================
echo.

endlocal
