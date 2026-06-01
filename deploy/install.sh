#!/bin/bash

set -e

INSTALL_DIR="/opt/aldux-proxy"
CONFIG_DIR="/etc/aldux-proxy"
LOG_DIR="/var/log/aldux-proxy"
SERVICE_NAME="aldux-proxy"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

check_os() {
    if [[ -f /etc/redhat-release ]]; then
        OS="centos"
        log_info "Detected CentOS/RHEL system"
    elif [[ -f /etc/debian_version ]]; then
        OS="debian"
        log_info "Detected Debian/Ubuntu system"
    else
        OS="unknown"
        log_warn "Unknown OS, attempting to continue..."
    fi
}

check_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "This script must be run as root"
        exit 1
    fi
}

install_dependencies() {
    log_info "Checking dependencies..."

    if ! command -v systemctl &> /dev/null; then
        log_error "systemd is required but not found"
        exit 1
    fi

    if [[ "$OS" == "centos" ]]; then
        log_info "Installing dependencies for CentOS..."
        if command -v yum &> /dev/null; then
            yum install -y openssl || true
        fi

        if command -v firewall-cmd &> /dev/null; then
            log_info "Configuring firewall..."
            firewall-cmd --permanent --add-port=8443/tcp || true
            firewall-cmd --permanent --add-port=9090/tcp || true
            firewall-cmd --reload || true
        else
            log_warn "firewalld not found, skipping firewall configuration"
        fi
    elif [[ "$OS" == "debian" ]]; then
        log_info "Installing dependencies for Debian/Ubuntu..."
        apt-get update || true
        apt-get install -y openssl || true
    fi
}

create_user() {
    if ! id -u aldux &>/dev/null; then
        log_info "Creating aldux user..."
        useradd -r -s /bin/false aldux
    else
        log_info "User aldux already exists"
    fi
}

install_binary() {
    log_info "Installing binary..."
    
    mkdir -p "$INSTALL_DIR"
    mkdir -p "$INSTALL_DIR/data"
    
    if [[ -f "./aldux-proxy-server" ]]; then
        cp ./aldux-proxy-server "$INSTALL_DIR/"
        chmod +x "$INSTALL_DIR/aldux-proxy-server"
    else
        log_error "Binary not found. Please build first: go build -o aldux-proxy-server ./internal/server"
        exit 1
    fi
    
    chown -R aldux:aldux "$INSTALL_DIR"
}

install_config() {
    log_info "Installing configuration..."
    
    mkdir -p "$CONFIG_DIR"
    
    if [[ ! -f "$CONFIG_DIR/server.yaml" ]]; then
        if [[ -f "./configs/server.yaml" ]]; then
            cp ./configs/server.yaml "$CONFIG_DIR/"
        else
            log_warn "No default config found, creating minimal config..."
            cat > "$CONFIG_DIR/server.yaml" << EOF
server:
  listen: ":8443"
  tls_cert: "/etc/aldux-proxy/server.crt"
  tls_key: "/etc/aldux-proxy/server.key"
  ws_path: "/ws"

admin:
  listen: "127.0.0.1:9090"
  enable: true

log:
  level: "info"
  path: "/var/log/aldux-proxy"
EOF
        fi
    fi
    
    chmod 600 "$CONFIG_DIR/server.yaml"
}

install_certs() {
    log_info "Installing certificates..."

    if [[ ! -f "$CONFIG_DIR/server.crt" ]] || [[ ! -f "$CONFIG_DIR/server.key" ]]; then
        log_info "No certificates found, generating self-signed certificate..."

        if command -v openssl &> /dev/null; then
            openssl ecparam -name prime256v1 -out "$CONFIG_DIR/ecparam.pem"
            openssl req -x509 -nodes -newkey ec:"$CONFIG_DIR/ecparam.pem" \
                -keyout "$CONFIG_DIR/server.key" \
                -out "$CONFIG_DIR/server.crt" \
                -days 365 \
                -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=localhost"
            rm -f "$CONFIG_DIR/ecparam.pem"

            chmod 600 "$CONFIG_DIR/server.key"
            chmod 644 "$CONFIG_DIR/server.crt"

            log_info "Self-signed certificate generated successfully!"
        else
            log_warn "OpenSSL not found, please install certificates manually"
            log_warn "Place certificates at: $CONFIG_DIR/server.crt and $CONFIG_DIR/server.key"
        fi
    else
        log_info "Certificates already exist, skipping..."
    fi
}

install_service() {
    log_info "Installing systemd service..."
    
    if [[ -f "./deploy/aldux-proxy.service" ]]; then
        cp ./deploy/aldux-proxy.service /etc/systemd/system/
    else
        log_error "Service file not found"
        exit 1
    fi
    
    systemctl daemon-reload
    systemctl enable $SERVICE_NAME
    
    log_info "Service installed and enabled"
}

create_log_dir() {
    log_info "Creating log directory..."
    
    mkdir -p "$LOG_DIR"
    chown aldux:aldux "$LOG_DIR"
    chmod 750 "$LOG_DIR"
}

start_service() {
    log_info "Starting service..."
    
    systemctl start $SERVICE_NAME
    sleep 2
    
    if systemctl is-active --quiet $SERVICE_NAME; then
        log_info "Service started successfully"
    else
        log_error "Service failed to start"
        journalctl -u $SERVICE_NAME -n 20 --no-pager
        exit 1
    fi
}

show_status() {
    echo ""
    log_info "Installation complete!"
    echo ""
    echo "Service status:"
    systemctl status $SERVICE_NAME --no-pager || true
    echo ""
    echo "Useful commands:"
    echo "  Start:   systemctl start $SERVICE_NAME"
    echo "  Stop:    systemctl stop $SERVICE_NAME"
    echo "  Restart: systemctl restart $SERVICE_NAME"
    echo "  Status:  systemctl status $SERVICE_NAME"
    echo "  Logs:    journalctl -u $SERVICE_NAME -f"
    echo ""
}

main() {
    echo "========================================="
    echo "  Aldux Proxy Server Installer"
    echo "========================================="
    echo ""

    check_root
    check_os
    install_dependencies
    create_user
    install_binary
    install_config
    install_certs
    create_log_dir
    install_service
    start_service
    show_status
}

main "$@"
