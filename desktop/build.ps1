# Aldux Proxy Desktop App Build Script
# 使用 electron-builder 正确构建

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "   Aldux Proxy Desktop App Build" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

$ErrorActionPreference = "Continue"

try {
    # Step 1: 终止现有进程
    Write-Host "[1/5] 终止现有进程..." -ForegroundColor Yellow
    $ErrorActionPreference = "SilentlyContinue"
    taskkill /f /im "Aldux Proxy.exe" /t 2>$null
    taskkill /f /im electron.exe /t 2>$null
    taskkill /f /im aldux-proxy-backend.exe /t 2>$null
    $ErrorActionPreference = "Continue"
    Start-Sleep -Seconds 1
    Write-Host "   Done!" -ForegroundColor Green

    # Step 2: 清理旧构建文件
    Write-Host "[2/5] 清理旧构建文件..." -ForegroundColor Yellow
    $ErrorActionPreference = "SilentlyContinue"
    if (Test-Path "dist") { Remove-Item -Recurse -Force "dist" -ErrorAction SilentlyContinue }
    if (Test-Path ".vite") { Remove-Item -Recurse -Force ".vite" -ErrorAction SilentlyContinue }
    if (Test-Path "release") { Remove-Item -Recurse -Force "release" -ErrorAction SilentlyContinue }
    if (Test-Path "release-new") { Remove-Item -Recurse -Force "release-new" -ErrorAction SilentlyContinue }
    if (Test-Path "build-output") { Remove-Item -Recurse -Force "build-output" -ErrorAction SilentlyContinue }
    $ErrorActionPreference = "Continue"
    Write-Host "   Done!" -ForegroundColor Green

    # Step 3: 构建 Go 后端和客户端
    Write-Host "[3/6] 构建 Go 后端和客户端..." -ForegroundColor Yellow
    
    # 构建 Go 后端
    Write-Host "   构建 Go 后端..." -ForegroundColor Gray
    Push-Location ..
    & go build -ldflags="-s -w" -o desktop\aldux-proxy-backend.exe .\desktop\go-backend
    if ($LASTEXITCODE -ne 0) {
        Pop-Location
        Write-Host "   Go 后端构建失败！" -ForegroundColor Red
        exit 1
    }
    
    # 构建 Client CLI
    Write-Host "   构建 Client CLI..." -ForegroundColor Gray
    & go build -ldflags="-s -w" -o desktop\aldux-proxy-client.exe .\client\cmd\cli
    if ($LASTEXITCODE -ne 0) {
        Pop-Location
        Write-Host "   Client CLI 构建失败！" -ForegroundColor Red
        exit 1
    }
    Pop-Location
    Write-Host "   Done!" -ForegroundColor Green
    
    # Step 4: 使用 npm 脚本构建
    Write-Host "[4/6] 编译前端..." -ForegroundColor Yellow
    
    # 构建渲染进程
    Write-Host "   构建渲染进程..." -ForegroundColor Gray
    & npm run build:renderer
    if ($LASTEXITCODE -ne 0) {
        Write-Host "   渲染进程构建失败！" -ForegroundColor Red
        exit 1
    }
    
    # 构建主进程
    Write-Host "   构建主进程..." -ForegroundColor Gray
    & npm run build:main
    if ($LASTEXITCODE -ne 0) {
        Write-Host "   主进程构建失败！" -ForegroundColor Red
        exit 1
    }
    Write-Host "   Done!" -ForegroundColor Green

    # Step 5: 使用 electron-builder 构建
    Write-Host "[5/7] 使用 electron-builder 打包..." -ForegroundColor Yellow
    Write-Host "   构建未打包版本 (win-unpacked)..." -ForegroundColor Gray
    & npx electron-builder --win --dir
    if ($LASTEXITCODE -ne 0) {
        Write-Host "   electron-builder 构建失败！" -ForegroundColor Red
        exit 1
    }
    Write-Host "   Done!" -ForegroundColor Green

    # Step 6: 完成
    Write-Host "[6/7] 构建成功完成！" -ForegroundColor Green
    Write-Host ""
    Write-Host "========================================" -ForegroundColor Cyan
    Write-Host "   构建输出位置：" -ForegroundColor Cyan
    Write-Host "   $((Resolve-Path "release/win-unpacked").Path)" -ForegroundColor White
    Write-Host "========================================" -ForegroundColor Cyan
    Write-Host ""

    # 验证构建
    Write-Host "验证构建结果..." -ForegroundColor Yellow
    $exePath = Join-Path "release/win-unpacked" "Aldux Proxy.exe"
    $appDir = Join-Path "release/win-unpacked" "resources/app"
    $backendPath = "aldux-proxy-backend.exe"
    $clientPath = "aldux-proxy-client.exe"
    
    if (Test-Path $exePath) { Write-Host "   ✅ Aldux Proxy.exe 存在" -ForegroundColor Green }
    else { Write-Host "   ❌ Aldux Proxy.exe 缺失" -ForegroundColor Red }
    
    if (Test-Path $appDir) { Write-Host "   ✅ resources/app 目录存在" -ForegroundColor Green }
    else { Write-Host "   ❌ resources/app 目录缺失" -ForegroundColor Red }
    
    if (Test-Path $backendPath) { Write-Host "   ✅ aldux-proxy-backend.exe 存在" -ForegroundColor Green }
    else { Write-Host "   ❌ aldux-proxy-backend.exe 缺失" -ForegroundColor Red }
    
    if (Test-Path $clientPath) { Write-Host "   ✅ aldux-proxy-client.exe 存在" -ForegroundColor Green }
    else { Write-Host "   ❌ aldux-proxy-client.exe 缺失" -ForegroundColor Red }
    Write-Host ""

    # 询问是否运行
    $choice = Read-Host "是否现在启动应用？(Y/N)"
    if ($choice -eq "Y" -or $choice -eq "y") {
        Write-Host "启动应用..." -ForegroundColor Green
        Start-Process $exePath
    }
}
catch {
    Write-Host "`n发生错误：$_" -ForegroundColor Red
    Write-Host "错误堆栈：$($_.ScriptStackTrace)" -ForegroundColor Red
    pause
    exit 1
}
