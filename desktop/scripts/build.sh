#!/usr/bin/env bash
# Aldux Proxy Desktop — 跨平台构建脚本
# 用法:
#   ./scripts/build.sh --help
#   ./scripts/build.sh mac      # 构建 macOS DMG
#   ./scripts/build.sh win      # 构建 Windows NSIS 安装包
#   ./scripts/build.sh linux    # 构建 Linux AppImage
#   ./scripts/build.sh all      # 构建全部平台
set -euo pipefail

# ─── 定位 desktop 目录 ───
# 脚本位于 desktop/scripts/，需切到 desktop/ 作为工作目录
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DESKTOP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$DESKTOP_DIR"

# ─── 帮助函数 ───
usage() {
  cat <<EOF
用法: $(basename "$0") <目标> [选项]

目标:
  mac     构建 macOS DMG
  win     构建 Windows NSIS 安装包
  linux   构建 Linux AppImage
  all     构建全部平台 (mac + win + linux)

选项:
  -h, --help, help   显示本帮助并退出

示例:
  $(basename "$0") mac
  $(basename "$0") all
EOF
}

# ─── 参数解析（最先执行：任何非法参数立即退出，不做任何构建）───
TARGET="${1:-}"

case "$TARGET" in
  -h|--help|help|"")
    usage
    [[ -z "$TARGET" ]] && exit 1 || exit 0
    ;;
  mac|win|linux|all)
    # 合法目标，继续
    ;;
  *)
    echo "[ERROR] 未知目标: '$TARGET'" >&2
    echo "" >&2
    usage >&2
    exit 1
    ;;
esac

# ─── 依赖检查 ───
if [[ ! -d node_modules ]]; then
  echo "[ERROR] 缺少 npm 依赖，请先在 desktop/ 目录运行: npm install" >&2
  exit 1
fi
if [[ ! -x node_modules/.bin/electron-builder ]]; then
  echo "[ERROR] 缺少 electron-builder，请先运行: npm install" >&2
  exit 1
fi
if ! command -v go >/dev/null 2>&1; then
  echo "[ERROR] 需要 Go 工具链 (>= 1.21)" >&2
  exit 1
fi

ROOT_DIR="$(cd .. && pwd)"

# ─── 镜像加速 (国内环境) ───
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export ELECTRON_MIRROR="${ELECTRON_MIRROR:-https://npmmirror.com/mirrors/electron/}"
export ELECTRON_BUILDER_BINARIES_DOWNLOAD_OVERRIDE_URL="${ELECTRON_BUILDER_BINARIES_DOWNLOAD_OVERRIDE_URL:-https://github.com/electron-userland/electron-builder-binaries/releases/download/dmg-builder@1.2.0}"
unset NPM_CONFIG_ELECTRON_BUILDER_BINARIES_CUSTOM_DIR 2>/dev/null || true
unset npm_config_electron_builder_binaries_custom_dir 2>/dev/null || true

# ─── 自动更新发布地址 ───
# electron-builder 需要在构建时解析 publish.url，未设置则用占位默认值。
# 实际发布时通过环境变量覆盖: export UPDATE_SERVER_URL="https://your-server/updates"
export UPDATE_SERVER_URL="${UPDATE_SERVER_URL:-https://aldux-proxy.com/updates}"

# ─── 清理旧产物 ───
echo "[1/3] 清理旧产物..."
rm -rf dist release
rm -f aldux-proxy-backend aldux-proxy-client
rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

# ─── 构建前端 (renderer + main process) ───
echo "[2/3] 构建前端 (renderer + main process)..."
npm run build:renderer
npm run build:main

# ─── 平台配置 ───
declare -a PLATFORMS=()
case "$TARGET" in
  mac)   PLATFORMS=("mac") ;;
  win)   PLATFORMS=("win") ;;
  linux) PLATFORMS=("linux") ;;
  all)   PLATFORMS=("mac" "win" "linux") ;;
esac

TOTAL=${#PLATFORMS[@]}
STEP=0

echo "[3/3] 打包平台: ${PLATFORMS[*]}"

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
echo "  构建完成！产物目录: $DESKTOP_DIR/release"
echo "=========================================="
ls -lh release/ 2>/dev/null | grep -v '^total' | grep -v '^d' || echo "  (无文件)"
