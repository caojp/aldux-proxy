@echo off
echo Starting Aldux Proxy Manager Server...

set DB_DSN=root:password@tcp(127.0.0.1:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local
set HTTP_ADDR=:8080
set GRPC_ADDR=:50051

cd /d "%~dp0.."
go run ./manager/cmd/main.go

pause
