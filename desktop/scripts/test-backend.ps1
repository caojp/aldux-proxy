# Aldux Proxy Backend Test Script

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Aldux Proxy Backend API Test" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# Test login API
Write-Host "[1/4] Testing login API..." -ForegroundColor Yellow
$loginBody = @{
    username = "testuser"
    password = "testpass"
    adminApiUrl = "https://example.com/api"
} | ConvertTo-Json

try {
    $loginResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/login" -Method POST -ContentType "application/json" -Body $loginBody
    if ($loginResponse.success) {
        Write-Host "    [OK] Login succeeded!" -ForegroundColor Green
        Write-Host "    User: $($loginResponse.user.username)" -ForegroundColor Gray
        Write-Host "    Server count: $($loginResponse.servers.Count)" -ForegroundColor Gray
    } else {
        Write-Host "    [FAIL] Login failed: $($loginResponse.message)" -ForegroundColor Red
    }
} catch {
    Write-Host "    [FAIL] Request failed: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""

# Test status API
Write-Host "[2/4] Testing status API..." -ForegroundColor Yellow
try {
    $statusResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/status" -Method GET
    Write-Host "    [OK] Status fetched successfully!" -ForegroundColor Green
    Write-Host "    Connection status: $($statusResponse.connected)" -ForegroundColor Gray
    Write-Host "    Current server: $($statusResponse.serverName)" -ForegroundColor Gray
} catch {
    Write-Host "    [FAIL] Request failed: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""

# Test logs API
Write-Host "[3/4] Testing logs API..." -ForegroundColor Yellow
try {
    $logsResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/logs" -Method GET
    Write-Host "    [OK] Logs fetched successfully!" -ForegroundColor Green
    Write-Host "    Log entry count: $($logsResponse.logs.Count)" -ForegroundColor Gray
    if ($logsResponse.logs.Count -gt 0) {
        Write-Host "    Latest log: $($logsResponse.logs[-1])" -ForegroundColor Gray
    }
} catch {
    Write-Host "    [FAIL] Request failed: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""

# Test disconnect API
Write-Host "[4/4] Testing disconnect API..." -ForegroundColor Yellow
try {
    $disconnectResponse = Invoke-RestMethod -Uri "http://127.0.0.1:18080/api/disconnect" -Method POST
    Write-Host "    [OK] Disconnect request succeeded!" -ForegroundColor Green
    Write-Host "    Message: $($disconnectResponse.message)" -ForegroundColor Gray
} catch {
    Write-Host "    [FAIL] Request failed: $($_.Exception.Message)" -ForegroundColor Red
}

Write-Host ""
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Test complete!" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
