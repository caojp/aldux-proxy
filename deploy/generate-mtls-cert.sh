#!/usr/bin/env bash
#
# 生成 manager ↔ node 之间 gRPC 双向 TLS（mTLS）所需的证书。
#
# 为什么不能直接用 deploy/generate-cert.sh：
#   那个脚本只产出一张自签的 server.crt / server.key（给 node 对外 8443 用），
#   既没有 CA、也没有客户端证书 —— 而 manager 侧的 gRPC 是**强制双向**的
#   （tls.RequireAndVerifyClientCert），必须校验客户端证书由 CA 签发。
#   见 manager/internal/grpc/server.go 的 loadTLSCredentials。
#
# 用法:
#   ./deploy/generate-mtls-cert.sh                       # 写到 certs/，不生成 8443 证书
#   ./deploy/generate-mtls-cert.sh -d www.aldus.cn       # 同时生成 8443 用的 server.crt
#   ./deploy/generate-mtls-cert.sh -o /opt/aldux-proxy/certs
#   ./deploy/generate-mtls-cert.sh --force               # 覆盖已存在的证书
#
# 产出:
#   ca.crt / ca.key               自建 CA
#   manager.crt / manager.key     gRPC 服务端证书（EKU=serverAuth, SAN=manager）
#   node.crt / node.key           gRPC 客户端证书（EKU=clientAuth）
#   server.crt / server.key       node 对外 8443 的证书（仅指定 -d 时生成）
#
# 生成后在 configs/manager.yaml 与 configs/node.yaml 里把 grpc.* 指向这些文件
# （Docker 部署时容器内路径是 /app/certs/...）。
set -euo pipefail

OUTPUT_DIR="certs"
DOMAIN=""
FORCE=0
DAYS=3650

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
log_info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

usage() {
    cat <<EOF
用法: $0 [选项]

选项:
  -o, --output DIR     证书输出目录（默认 certs）
  -d, --domain DOMAIN  同时生成 node 对外 8443 用的 server.crt（填你的域名）
  -f, --force          已存在时直接覆盖（默认会跳过并提示）
  -h, --help           显示本帮助
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        -o|--output) OUTPUT_DIR="$2"; shift 2 ;;
        -d|--domain) DOMAIN="$2"; shift 2 ;;
        -f|--force)  FORCE=1; shift ;;
        -h|--help)   usage; exit 0 ;;
        *) log_error "未知选项: $1"; usage; exit 1 ;;
    esac
done

command -v openssl >/dev/null 2>&1 || { log_error "未找到 openssl"; exit 1; }

OPENSSL_VER="$(openssl version 2>/dev/null | head -1)"
log_info "openssl: $OPENSSL_VER"

mkdir -p "$OUTPUT_DIR"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# 已存在则跳过，避免把正在用的证书悄悄换掉
existing=()
for f in ca.crt ca.key manager.crt manager.key node.crt node.key; do
    [[ -f "$OUTPUT_DIR/$f" ]] && existing+=("$f")
done
if [[ -n "$DOMAIN" ]]; then
    for f in server.crt server.key; do
        [[ -f "$OUTPUT_DIR/$f" ]] && existing+=("$f")
    done
