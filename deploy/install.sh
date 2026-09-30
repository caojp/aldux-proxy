#!/usr/bin/env bash
#
# Aldux Proxy 服务端安装脚本（systemd 路径）
#
# 只做三件事：把二进制与配置放到位、装 systemd unit、按需启动。
# 不做 YAML 改写——配置里的占位符需要你按实际环境填写，脚本会明确列出要改什么。
#
# 用法:
#   sudo ./deploy/install.sh              # 安装并启动
#   sudo ./deploy/install.sh --no-start   # 只安装，不启动
#   sudo ./deploy/install.sh --help
#
# 前置:
#   先在仓库根执行 ./scripts/build.sh linux，产出 dist/{manager,node,initdb}
#
# 目录布局（与 README 的「二进制部署」章节一致）:
#   /opt/aldux-proxy/bin/       manager  node  initdb
#   /opt/aldux-proxy/configs/   manager.yaml  node.yaml
#   /opt/aldux-proxy/certs/     证书
#   /opt/aldux-proxy/logs/
#   /opt/aldux-proxy/data/
set -euo pipefail

# 可用环境变量覆盖，便于在非 /opt 环境下演练
INSTALL_DIR="${ALDUX_INSTALL_DIR:-/opt/aldux-proxy}"
BIN_DIR="$INSTALL_DIR/bin"
CONFIG_DIR="$INSTALL_DIR/configs"
CERT_DIR="$INSTALL_DIR/certs"
LOG_DIR="$INSTALL_DIR/logs"
DATA_DIR="$INSTALL_DIR/data"

SERVICE_MANAGER="aldux-manager"
SERVICE_NODE="aldux-node"

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
log_info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

START_SERVICES=1

usage() {
    cat <<EOF
用法: sudo $0 [选项]

选项:
  --no-start   只安装，不启动服务
  -h, --help   显示本帮助

环境变量:
  ALDUX_INSTALL_DIR   安装目录（默认 /opt/aldux-proxy）
EOF
}

parse_args() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --no-start) START_SERVICES=0; shift ;;
            -h|--help)  usage; exit 0 ;;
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

require_systemd() {
    if ! command -v systemctl &>/dev/null; then
        log_error "未找到 systemctl。本脚本面向 systemd 环境；"
        log_error "若使用 Docker，请改用仓库根的 docker-compose.yml。"
        exit 1
    fi
}

