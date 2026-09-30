#!/usr/bin/env bash
# Aldux Proxy —— 服务端四件套的构建脚本
#
# 用法:
#   ./scripts/build.sh            # 构建当前平台
#   ./scripts/build.sh linux      # 交叉编译 linux/amd64
#   ./scripts/build.sh win        # 交叉编译 windows/amd64
#   ./scripts/build.sh darwin     # 交叉编译 darwin/arm64
#   ./scripts/build.sh --help
#
# 产出（目录名与 README 的部署/升级章节保持一致）:
#   dist/manager   # Manager（管理面 API + gRPC + 内嵌 Web 控制台）
#   dist/node      # Node（代理节点）
#   dist/client    # Client CLI
#   dist/initdb    # 数据库初始化工具（首次部署用；升级不需要）
#
# 注意：
#   - 桌面端的打包不在这里，见 desktop/scripts/build.sh。桌面端另行产出
#     aldux-proxy-backend / aldux-proxy-client 两个名字不同的二进制，
#     与本脚本无关，改名互不影响。
#   - 服务器上的 systemd unit 若按 README 写成 /opt/aldux-proxy/bin/manager
#     与 .../bin/node，则本脚本产物可直接对号入座。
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

产出:
  dist/manager  dist/node  dist/client  dist/initdb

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

# 清理上一轮的产物，避免不同目标/不同历史命名的二进制混在 dist/ 里
# （aldux-proxy-backend / -node / -server 是历史命名，一并清掉避免误用）
for stale in \
  manager node client initdb \
  aldux-proxy-backend aldux-proxy-node aldux-proxy-client aldux-proxy-server; do
  rm -f "dist/${stale}" "dist/${stale}.exe"
done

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
build_one manager ./manager/cmd
build_one node    ./node/cmd
build_one client  ./client/cmd/cli
build_one initdb  ./manager/cmd/initdb

echo ""
echo "[2/2] 完成"
echo ""
ls -lh dist/ | grep -v '^total' | grep -v '^d' || true
echo ""
echo "产物目录: dist/"