fi
if [[ ${#existing[@]} -gt 0 && $FORCE -eq 0 ]]; then
    log_error "$OUTPUT_DIR 下已存在: ${existing[*]}"
    log_error "加 --force 覆盖，或先备份。"
    exit 1
fi

# ────────────────────────────────────────────────────────────
# 全部用 openssl config 文件方式生成，不依赖 -addext（1.1.1+ 才有）
# 也不依赖 -extfile on req（部分版本不支持）
# ────────────────────────────────────────────────────────────

# 生成自签 CA
gen_ca() {
    cat > "$TMP/ca.cnf" <<EOF
[req]
distinguished_name = dn
prompt = no
x509_extensions = v3_ca

[dn]
CN = AlduxProxy-mTLS-CA

[v3_ca]
basicConstraints = critical,CA:TRUE
keyUsage = critical,keyCertSign,cRLSign
EOF

    openssl req -x509 -newkey rsa:2048 -nodes \
        -keyout "$OUTPUT_DIR/ca.key" \
        -out "$OUTPUT_DIR/ca.crt" \
        -days "$DAYS" -sha256 \
        -config "$TMP/ca.cnf" 2>&1
}

# 签发末端证书
#   sign_leaf <名字> <CN> <EKU> <SAN(可为空)>
sign_leaf() {
    local name="$1" cn="$2" eku="$3" san="$4"

    # 1) 生成 CSR + 私钥
    cat > "$TMP/${name}-csr.cnf" <<EOF
[req]
distinguished_name = dn
prompt = no

[dn]
CN = ${cn}
EOF

    openssl req -new -newkey rsa:2048 -nodes \
        -keyout "$OUTPUT_DIR/${name}.key" \
        -out "$TMP/${name}.csr" \
        -config "$TMP/${name}-csr.cnf" 2>&1

    # 2) 用 CA 签发证书
    local san_line=""
    [[ -n "$san" ]] && san_line="subjectAltName = ${san}"

    cat > "$TMP/${name}.ext" <<EOF
[v3]
${san_line}
extendedKeyUsage = ${eku}
EOF

    openssl x509 -req -in "$TMP/${name}.csr" \
        -CA "$OUTPUT_DIR/ca.crt" -CAkey "$OUTPUT_DIR/ca.key" -CAcreateserial \
        -out "$OUTPUT_DIR/${name}.crt" \
        -days "$DAYS" -sha256 \
        -extfile "$TMP/${name}.ext" -extensions v3 2>&1
}

log_info "输出目录: $OUTPUT_DIR"

# 1) CA
gen_ca || { log_error "CA 生成失败"; exit 1; }
log_info "已生成 CA: ca.crt / ca.key"

# 2) gRPC 服务端证书（manager 用）—— 必须 serverAuth
sign_leaf manager "manager" "serverAuth" "DNS:manager" || { log_error "manager.crt 生成失败"; exit 1; }
log_info "已生成 manager.crt / manager.key（serverAuth）"

# 3) gRPC 客户端证书（node 用）—— 必须 clientAuth，否则会被 manager 拒绝
sign_leaf node "node-001" "clientAuth" "" || { log_error "node.crt 生成失败"; exit 1; }
log_info "已生成 node.crt / node.key（clientAuth）"

# 4) node 对外 8443 的证书（可选）
if [[ -n "$DOMAIN" ]]; then
    sign_leaf server "$DOMAIN" "serverAuth" "DNS:${DOMAIN},DNS:*.${DOMAIN}" || { log_error "server.crt 生成失败"; exit 1; }
    log_info "已生成 server.crt / server.key（8443, SAN=${DOMAIN}）"
fi

chmod 600 "$OUTPUT_DIR"/*.key
chmod 644 "$OUTPUT_DIR"/*.crt
rm -f "$OUTPUT_DIR"/*.srl

# 自检：两张末端证书都必须能被 CA 验证
log_info "校验证书链..."
for c in manager.crt node.crt; do
    if openssl verify -CAfile "$OUTPUT_DIR/ca.crt" "$OUTPUT_DIR/$c" >/dev/null 2>&1; then
        log_info "  OK  $c 由 ca.crt 签发"
    else
        log_error "  失败 $c 无法通过 ca.crt 验证"; exit 1
    fi
done

echo ""
log_info "完成。接下来把 grpc.* 指到这些文件："
echo ""
echo "  configs/manager.yaml:"
echo "    grpc:"
echo "      cert_file: \"${OUTPUT_DIR}/manager.crt\""
echo "      key_file:  \"${OUTPUT_DIR}/manager.key\""
echo "      ca_file:   \"${OUTPUT_DIR}/ca.crt\""
echo ""
echo "  configs/node.yaml:"
echo "    grpc:"
echo "      cert_file: \"${OUTPUT_DIR}/node.crt\""
echo "      key_file:  \"${OUTPUT_DIR}/node.key\""
echo "      ca_file:   \"${OUTPUT_DIR}/ca.crt\""
echo "      skip_verify: false"
echo ""
log_warn "Docker 部署时容器内路径是 /app/certs/...（由 ./certs:/app/certs 挂载而来）。"
log_warn "*.key 已被 .gitignore 忽略，git 不会提醒你它是否存在 —— 部署前请确认已上传。"
