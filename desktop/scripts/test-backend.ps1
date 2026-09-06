# Aldux Proxy 后端测试脚本

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Aldux Proxy 后端 API 测试" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# 测试登录 API
Write-Host "[1/4] 测试登录 API..." -ForegroundColor Yellow
$loginBody = @{
    username = "testuser"
    password = "testpass"
    adminApiUrl = "https://example.com/api"
} | ConvertTo-Json

try {
    $loginResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/login" -Method POST -ContentType "application/json" -Body $loginBody
    if ($loginResponse.success) {
        Write-Host "    ✓ 登录成功!" -ForegroundColor Green
        Write-Host "    用户: $($loginResponse.user.username)" -ForegroundColor Gray
        Write-Host "    服务器数量: $($loginResponse.servers.Count)" -ForegroundColor Gray
    } else {
        Write-Host "    ✗ 登录失败: $($loginResponse.message)" -ForegroundColor Red
    }
} catch {
    Write-Host "    ✗ 请求失败: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""

# 测试状态 API
Write-Host "[2/4] 测试状态 API..." -ForegroundColor Yellow
try {
    $statusResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/status" -Method GET
    Write-Host "    ✓ 状态获取成功!" -ForegroundColor Green
    Write-Host "    连接状态: $($statusResponse.connected)" -ForegroundColor Gray
    Write-Host "    当前服务器: $($statusResponse.serverName)" -ForegroundColor Gray
} catch {
    Write-Host "    ✗ 请求失败: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""

# 测试日志 API
Write-Host "[3/4] 测试日志 API..." -ForegroundColor Yellow
try {
    $logsResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/logs" -Method GET
    Write-Host "    ✓ 日志获取成功!" -ForegroundColor Green
    Write-Host "    日志条数: $($logsResponse.logs.Count)" -ForegroundColor Gray
    if ($logsResponse.logs.Count -gt 0) {
        Write-Host "    最新日志: $($logsResponse.logs[-1])" -ForegroundColor Gray
    }
} catch {
    Write-Host "    ✗ 请求失败: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""

# 测试断开连接 API
Write-Host "[4/4] 测试断开连接 API..." -ForegroundColor Yellow
try {
    $disconnectResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/disconnect" -Method POST
    Write-Host "    ✓ 断开请求成功!" -ForegroundColor Green
    Write-Host "    消息: $($disconnectResponse.message)" -ForegroundColor Gray
} catch {
    Write-Host "    ✗ 请求失败: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  测试完成!" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
