$CERT_DIR = "certs"
if (-not (Test-Path $CERT_DIR)) {
    New-Item -ItemType Directory -Force -Path $CERT_DIR | Out-Null
}

Write-Host "生成自签名证书..."

$env:OPENSSL_CONF = "/dev/null"

$certSubject = "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=localhost"

$openSSLCmd = @"
openssl req -x509 -nodes -newkey ec:prime256v1 -keyout '$CERT_DIR\server.key' -out '$CERT_DIR\server.crt' -days 365 -subj '$certSubject'
"@

try {
    Invoke-Expression $openSSLCmd
    Write-Host "证书已生成:"
    Write-Host "  私钥: $CERT_DIR\server.key"
    Write-Host "  证书: $CERT_DIR\server.crt"
    Write-Host "生成完成!"
} catch {
    Write-Host "生成证书失败: $_" -ForegroundColor Red
    Write-Host "请确保已安装 OpenSSL" -ForegroundColor Yellow
}
