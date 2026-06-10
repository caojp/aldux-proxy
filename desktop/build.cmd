@echo off
setlocal enabledelayedexpansion

cd /d "%~dp0"

echo ========================================
echo    Aldux Proxy 桌面应用构建工具
echo ========================================
echo.

echo [1/7] 终止相关进程...
taskkill /f /im electron.exe /t >nul 2>&1
taskkill /f /im aldux-proxy-backend.exe /t >nul 2>&1
timeout /t 2 /nobreak >nul

echo [2/7] 清理旧文件...
rmdir /s /q dist >nul 2>&1
rmdir /s /q .vite >nul 2>&1
rmdir /s /q build-output >nul 2>&1
rmdir /s /q release >nul 2>&1
rmdir /s /q release-new >nul 2>&1

echo [3/7] 编译 TypeScript...
call npx tsc
if %errorlevel% neq 0 (
    echo 编译失败！
    pause
    exit /b 1
)

call npx tsc -p tsconfig.main.json
if %errorlevel% neq 0 (
    echo 主进程编译失败！
    pause
    exit /b 1
)

echo [4/7] 构建前端...
call npx vite build
if %errorlevel% neq 0 (
    echo 前端构建失败！
    pause
    exit /b 1
)

echo [5/7] 打包 Electron 应用...
set "outputDir=build-output"
mkdir "%outputDir%" 2>nul

for /f "delims=" %%i in ('node -e "console.log(require('electron'))"') do set "electronPath=%%i"
for %%i in ("%electronPath%") do set "electronDir=%%~dpi"

xcopy /e /y "%electronDir%\*" "%outputDir%\" >nul
if %errorlevel% neq 0 (
    echo 复制 Electron 资源失败！
    pause
    exit /b 1
)

mkdir "%outputDir%\resources\app" 2>nul
xcopy /e /y "dist\main\*" "%outputDir%\resources\app\" >nul
xcopy /e /y "dist\renderer\*" "%outputDir%\resources\app\" >nul

:: 修复主进程中的渲染器路径
powershell -Command "(Get-Content '%outputDir%\resources\app\index.js') -replace '../renderer/index.html', 'index.html' | Set-Content '%outputDir%\resources\app\index.js'"
copy "package.json" "%outputDir%\resources\app\" >nul

:: 修复 package.json 中的入口路径
powershell -Command "(Get-Content '%outputDir%\resources\app\package.json') -replace 'dist/main/index.js', 'index.js' | Set-Content '%outputDir%\resources\app\package.json'"

rename "%outputDir%\electron.exe" "Aldux Proxy.exe"

echo.
echo [6/7] 构建完成！
echo ========================================
echo   应用名称: Aldux Proxy
echo   可执行文件: %outputDir%\Aldux Proxy.exe
echo ========================================
echo.
echo [7/7] 是否启动应用？(Y/N)
set /p "startApp=请选择: "
if /i "%startApp%"=="Y" (
    start "" "%outputDir%\Aldux Proxy.exe"
)

endlocal
pause
