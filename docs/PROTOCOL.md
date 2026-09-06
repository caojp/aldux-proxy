# 协议设计文档

**版本**: 1.0.0
**更新日期**: 2026-05-22

---

## 1. 协议分层

```
┌─────────────────────────────────────────────────────────────┐
│                      应用层 (Application)                     │
│              SOCKS5 / HTTP Proxy / UDP Relay               │
├─────────────────────────────────────────────────────────────┤
│                    多路复用层 (Multiplexing)                  │
│                        smux v1.5.57                        │
├─────────────────────────────────────────────────────────────┤
│                      加密层 (Encryption)                    │
│           AES-256-GCM / ChaCha20-Poly1305                  │
│                    HKDF 密钥派生                             │
├─────────────────────────────────────────────────────────────┤
│                    伪装层 (Obfuscation)                     │
│        随机填充 │ 心跳 │ 伪装JSON │ 空闲帧                  │
├─────────────────────────────────────────────────────────────┤
│                   WebSocket 层 (WebSocket)                  │
│              gorilla/websocket v1.5.1                       │
├─────────────────────────────────────────────────────────────┤
│                     TLS 层 (TLS 1.3)                       │
│                  X25519 ECDHE, RSA-2048                     │
├─────────────────────────────────────────────────────────────┤
│                     TCP 层 (TCP)                            │
└─────────────────────────────────────────────────────────────┘
```

---

## 2. 握手协议

### 2.1 完整握手流程

```
Client                                                          Server
  │                                                               │
  │  ┌─────────────────────────────────────────────────────────┐  │
  │  │  阶段1: TLS 握手 (TLS 1.3 with X25519)                 │  │
  │  └─────────────────────────────────────────────────────────┘  │
  │  │                                                               │
  │  │─── TCP SYN ──────────────────────────────────────────────▶│   │
  │  │◀── TCP SYN-ACK ─────────────────────────────────────────│   │
  │  │─── TCP ACK ─────────────────────────────────────────────▶│   │
  │  │                                                               │
  │  │─── TLS ClientHello ─────────────────────────────────────▶│   │
  │  │     • supported_versions = TLS 1.3                       │   │
  │  │     • cipher_suites                                     │   │
  │  │     • X25519 public key                                 │   │
  │  │     • alpn = "http/1.1"                                │   │
  │  │                                                               │
  │  │◀── TLS ServerHello ─────────────────────────────────────│   │
  │  │     • selected_version = TLS 1.3                        │   │
  │  │     • X25519 public key                                 │   │
  │  │     • selected_cipher_suite                            │   │
  │  │                                                               │
  │  │  ┌─────────────────────────────────────────────────────────┐│   │
  │  │  │  阶段2: WebSocket 升级                                  │  │
  │  │  └─────────────────────────────────────────────────────────┘│   │
  │  │                                                               │
  │  │─── HTTP GET /ws HTTP/1.1 ────────────────────────────────▶│   │
  │  │     Host: server.com                                      │   │
  │  │     Upgrade: websocket                                     │   │
  │  │     Connection: Upgrade                                    │   │
  │  │     Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==         │   │
  │  │     Sec-WebSocket-Version: 13                             │   │
  │  │                                                               │
  │  │◀── HTTP 101 Switching Protocols ─────────────────────────│   │
  │  │     Upgrade: websocket                                     │   │
  │  │     Connection: Upgrade                                    │   │
  │  │     Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo= │   │
  │  │                                                               │
  │  │  ┌─────────────────────────────────────────────────────────┐│   │
  │  │  │  阶段3: 密钥交换 (Noise Protocol style)                  │  │   │
  │  │  └─────────────────────────────────────────────────────────┘│   │
  │  │                                                               │
  │  │─── KeyExchange{                                          │   │
  │  │       ephemeral_pubkey: x25519_public,                     │   │
  │  │       username: "user1",                                   │   │
  │  │       timestamp: 1700000000                                │   │
  │  │     } ───────────────────────────────────────────────────▶│   │
  │  │                                                               │
  │  │◀── KeyResponse{                                           │   │
  │  │       status: 0,  // success                              │   │
  │  │       server_pubkey: x25519_public,                       │   │
  │  │       session_id: "uuid"                                   │   │
  │  │     } ───────────────────────────────────────────────────│   │
  │  │                                                               │
  │  │  ┌─────────────────────────────────────────────────────────┐│   │
  │  │  │  阶段4: 会话建立 (smux)                                  │  │
  │  │  └─────────────────────────────────────────────────────────┘│   │
  │  │                                                               │
  │  │─── smux SYN ────────────────────────────────────────────▶│   │
  │  │◀── smux SYN-ACK ────────────────────────────────────────│   │
  │  │─── smux ACK ────────────────────────────────────────────▶│   │
  │  │                                                               │
  │  │════════════ 代理会话开始 ════════════════════════════════════│   │
```

