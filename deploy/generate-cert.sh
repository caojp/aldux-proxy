#!/bin/bash

set -e

CERT_DIR="/etc/aldux-proxy"
DAYS=365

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

usage() {
    echo "Usage: $0 [OPTIONS]"
    echo ""
    echo "Options:"
    echo "  -d, --domain DOMAIN    Domain name for certificate (default: localhost)"
    echo "  -o, --output DIR       Output directory (default: /etc/aldux-proxy)"
    echo "  -h, --help             Show this help message"
    echo ""
    echo "Examples:"
    echo "  $0                                    # Generate for localhost"
    echo "  $0 -d your-server.com                 # Generate for domain"
    echo "  $0 -d your-server.com -o /path/to/certs  # Custom output dir"
    exit 1
}

parse_args() {
    DOMAIN="localhost"
    CERT_DIR="/etc/aldux-proxy"

    while [[ $# -gt 0 ]]; do
        case $1 in
            -d|--domain)
                DOMAIN="$2"
                shift 2
                ;;
            -o|--output)
                CERT_DIR="$2"
                shift 2
                ;;
            -h|--help)
                usage
                ;;
            *)
                log_error "Unknown option: $1"
                usage
                ;;
        esac
    done
}

generate_ec_cert() {
    log_info "Generating EC certificate (prime256v1)..."

    openssl ecparam -name prime256v1 -out "$CERT_DIR/ecparam.pem"
    openssl req -x509 -nodes -newkey ec:"$CERT_DIR/ecparam.pem" \
        -keyout "$CERT_DIR/server.key" \
        -out "$CERT_DIR/server.crt" \
        -days $DAYS \
        -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=$DOMAIN"
    rm -f "$CERT_DIR/ecparam.pem"

    if [[ $? -eq 0 ]]; then
        log_info "EC certificate generated successfully!"
    else
        log_error "Failed to generate EC certificate"
        exit 1
    fi
}

generate_rsa_cert() {
    log_info "Generating RSA certificate (2048-bit)..."

    openssl req -x509 -newkey rsa:2048 -keyout "$CERT_DIR/server.key" -out "$CERT_DIR/server.crt" \
        -days $DAYS -nodes \
        -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=$DOMAIN"

    if [[ $? -eq 0 ]]; then
        log_info "RSA certificate generated successfully!"
    else
        log_error "Failed to generate RSA certificate"
        exit 1
    fi
}

generate_san_cert() {
    log_info "Generating certificate with SAN (Subject Alternative Names)..."

    cat > "$CERT_DIR/openssl.cnf" << 'EOF'
[req]
default_bits = 2048
prompt = no
default_md = sha256
distinguished_name = dn
x509_extensions = v3_ext

[dn]
C = CN
ST = Beijing
L = Beijing
O = AlduxProxy
OU = Security
CN = DOMAIN_PLACEHOLDER

[v3_ext]
subjectAltName = @alt_names

[alt_names]
DNS.1 = DOMAIN_PLACEHOLDER
DNS.2 = *.DOMAIN_PLACEHOLDER
EOF

    sed -i "s/DOMAIN_PLACEHOLDER/$DOMAIN/g" "$CERT_DIR/openssl.cnf"

    openssl req -x509 -newkey rsa:2048 -nodes \
        -keyout "$CERT_DIR/server.key" \
        -out "$CERT_DIR/server.crt" \
        -days $DAYS \
        -config "$CERT_DIR/openssl.cnf"

    rm -f "$CERT_DIR/openssl.cnf"

    if [[ $? -eq 0 ]]; then
        log_info "SAN certificate generated successfully!"
    else
        log_error "Failed to generate SAN certificate"
        exit 1
    fi
}

set_permissions() {
    log_info "Setting permissions..."

    chmod 600 "$CERT_DIR/server.key"
    chmod 644 "$CERT_DIR/server.crt"

    if [[ -n "$ALDOX_USER" ]]; then
        chown "$ALDOX_USER:$ALDOX_USER" "$CERT_DIR/server.key" "$CERT_DIR/server.crt" 2>/dev/null || true
    fi

    log_info "Permissions set"
}

verify_cert() {
    log_info "Verifying certificate..."

    local cert_fingerprint=$(openssl x509 -noout -fingerprint -sha256 -in "$CERT_DIR/server.crt" 2>/dev/null | cut -d= -f2)
    log_info "Certificate SHA256 fingerprint: $cert_fingerprint"

    log_info "Certificate details:"
    echo ""
    openssl x509 -in "$CERT_DIR/server.crt" -noout -text | grep -E "(Subject:|Issuer:|Not Before:|Not After:|Public Key Algorithm:)" || true
    echo ""
}

show_result() {
    echo ""
    log_info "Certificate generation complete!"
    echo ""
    echo "Files created:"
    echo "  Certificate: $CERT_DIR/server.crt"
    echo "  Private Key: $CERT_DIR/server.key"
    echo ""
    echo "Certificate expires: $(openssl x509 -enddate -noout -in "$CERT_DIR/server.crt" | cut -d= -f2)"
    echo ""
    echo "To use with Aldux-Proxy, add to your config:"
    echo "  tls_cert: \"$CERT_DIR/server.crt\""
    echo "  tls_key: \"$CERT_DIR/server.key\""
    echo ""
}

main() {
    echo "========================================="
    echo "  Aldux Proxy Certificate Generator"
    echo "========================================="
    echo ""

    check_root
    parse_args "$@"

    log_info "Domain: $DOMAIN"
    log_info "Output directory: $CERT_DIR"
    echo ""

    if [[ -f "$CERT_DIR/server.crt" ]] || [[ -f "$CERT_DIR/server.key" ]]; then
        log_warn "Certificate files already exist in $CERT_DIR"
        read -p "Overwrite? [y/N] " -n 1 -r
        echo
        if [[ ! $REPLY =~ ^[Yy]$ ]]; then
            log_info "Aborted"
            exit 0
        fi
    fi

    mkdir -p "$CERT_DIR"

    if command -v openssl &> /dev/null; then
        log_info "OpenSSL version: $(openssl version)"
    else
        log_error "OpenSSL is not installed"
        exit 1
    fi

    echo ""
    echo "Select certificate type:"
    echo "  1) EC certificate (prime256v1) - Recommended, faster generation"
    echo "  2) RSA certificate (2048-bit) - Maximum compatibility"
    echo "  3) RSA certificate with SAN - For multiple domains"
    echo ""
    read -p "Enter choice [1-3] (default: 1): " choice
    choice=${choice:-1}

    case $choice in
        1)
            generate_ec_cert
            ;;
        2)
            generate_rsa_cert
            ;;
        3)
            generate_san_cert
            ;;
        *)
            log_error "Invalid choice: $choice"
            exit 1
            ;;
    esac

    set_permissions
    verify_cert
    show_result
}

main "$@"
