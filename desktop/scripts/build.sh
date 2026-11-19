#!/usr/bin/env bash
# Aldux Proxy Desktop - Cross-platform Build Script
# Usage:
#   ./scripts/build.sh --help
#   ./scripts/build.sh mac      # Build macOS DMG
#   ./scripts/build.sh win      # Build Windows NSIS installer
#   ./scripts/build.sh linux    # Build Linux AppImage
#   ./scripts/build.sh all      # Build all platforms
set -euo pipefail

# --- Locate the desktop directory ---
# This script lives in desktop/scripts/, so switch to desktop/ as working dir
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DESKTOP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$DESKTOP_DIR"

# --- Help function ---
usage() {
  cat <<EOF
Usage: $(basename "$0") <target> [options]

Targets:
  mac     Build macOS DMG
  win     Build Windows NSIS installer
  linux   Build Linux AppImage
  all     Build all platforms (mac + win + linux)

Options:
  -h, --help, help   Show this help message and exit

Examples:
  $(basename "$0") mac
  $(basename "$0") all
EOF
}

# --- Argument parsing (runs first: invalid arguments exit immediately) ---
TARGET="${1:-}"

case "$TARGET" in
  -h|--help|help|"")
    usage
    [[ -z "$TARGET" ]] && exit 1 || exit 0
    ;;
  mac|win|linux|all)
    # Valid target, continue
    ;;
  *)
    echo "[ERROR] Unknown target: '$TARGET'" >&2
    echo "" >&2
    usage >&2
    exit 1
    ;;
esac

# --- Dependency check ---
if [[ ! -d node_modules ]]; then
  echo "[ERROR] Missing npm dependencies. Run this first in the desktop/ directory: npm install" >&2
  exit 1
fi
if [[ ! -x node_modules/.bin/electron-builder ]]; then
  echo "[ERROR] Missing electron-builder. Run this first: npm install" >&2
  exit 1
fi
if ! command -v go >/dev/null 2>&1; then
  echo "[ERROR] Go toolchain is required (>= 1.21)" >&2
  exit 1
fi

ROOT_DIR="$(cd .. && pwd)"

# --- Mirror acceleration (for slow networks) ---
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export ELECTRON_MIRROR="${ELECTRON_MIRROR:-https://npmmirror.com/mirrors/electron/}"
export ELECTRON_BUILDER_BINARIES_DOWNLOAD_OVERRIDE_URL="${ELECTRON_BUILDER_BINARIES_DOWNLOAD_OVERRIDE_URL:-https://github.com/electron-userland/electron-builder-binaries/releases/download/dmg-builder@1.2.0}"
unset NPM_CONFIG_ELECTRON_BUILDER_BINARIES_CUSTOM_DIR 2>/dev/null || true
unset npm_config_electron_builder_binaries_custom_dir 2>/dev/null || true

# --- Auto-update publish URL ---
# electron-builder resolves publish.url at build time; use a placeholder default
# when unset. Override for real releases via:
#   export UPDATE_SERVER_URL="https://your-server/updates"
export UPDATE_SERVER_URL="${UPDATE_SERVER_URL:-https://aldux-proxy.com/updates}"

# --- Clean old build artifacts ---
echo "[1/3] Cleaning old build artifacts..."
rm -rf dist release
rm -f aldux-proxy-backend aldux-proxy-client
rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

# --- Build frontend (renderer + main process) ---
echo "[2/3] Building frontend (renderer + main process)..."
npm run build:renderer
npm run build:main

# --- Platform configuration ---
declare -a PLATFORMS=()
case "$TARGET" in
  mac)   PLATFORMS=("mac") ;;
  win)   PLATFORMS=("win") ;;
  linux) PLATFORMS=("linux") ;;
  all)   PLATFORMS=("mac" "win" "linux") ;;
esac

TOTAL=${#PLATFORMS[@]}
STEP=0

echo "[3/3] Packaging platforms: ${PLATFORMS[*]}"

for PLATFORM in "${PLATFORMS[@]}"; do
  STEP=$((STEP + 1))
  echo ""
  echo "=========================================="
  echo "  [$STEP/$TOTAL] Building $PLATFORM"
  echo "=========================================="

  # Clean Go binaries from the previous round
  rm -f aldux-proxy-backend aldux-proxy-client
  rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

  case "$PLATFORM" in
    mac)
      echo "  -> Cross-compiling Go binaries (darwin/arm64)..."
      GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o aldux-proxy-backend "$ROOT_DIR/desktop/go-backend"
      GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o aldux-proxy-client "$ROOT_DIR/client/cmd/cli"
      chmod 755 aldux-proxy-backend aldux-proxy-client
      EB_FLAG="--mac"
      ;;
    win)
      echo "  -> Cross-compiling Go binaries (windows/amd64)..."
      GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-backend.exe "$ROOT_DIR/desktop/go-backend"
      GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-client.exe "$ROOT_DIR/client/cmd/cli"
      EB_FLAG="--win"
      ;;
    linux)
      echo "  -> Cross-compiling Go binaries (linux/amd64)..."
      GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-backend "$ROOT_DIR/desktop/go-backend"
      GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-client "$ROOT_DIR/client/cmd/cli"
      chmod 755 aldux-proxy-backend aldux-proxy-client
      EB_FLAG="--linux"
      ;;
  esac

  echo "  -> Running electron-builder $EB_FLAG..."
  npx electron-builder $EB_FLAG --publish never

  echo "  [OK] $PLATFORM build complete"
done

# --- Clean up temporary Go binaries ---
rm -f aldux-proxy-backend aldux-proxy-client
rm -f aldux-proxy-backend.exe aldux-proxy-client.exe

# --- Summary ---
echo ""
echo "=========================================="
echo "  Build complete! Output directory: $DESKTOP_DIR/release"
echo "=========================================="
ls -lh release/ 2>/dev/null | grep -v '^total' | grep -v '^d' || echo "  (no files)"