### 2.2 TLS 1.3 握手详情

```
TLS 1.3 Full Handshake

Client                                             Server
   │                                                  │
   │  ClientHello                                     │
   │  (1) supported_versions = {TLS 1.3}              │
   │  (2) supported_groups = {X25519, secp256r1}     │
   │  (3) key_share = {                               │
   │        (X25519): client_ephemeral_pubkey        │
   │      }                                          │
   │  (4) signature_algorithms = {                    │
   │        RSA-PSS+SHA256, ECDSA+SHA256              │
   │      }                                          │
   │  (5) supported_alpn = {"h2", "http/1.1"}        │
   │─────────────────────────────────────────────────▶│
   │                                                  │
   │                           ServerHello            │
   │                          (1) version = TLS 1.3   │
   │                          (2) selected_group = X25519
   │                          (3) key_share = {       │
   │                               (X25519): server_ephemeral_pubkey
   │                             }                   │
   │                          (4) selected_cipher_suite = TLS_AES_256_GCM_SHA384
   │──────────────────────────────────────────────────│
   │                                                  │
   │               {EncryptedExtensions}             │
   │               {server_certificate}              │
   │               {certificate_verify}               │
   │               {finished}                        │
   │─────────────────────────────────────────────────▶│
   │                                                  │
   │  {finished}                                     │
   │──────────────────────────────────────────────────│
   │                                                  │
   │  =============== Handshake Complete ==============│
```

---

## 3. 密钥交换协议

### 3.1 X25519 ECDHE 密钥交换

```go
// 客户端生成
clientPrivateKey := X25519KeyGen()      // 32 bytes
clientPublicKey := X25519Public(clientPrivateKey)

// 服务端生成
serverPrivateKey := X25519KeyGen()      // 32 bytes
serverPublicKey := X25519Public(serverPrivateKey)

// 共享密钥计算
clientShared := X25519(clientPrivateKey, serverPublicKey)  // 32 bytes
serverShared := X25519(serverPrivateKey, clientPublicKey)  // 32 bytes

// 两者相等: clientShared == serverShared
```

### 3.2 密钥派生 (HKDF)

```go
// 输入
salt := random(32)                      // 32 bytes 随机盐
ikm := sharedSecret                      // X25519 输出 (32 bytes)
info := "aldux-proxy-v1"               // 协议标识

// HKDF-Extract
prk := HMAC-SHA256(salt, ikm)          // 32 bytes

// HKDF-Expand
okm := HKDF-SHA256(prk, info, 64)     // 64 bytes 输出

// 派生密钥
writeKey := okm[0:32]                  // AES-256-GCM 写密钥
readKey := okm[32:64]                  // AES-256-GCM 读密钥
```

### 3.3 认证帧格式

