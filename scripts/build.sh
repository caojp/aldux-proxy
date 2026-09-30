#!/usr/bin/env bash
# Aldux Proxy —— 服务端三件套的构建脚本
#
# 用法:
#   ./scripts/build.sh            # 构建当前平台
#   ./scripts/build.sh linux      # 交叉编译 linux/amd64
#   ./scripts/build.sh win        # 交叉编译 windows/amd64
#   ./scripts/build.sh darwin     # 交叉编译 darwin/arm64
#   ./scripts/build.sh --help
#
# 产出:
#   dist/aldux-proxy-backend      # Manager（管理面 + Web 控制台）
#   dist/aldux-proxy-node         # Node（代理节点）
#   dist/aldux-proxy-client       # Client CLI
#
# 注意：桌面端的打包不在这里，见 desktop/scripts/build.sh。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

usage() {
  cat <<'EOF'
用法: build.sh [目标]

目标:
  (无)      构建当前平台
  linux     交叉编译 linux/amd64
  win       交叉编译 windows/amd64
  darwin    交叉编译 darwin/arm64
  -h|--help 显示本帮助

示例:
  ./scripts/build.sh
  ./scripts/build.sh linux
EOF
}

TARGET="${1:-}"

case "$TARGET" in
  -h|--help|help)
    usage
    exit 0
    ;;
  linux)  GOOS_T=linux  GOARCH_T=amd64 ;;
  win)    GOOS_T=windows GOARCH_T=amd64 ;;
  darwin) GOOS_T=darwin GOARCH_T=arm64 ;;
  "")
    # 跟随宿主平台
    GOOS_T="$(go env GOOS)"
    GOARCH_T="$(go env GOARCH)"
    ;;
  *)
    echo "[ERROR] 未知目标: '$TARGET'" >&2
    echo "" >&2
    usage >&2
    exit 1
    ;;
esac

# Windows 目标需要 .exe 后缀
EXT=""
[ "$GOOS_T" = "windows" ] && EXT=".exe"

export GOOS="$GOOS_T"
export GOARCH="$GOARCH_T"

echo "========================================"
echo " Aldux Proxy 构建"
echo " 目标平台: ${GOOS_T}/${GOARCH_T}"
echo "========================================"
echo ""

mkdir -p dist

# 清理上一轮的产物，避免不同目标的二进制混在 dist/ 里
rm -f dist/aldux-proxy-backend dist/aldux-proxy-backend.exe
rm -f dist/aldux-proxy-node    dist/aldux-proxy-node.exe
rm -f dist/aldux-proxy-client  dist/aldux-proxy-client.exe

# 与 scripts/build.bat 保持一致的三件套
build_one() {
  local name="$1" pkg="$2"
  local out="dist/${name}${EXT}"

  echo "  → ${name} (${pkg})"
  if ! go build -ldflags="-s -w" -o "$out" "$pkg"; then
    echo "" >&2
    echo "[ERROR] 构建失败: ${name}" >&2
    exit 1
  fi
}

echo "[1/2] 构建二进制..."
build_one aldux-proxy-backend ./manager/cmd
build_one aldux-proxy-node    ./node/cmd
build_one aldux-proxy-client  ./client/cmd/cli

echo ""
echo "[2/2] 完成"
echo ""
ls -lh dist/ | grep -v '^total' | grep -v '^d' || true
echo ""
echo "产物目录: dist/"
