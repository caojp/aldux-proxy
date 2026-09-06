#!/usr/bin/env bash
# Aldux Proxy Desktop — 跨平台构建脚本
# 用法:
#   ./build.sh mac      # 构建 macOS DMG
#   ./build.sh win      # 构建 Windows NSIS 安装包
#   ./build.sh linux    # 构建 Linux AppImage
#   ./build.sh all      # 构建全部平台
set -euo pipefail

cd "$(dirname "$0")"

# ─── 参数解析 ───
TARGET="${1:-}"
if [[ -z "$TARGET" ]]; then
  echo "用法: $0 <mac|win|linux|all>"
  echo "  mac   — 构建 macOS DMG"
  echo "  win   — 构建 Windows NSIS 安装包"
  echo "  linux — 构建 Linux AppImage"
  echo "  all   — 构建全部平台"
  exit 1
fi

# ─── 依赖检查 ───
if [[ ! -x node_modules/.bin/electron-builder ]]; then
  echo "[ERROR] 缺少 npm 依赖，请先运行: npm install" >&2
  exit 1
fi
if ! command -v go >/dev/null 2>&1; then
  echo "[ERROR] 需要 Go 工具链" >&2
  exit 1
fi

ROOT_DIR="$(cd .. && pwd)"

# ─── 镜像加速 (国内环境) ───
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export ELECTRON_MIRROR="${ELECTRON_MIRROR:-https://npmmirror.com/mirrors/electron/}"
export ELECTRON_BUILDER_BINARIES_DOWNLOAD_OVERRIDE_URL="${ELECTRON_BUILDER_BINARIES_DOWNLOAD_OVERRIDE_URL:-https://github.com/electron-userland/electron-builder-binaries/releases/download/dmg-builder@1.2.0}"
unset NPM_CONFIG_ELECTRON_BUILDER_BINARIES_CUSTOM_DIR 2>/dev/null || true
unset npm_config_electron_builder_binaries_custom_dir 2>/dev/null || true

# ─── 清理旧产物 ───
rm -rf dist release
rm -f aldux-proxy-backend aldux-proxy-client
rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

# ─── 构建前端 (renderer + main process) ───
echo "[1] 构建前端 (renderer + main process)..."
npm run build:renderer
npm run build:main

# ─── 平台配置 ───
# 每个平台需要: GOOS/GOARCH、二进制后缀、electron-builder flag
declare -a PLATFORMS=()

case "$TARGET" in
  mac)   PLATFORMS=("mac")   ;;
  win)   PLATFORMS=("win")   ;;
  linux) PLATFORMS=("linux") ;;
  all)   PLATFORMS=("mac" "win" "linux") ;;
  *)
    echo "[ERROR] 未知目标: $TARGET (可选: mac, win, linux, all)" >&2
    exit 1
    ;;
esac

TOTAL=${#PLATFORMS[@]}
STEP=0

for PLATFORM in "${PLATFORMS[@]}"; do
  STEP=$((STEP + 1))
  echo ""
  echo "=========================================="
  echo "  [$STEP/$TOTAL] 构建 $PLATFORM"
  echo "=========================================="

  # 清理上一轮的 Go 二进制
  rm -f aldux-proxy-backend aldux-proxy-client
  rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

  case "$PLATFORM" in
    mac)
      echo "  → 交叉编译 Go 二进制 (darwin/arm64)..."
      GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o aldux-proxy-backend "$ROOT_DIR/desktop/go-backend"
      GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o aldux-proxy-client "$ROOT_DIR/client/cmd/cli"
      chmod 755 aldux-proxy-backend aldux-proxy-client
      EB_FLAG="--mac"
      ;;
    win)
      echo "  → 交叉编译 Go 二进制 (windows/amd64)..."
      GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-backend.exe "$ROOT_DIR/desktop/go-backend"
      GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-client.exe "$ROOT_DIR/client/cmd/cli"
      EB_FLAG="--win"
      ;;
    linux)
      echo "  → 交叉编译 Go 二进制 (linux/amd64)..."
      GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-backend "$ROOT_DIR/desktop/go-backend"
      GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-client "$ROOT_DIR/client/cmd/cli"
      chmod 755 aldux-proxy-backend aldux-proxy-client
      EB_FLAG="--linux"
      ;;
  esac

  echo "  → 运行 electron-builder $EB_FLAG..."
  npx electron-builder $EB_FLAG --publish never

  echo "  ✓ $PLATFORM 构建完成"
done

# ─── 清理临时 Go 二进制 ───
rm -f aldux-proxy-backend aldux-proxy-client
rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

# ─── 汇总 ───
echo ""
echo "=========================================="
echo "  构建完成！产物目录: $PWD/release"
echo "=========================================="
ls -lh release/ 2>/dev/null | grep -v '^total' | grep -v '^d' || echo "  (无文件)"