```
┌────────┬────────────────┬────────────────┬──────────┐
│  Type  │  Username Len  │    Username    │ Password │
│ (1B)   │     (2B)      │    (var)      │  (var)  │
└────────┴────────────────┴────────────────┴──────────┘
         │                │               │
         └────────────────┴───────────────┘
                    变长字段

┌────────┬────────────────┬────────────────┬──────────────┐
│  Type  │  Username Len  │    Username    │ Password Len │
│ (1B)   │     (2B)      │    (var)      │    (2B)    │
└────────┴────────────────┴────────────────┴──────────────┘
                                         │
         ┌────────────────────────────────┘
         │
         ▼
┌────────────────┬──────────────────┐
│    Password    │    Timestamp     │
│    (var)      │      (8B)       │
└────────────────┴──────────────────┘

Type:
  0x01 - Login
  0x02 - Response
  0x03 - Logout
```

---

## 4. 帧结构

### 4.1 smux 帧格式

```
┌────────────────────────────────────────────────────────────────┐
│                        smux Frame                               │
├──────────┬──────────┬─────────────┬───────────────────────────┤
│  Ver (1) │  Cmd (1) │  Length (2) │       Data (var)         │
└──────────┴──────────┴─────────────┴───────────────────────────┘

Ver: 0x01 (smux version 1)
Cmd:
  0x00 - SYN (new stream)
  0x01 - ACK (acknowledgment)
  0x02 - FIN (close stream)
  0x03 - DATA (data transfer)
```

### 4.2 加密帧格式

```
┌────────────────────────────────────────────────────────────────┐
│                     Encrypted Frame                             │
├──────────────┬───────────────────────────┬────────────────────┤
│   Nonce (12) │      Ciphertext (var)     │   Tag (16 bytes)   │
└──────────────┴───────────────────────────┴────────────────────┘

Nonce: 12 bytes, always unique per frame
Tag: GCM authentication tag
```

### 4.3 WebSocket 帧格式

```
┌────────────────────────────────────────────────────────────────┐
│                   WebSocket Frame (RFC 6455)                   │
├─────────────┬─────────┬─────────────┬─────────────────────────┤
│ FIN (1bit) │ RSV (3) │ Opcode (4) │ Mask (1bit) │ Len (7)  │
├─────────────┴─────────┴─────────────┴─────────────────────────┤
│                    Extended Length (if Len > 125)              │
├───────────────────────────────────────────────────────────────┤
│                    Masking Key (if Mask=1)                    │
├───────────────────────────────────────────────────────────────┤
│                         Payload                                │
└───────────────────────────────────────────────────────────────┘

Opcodes:
  0x00 - Continuation
  0x01 - Text
  0x02 - Binary
  0x08 - Close
  0x09 - Ping
  0x0A - Pong
```

---

## 5. SOCKS5 协议

### 5.1 SOCKS5 握手

```
┌────────────────────────────────────────────────────────────────┐
│                      SOCKS5 Handshake                          │
├──────────┬─────────────────┬───────────────────────────────────┤
│  Ver (1) │  NMethods (1)   │        Methods (NMethods)        │
│   0x05   │                 │                                   │
└──────────┴─────────────────┴───────────────────────────────────┘

Methods:
  0x00 - No authentication
  0x01 - GSSAPI
  0x02 - Username/Password
  0xFF - No acceptable methods
```

### 5.2 SOCKS5 请求

```
┌────────┬────────┬─────────────┬──────────────────────────────┐
│  Ver   │  Cmd   │   RSV (1)   │        ATYP (1)             │
│ (0x05) │        │             │                              │
├────────┼────────┼─────────────┼──────────────────────────────┤
│                    DST.ADDR (var)                            │
├───────────────────────────────────────────────────────────────┤
│                    DST.PORT (2 bytes)                        │
└──────────────────────────────────────────────────────────────┘

ATYP (Address Type):
  0x01 - IPv4
  0x03 - Domain name
  0x04 - IPv6
```

### 5.3 UDP Associate

