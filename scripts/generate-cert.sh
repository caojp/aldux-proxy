#!/bin/bash

CERT_DIR="certs"
mkdir -p $CERT_DIR

echo "生成自签名证书..."

openssl req -x509 -nodes -newkey ec:<(openssl ecparam -name prime256v1) \
    -keyout "$CERT_DIR/server.key" \
    -out "$CERT_DIR/server.crt" \
    -days 365 \
    -subj "/C=CN/ST=Beijing/L=Beijing/O=AlduxProxy/OU=Security/CN=localhost"

echo "证书已生成:"
echo "  私钥: $CERT_DIR/server.key"
echo "  证书: $CERT_DIR/server.crt"

echo "生成完成!"