# 校验构建产物齐全，缺什么直接说清楚
check_artifacts() {
    local missing=()
    for b in manager node initdb; do
        [[ -f "$REPO_DIR/dist/$b" ]] || missing+=("dist/$b")
    done
    if [[ ${#missing[@]} -gt 0 ]]; then
        log_error "缺少构建产物: ${missing[*]}"
        log_error "请先在仓库根执行: ./scripts/build.sh linux"
        exit 1
    fi
}

install_binaries() {
    log_info "安装二进制到 $BIN_DIR ..."
    mkdir -p "$BIN_DIR"
    for b in manager node initdb; do
        install -m 0755 "$REPO_DIR/dist/$b" "$BIN_DIR/$b"
        echo "    $b"
    done
}

create_dirs() {
    log_info "创建目录结构 ..."
    mkdir -p "$CONFIG_DIR" "$CERT_DIR" "$LOG_DIR" "$DATA_DIR"
    chmod 700 "$CERT_DIR"
}

# 已存在的配置绝不覆盖——里面是真实密钥与连接串
install_configs() {
    log_info "安装配置到 $CONFIG_DIR ..."

    local pairs=(
        "manager.example.yaml:manager.yaml"
        "node.example.yaml:node.yaml"
    )

    for pair in "${pairs[@]}"; do
        local src="$REPO_DIR/configs/${pair%%:*}"
        local dst="$CONFIG_DIR/${pair##*:}"

        if [[ -f "$dst" ]]; then
            log_warn "已存在，保留不动: $dst"
            continue
        fi
        if [[ ! -f "$src" ]]; then
            log_error "缺少示例配置: $src"
            exit 1
        fi
        install -m 0640 "$src" "$dst"
        echo "    $dst"
    done
}

# 检查配置里的占位符是否还没替换
check_placeholders() {
    log_info "检查配置中的未替换占位符 ..."

    local found=0
    for f in "$CONFIG_DIR/manager.yaml" "$CONFIG_DIR/node.yaml"; do
        [[ -f "$f" ]] || continue
        # 形如 <DB_HOST> / /path/to/... 的占位值
        if grep -qE '<[A-Z_]+>|/path/to/' "$f" 2>/dev/null; then
            log_warn "仍需填写: $f"
            grep -nE '<[A-Z_]+>|/path/to/' "$f" | sed 's/^/      /' || true
            found=1
        fi
    done

    if [[ $found -eq 1 ]]; then
        echo ""
        log_warn "上面这些占位符必须替换成真实值，否则服务起不来。"
        log_warn "manager.yaml 至少需要: database.dsn、redis.*、jwt.secret"
        log_warn "node.yaml   至少需要: node.manager_address、node.id"
        echo ""
    fi
}

check_certs() {
    log_info "检查证书 ..."

    local grpc_dir="$CERT_DIR/grpc"
    if [[ -f "$grpc_dir/server.crt" && -f "$grpc_dir/server.key" && -f "$grpc_dir/ca.crt" ]]; then
        log_info "发现 gRPC mTLS 证书，manager.yaml 的 grpc.* 可指向 $grpc_dir/"
    else
        log_warn "未发现 gRPC mTLS 证书（$grpc_dir/server.crt|server.key|ca.crt）"
        log_warn "manager.yaml 的 grpc.cert_file / key_file 留空时 gRPC 走明文，"
        log_warn "仅适用于 manager 与 node 同机且不对外暴露 50051 的场景。"
        log_warn "跨机部署请先准备 mTLS 证书再填写这三项。"
    fi

    if [[ ! -f "$CERT_DIR/server.crt" && ! -f "$CERT_DIR/ws.crt" ]]; then
        log_warn "未发现节点对外 TLS 证书（$CERT_DIR/server.crt 或 ws.crt）"
        log_warn "可执行 deploy/generate-cert.sh 生成自签证书，或放入你自己的证书。"
    fi
}

install_services() {
    log_info "安装 systemd unit ..."

    for unit in "$SERVICE_MANAGER" "$SERVICE_NODE"; do
        local src="$REPO_DIR/deploy/$unit.service"
        [[ -f "$src" ]] || { log_error "缺少 unit 文件: $src"; exit 1; }

        if [[ "$INSTALL_DIR" != "/opt/aldux-proxy" ]]; then
            # 非默认安装目录时把 unit 里的路径替换掉
            sed "s#/opt/aldux-proxy#$INSTALL_DIR#g" "$src" > "/etc/systemd/system/$unit.service"
        else
            install -m 0644 "$src" "/etc/systemd/system/$unit.service"
        fi
        echo "    /etc/systemd/system/$unit.service"
    done

    systemctl daemon-reload
}

start_services() {
    log_info "启用并启动服务 ..."
    systemctl enable "$SERVICE_MANAGER" "$SERVICE_NODE" >/dev/null 2>&1 || true
    systemctl restart "$SERVICE_MANAGER"

    # 给 manager 一点时间监听，再起 node
    sleep 2
    systemctl restart "$SERVICE_NODE"

    echo ""
    for unit in "$SERVICE_MANAGER" "$SERVICE_NODE"; do
        if systemctl is-active --quiet "$unit"; then
            log_info "$unit 已启动"
        else
            log_error "$unit 启动失败，最近日志："
            journalctl -u "$unit" -n 20 --no-pager || true
        fi
    done
}

show_next_steps() {
    echo ""
    log_info "安装完成"
    echo ""
    echo "  目录布局:"
    echo "    $BIN_DIR/       manager  node  initdb"
    echo "    $CONFIG_DIR/    manager.yaml  node.yaml"
    echo "    $CERT_DIR/"
    echo "    $LOG_DIR/"
    echo ""
    echo "  常用命令:"
    echo "    状态:   systemctl status $SERVICE_MANAGER $SERVICE_NODE"
    echo "    日志:   journalctl -u $SERVICE_MANAGER -f"
    echo "    重启:   systemctl restart $SERVICE_MANAGER $SERVICE_NODE"
    echo "    健康:   curl -fsS http://127.0.0.1:8090/api/health"
    echo ""
    echo "  首次部署还需要初始化数据库（initdb 不读配置文件，只认 DB_DSN 环境变量）:"
    echo "    DB_DSN='aldux:<密码>@tcp(<主机>:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local' \\"
    echo "      $BIN_DIR/initdb"
    echo "  注意: initdb 会创建默认账号 admin/admin123 与 test/test123，务必立即改密。"
    echo "  （升级时不需要，manager 启动会自动 AutoMigrate）"
    echo ""
    echo "  卸载: sudo $REPO_DIR/deploy/uninstall.sh"
    echo ""
}

main() {
    echo "========================================="
    echo "  Aldux Proxy Server Installer (systemd)"
    echo "========================================="
    echo ""

    parse_args "$@"
    require_root
    require_systemd
    check_artifacts

    log_info "仓库目录:   $REPO_DIR"
    log_info "安装目录:   $INSTALL_DIR"
    echo ""

    create_dirs
    install_binaries
    install_configs
    check_placeholders
    check_certs
    install_services

    if [[ $START_SERVICES -eq 1 ]]; then
        start_services
    else
        log_info "已跳过启动（--no-start）。启动命令："
        echo "    systemctl start $SERVICE_MANAGER $SERVICE_NODE"
    fi

    show_next_steps
}

main "$@"