```
┌────────┬────────┬─────────────┬───────────────────────────────┐
│  Ver   │  Cmd   │   RSV (1)   │        ATYP                   │
│ (0x05) │  0x03  │             │                               │
├────────┼────────┼─────────────┼───────────────────────────────┤
│                 DST.ADDR (var)                               │
├──────────────────────────────────────────────────────────────┤
│                    DST.PORT (2 bytes)                        │
├──────────────────────────────────────────────────────────────┤
│                    FRAG (1 byte)                            │
├──────────────────────────────────────────────────────────────┤
│                    UDP Data                                 │
└──────────────────────────────────────────────────────────────┘
```

---

## 6. HTTP 代理协议

### 6.1 HTTP CONNECT

```
Client                                                          Server
  │                                                               │
  │─── CONNECT google.com:443 HTTP/1.1 ────────────────────────▶│
  │     Host: google.com:443                                     │
  │                                                               │
  │◀── HTTP/1.1 200 Connection Established ─────────────────────│
  │                                                               │
  │════════════ TLS 隧道建立，后续传输加密 ════════════════════════│
```

### 6.2 HTTP 代理请求

```
GET http://example.com/index.html HTTP/1.1
Host: example.com
User-Agent: Mozilla/5.0
Proxy-Connection: Keep-Alive

HTTP/1.1 200 OK
Content-Type: text/html
Content-Length: 1256

<html>...
```

---

## 7. 协议伪装

### 7.1 伪装消息格式

```json
// 股票行情
{
  "type": "stock_ticker",
  "data": {
    "symbol": "AAPL",
    "price": 178.50,
    "change": 2.15,
    "change_percent": 1.22,
    "volume": 45678900,
    "timestamp": 1700000000
  }
}

// 聊天消息
{
  "type": "chat_message",
  "data": {
    "from": "user_001",
    "to": "user_002",
    "content": "Hello!",
    "timestamp": 1700000000
  }
}

// 通知
{
  "type": "notification",
  "data": {
    "title": "New Message",
    "body": "You have a new message",
    "icon": "message",
    "timestamp": 1700000000
  }
}

// 天气
{
  "type": "weather_update",
  "data": {
    "city": "Beijing",
    "temperature": 22,
    "condition": "Sunny",
    "humidity": 45,
    "timestamp": 1700000000
  }
}
```

### 7.2 空闲帧格式

```
Base64(Random(32 bytes)) + "\n"

示例: "Vks5RnI0eXdRdkZYZGZ4b1NHOXdhSE5vWVhwcGJESjFhWGhYZHJQbA==\n"
```

---

## 8. 错误码

### 8.1 SOCKS5 错误码

| 值 | 名称 | 说明 |
|----|------|------|
| 0x00 | Succeeded | 成功 |
| 0x01 | GeneralFailure | 一般失败 |
| 0x02 | RuleSetFailure | 规则集不允许 |
| 0x03 | NetworkUnreachable | 网络不可达 |
| 0x04 | HostUnreachable | 主机不可达 |
| 0x05 | ConnectionRefused | 连接被拒绝 |
| 0x06 | TTLExpired | TTL 超期 |
| 0x07 | CommandNotSupported | 命令不支持 |
| 0x08 | AddressNotSupported | 地址类型不支持 |

### 8.2 认证错误码

| 值 | 名称 | 说明 |
|----|------|------|
| 0 | AuthSuccess | 认证成功 |
| 1 | AuthFailure | 认证失败 |
| 2 | AuthInvalidUsername | 用户名无效 |
| 3 | AuthInvalidPassword | 密码无效 |
| 4 | AuthUserDisabled | 用户已被禁用 |
| 5 | AuthTimeout | 认证超时 |

---

## 9. 端口定义

| 端口 | 协议 | 说明 |
|------|------|------|
| 443 | TCP | 默认服务端监听端口 |
| 4443 | TCP | 备用端口 |
| 9443 | TCP | 管理面板备用端口 |
| 1080 | TCP | 默认 SOCKS5 代理端口 |
| 8080 | TCP | 默认 HTTP 代理端口 |
| 9090 | TCP | 默认 Web 管理面板端口 |
| 80 | TCP | ACME HTTP-01 挑战端口 |
