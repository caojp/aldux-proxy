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

check_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "This script must be run as root"
        exit 1
    fi
}

stop_service() {
    log_info "Stopping service..."
    systemctl stop $SERVICE_NAME || true
    systemctl disable $SERVICE_NAME || true
}

remove_service() {
    log_info "Removing systemd service..."
    rm -f /etc/systemd/system/$SERVICE_NAME.service
    systemctl daemon-reload
}

remove_files() {
    log_info "Removing files..."
    rm -rf "$INSTALL_DIR"
    rm -rf "$LOG_DIR"
}

remove_config() {
    read -p "Remove configuration files? [y/N]: " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        log_info "Removing configuration..."
        rm -rf "$CONFIG_DIR"
    else
        log_info "Configuration preserved at $CONFIG_DIR"
    fi
}

remove_user() {
    if id -u aldux &>/dev/null; then
        read -p "Remove aldux user? [y/N]: " -n 1 -r
        echo
        if [[ $REPLY =~ ^[Yy]$ ]]; then
            log_info "Removing user..."
            userdel aldux || true
        fi
    fi
}

main() {
    echo "========================================="
    echo "  Aldux Proxy Server Uninstaller"
    echo "========================================="
    echo ""
    
    check_root
    stop_service
    remove_service
    remove_files
    remove_config
    remove_user
    
    echo ""
    log_info "Uninstallation complete!"
}

main "$@"
