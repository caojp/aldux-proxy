#!/usr/bin/env bash
#
# Aldux Proxy 服务端卸载脚本（systemd 路径）
#
# 默认只停服务、禁用自启、删 unit 文件——不动你的配置、证书和数据。
# 要一并删除需要显式加 --purge。
#
# 用法:
#   sudo ./deploy/uninstall.sh            # 移除服务，保留配置/证书/数据
#   sudo ./deploy/uninstall.sh --purge    # 连同安装目录一起删除
#   sudo ./deploy/uninstall.sh --help
set -euo pipefail

INSTALL_DIR="${ALDUX_INSTALL_DIR:-/opt/aldux-proxy}"

SERVICES=("aldux-manager" "aldux-node")

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
log_info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

PURGE=0

usage() {
    cat <<EOF
用法: sudo $0 [选项]

选项:
  --purge      连同 $INSTALL_DIR 一起删除（配置、证书、数据都会丢）
  -h, --help   显示本帮助

环境变量:
  ALDUX_INSTALL_DIR   安装目录（默认 /opt/aldux-proxy）
EOF
}

parse_args() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --purge)   PURGE=1; shift ;;
            -h|--help) usage; exit 0 ;;
            *) log_error "未知选项: $1"; usage; exit 1 ;;
        esac
    done
}

require_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "需要 root 权限运行"
        exit 1
    fi
}

stop_services() {
    for unit in "${SERVICES[@]}"; do
        if systemctl list-unit-files "$unit.service" &>/dev/null; then
            log_info "停止并禁用 $unit ..."
            systemctl stop "$unit" 2>/dev/null || true
            systemctl disable "$unit" 2>/dev/null || true
        fi
    done
}

remove_units() {
    log_info "移除 unit 文件 ..."
    for unit in "${SERVICES[@]}"; do
        rm -f "/etc/systemd/system/$unit.service"
    done
    systemctl daemon-reload
    systemctl reset-failed 2>/dev/null || true
}

purge_install_dir() {
    if [[ $PURGE -ne 1 ]]; then
        log_info "保留 $INSTALL_DIR（配置、证书、数据都在里面）"
        log_info "要彻底删除请重新执行并加 --purge"
        return
    fi

    log_warn "即将删除 $INSTALL_DIR —— 配置、证书、数据都会丢失。"
    read -r -p "确认删除？输入 yes 继续: " reply
    if [[ "$reply" != "yes" ]]; then
        log_info "已取消，$INSTALL_DIR 保持不变"
        return
    fi

    rm -rf "$INSTALL_DIR"
    log_info "已删除 $INSTALL_DIR"
}

main() {
    echo "========================================="
    echo "  Aldux Proxy Server Uninstaller"
    echo "========================================="
    echo ""

    parse_args "$@"
    require_root

    stop_services
    remove_units
    purge_install_dir

    echo ""
    log_info "卸载完成"
    echo ""
}

main "$@"
