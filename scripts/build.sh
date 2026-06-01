#!/bin/bash

echo "========================================"
echo "Aldux Proxy 交叉编译脚本"
echo "========================================"
echo ""

# 设置 Go 环境
export GOOS=linux
export GOARCH=amd64

# 创建输出目录
mkdir -p dist

echo "[1/4] 清理旧构建..."
rm -f dist/aldux-proxy-server
rm -f dist/aldux-proxy-client

echo ""
echo "[2/4] 构建服务端..."
go build -ldflags="-s -w" -o dist/aldux-proxy-server ./internal/server
if [ $? -ne 0 ]; then
    echo "服务端构建失败！"
    exit 1
fi
echo "服务端构建成功: dist/aldux-proxy-server"

echo ""
echo "[3/4] 构建客户端..."
go build -ldflags="-s -w" -o dist/aldux-proxy-client ./internal/client
if [ $? -ne 0 ]; then
    echo "客户端构建失败！"
    exit 1
fi
echo "客户端构建成功: dist/aldux-proxy-client"

echo ""
echo "[4/4] 设置执行权限..."
chmod +x dist/aldux-proxy-server
chmod +x dist/aldux-proxy-client

echo ""
echo "========================================"
echo "构建完成！"
echo "输出目录: dist/"
echo "========================================"
echo ""
