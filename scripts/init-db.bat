@echo off
echo Initializing Aldux Proxy Database...

set DB_DSN=root:password@tcp(127.0.0.1:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local

cd /d "%~dp0.."
go run ./manager/cmd/initdb/main.go

pause
