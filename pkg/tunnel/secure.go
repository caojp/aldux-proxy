package tunnel

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"aldux-proxy/pkg/crypto"
	"aldux-proxy/pkg/kex"
)

const (
	HandshakeTimeout = 30 * time.Second
	FrameHeaderSize  = 2
	MaxFrameSize     = 65535

	// publicKeySize 是 X25519 公钥长度。握手帧中公钥恒占据前 32 字节，
	// 其后的字节（如 Ed25519 签名）由上层协议自行解释。
	publicKeySize = 32

	// 握手阶段的密钥派生参数。此前这两个字面量在服务端/客户端握手函数里各内联一份。
	handshakeKDFSalt = "aldux-proxy-kdf-salt"
	defaultCipher    = "aes-256-gcm"
)

// SecureTunnel 在 WebSocketConn 之上提供 X25519 握手 + AEAD 加密的字节流。
//
// 分帧格式（握手帧与加密帧共用）：
//
//	[2 字节大端长度][payload]
type SecureTunnel struct {
	conn          *WebSocketConn
	serverLongKey *kex.Ed25519Keypair

	// aeadMu 保护 readAEAD / writeAEAD 的指针交换——密钥轮换会在传输过程中并发替换它们。
	aeadMu    sync.RWMutex
	readAEAD  crypto.AEAD
	writeAEAD crypto.AEAD

	// readMu 串行化 Read。readBuf 保存“已解密但尚未交付”的残留数据，
	// 它必须和 readFrame 处于同一临界区，否则并发 Read 会互相踩踏缓冲区。
	readMu  sync.Mutex
	readBuf []byte
}

// 编译期断言：SecureTunnel 必须可直接作为 net.Conn 交给 proxy.Relay 之类的调用方。
var _ net.Conn = (*SecureTunnel)(nil)

func NewSecureTunnel(conn *WebSocketConn, serverLongKey *kex.Ed25519Keypair, isServer bool) (*SecureTunnel, error) {
	return newSecureTunnel(conn, serverLongKey, isServer, HandshakeTimeout)
}

// newSecureTunnel 是 NewSecureTunnel 的实现体，额外暴露握手超时以便测试收敛耗时。
func newSecureTunnel(conn *WebSocketConn, serverLongKey *kex.Ed25519Keypair, isServer bool, timeout time.Duration) (*SecureTunnel, error) {
	st := &SecureTunnel{
		conn:          conn,
		serverLongKey: serverLongKey,
	}

	// 握手必须有超时：否则对端挂起会让构造方永久阻塞。
	// 握手结束后立即清除 deadline，避免影响后续的长连接数据传输。
	if timeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(timeout))
		defer func() { _ = conn.SetDeadline(time.Time{}) }()
	}

	if isServer {
		if err := st.doServerHandshake(); err != nil {
			return nil, fmt.Errorf("server handshake failed: %w", err)
		}
		return st, nil
	}

	if err := st.doClientHandshake(); err != nil {
		return nil, fmt.Errorf("client handshake failed: %w", err)
	}
	return st, nil
}

// doServerHandshake 发送 [临时公钥][长钥签名]，收到客户端临时公钥后派生会话密钥。
func (st *SecureTunnel) doServerHandshake() error {
	ephemeral, err := kex.GenerateX25519Keypair()
	if err != nil {
		return err
	}

	hello := append([]byte{}, ephemeral.PublicKey.Bytes()...)
	if st.serverLongKey != nil {
		hello = append(hello, st.serverLongKey.Sign(ephemeral.PublicKey.Bytes())...)
	}
	if err := st.writeFrame(hello); err != nil {
		return err
	}

	clientPubKey, err := st.readPeerPublicKey("response")
	if err != nil {
		return err
	}

	sharedSecret, err := ephemeral.ComputeSharedSecret(clientPubKey)
	if err != nil {
		return err
	}

	// 服务端视角：c2s 密钥用于读，s2c 密钥用于写。
	readAEAD, writeAEAD, err := deriveAEAD(sharedSecret, true)
	if err != nil {
		return err
	}
	st.setAEAD(readAEAD, writeAEAD)

	return nil
}

// doClientHandshake 读取服务端临时公钥，回送自己的临时公钥并派生会话密钥。
func (st *SecureTunnel) doClientHandshake() error {
	serverEphemeralPubKey, err := st.readPeerPublicKey("server hello")
	if err != nil {
		return err
	}

	clientEphemeral, err := kex.GenerateX25519Keypair()
	if err != nil {
		return err
	}

	sharedSecret, err := clientEphemeral.ComputeSharedSecret(serverEphemeralPubKey)
	if err != nil {
		return err
	}

	// 客户端视角：c2s 密钥用于写，s2c 密钥用于读。
	readAEAD, writeAEAD, err := deriveAEAD(sharedSecret, false)
	if err != nil {
		return err
	}
	st.setAEAD(readAEAD, writeAEAD)

	// 保持原有顺序：密钥派生成功后才回送客户端公钥。
	return st.writeFrame(clientEphemeral.PublicKey.Bytes())
}

// deriveAEAD 由共享密钥派生双向密钥并构建 AEAD。
//
// c2sIsRead 决定 c2s 密钥落在哪个方向：服务端为读、客户端为写。
// 此前这段“派生 → 取 cipher → 建两个 AEAD”的逻辑在两个握手函数里各写了一遍。
func deriveAEAD(sharedSecret []byte, c2sIsRead bool) (readAEAD, writeAEAD crypto.AEAD, err error) {
	c2sKey, s2cKey, _, err := crypto.DeriveKeys(sharedSecret, []byte(handshakeKDFSalt))
	if err != nil {
		return nil, nil, err
	}

	cipher, err := crypto.GetCipher(defaultCipher)
	if err != nil {
		return nil, nil, err
	}

	readKey, writeKey := s2cKey, c2sKey
	if c2sIsRead {
		readKey, writeKey = c2sKey, s2cKey
	}

	if readAEAD, err = cipher.New(readKey); err != nil {
		return nil, nil, err
	}
	if writeAEAD, err = cipher.New(writeKey); err != nil {
		return nil, nil, err
	}
	return readAEAD, writeAEAD, nil
}

// aeads 返回当前生效的读写 AEAD 快照。密钥轮换可能随时替换它们，
// 因此每帧都必须取一次快照，保证单帧使用同一把密钥。
func (st *SecureTunnel) aeads() (readAEAD, writeAEAD crypto.AEAD) {
	st.aeadMu.RLock()
	defer st.aeadMu.RUnlock()
	return st.readAEAD, st.writeAEAD
}

// setAEAD 原子替换读写 AEAD（密钥轮换入口）。
func (st *SecureTunnel) setAEAD(readAEAD, writeAEAD crypto.AEAD) {
	st.aeadMu.Lock()
	defer st.aeadMu.Unlock()
	st.readAEAD, st.writeAEAD = readAEAD, writeAEAD
}

// readPeerPublicKey 读取一帧并截取其中的对端 X25519 公钥。
func (st *SecureTunnel) readPeerPublicKey(what string) ([]byte, error) {
	frame, err := st.readFrame()
	if err != nil {
		return nil, err
	}
	if len(frame) < publicKeySize {
		return nil, fmt.Errorf("invalid %s length: %d < %d", what, len(frame), publicKeySize)
	}
	return frame[:publicKeySize], nil
}

// readFrame 读取一个完整分帧。长度字段是 uint16，天然不超过 MaxFrameSize，
// 此处保留上界判断以防 MaxFrameSize 日后被调小。
func (st *SecureTunnel) readFrame() ([]byte, error) {
	header := make([]byte, FrameHeaderSize)
	if _, err := io.ReadFull(st.conn, header); err != nil {
		return nil, err
	}

	length := binary.BigEndian.Uint16(header)
	if length > MaxFrameSize {
		return nil, fmt.Errorf("frame too large: %d", length)
	}

	data := make([]byte, length)
	if _, err := io.ReadFull(st.conn, data); err != nil {
		return nil, err
	}
	return data, nil
}

// writeFrame 把 payload 封装成 [2 字节大端长度][payload] 一次写出。
//
// 握手帧与加密帧共用同一套分帧格式，因此只需要这一个实现：
// 此前 writeFrame / writeFrameRaw / writeFrameWithPadding 是同一段代码的三份拷贝，
// 且 writeFrame 会把已经分帧的缓冲区再分一次帧（双重分帧），writeFrameWithPadding
// 则完全没有做填充。
func (st *SecureTunnel) writeFrame(payload []byte) error {
	if len(payload) > MaxFrameSize {
		return fmt.Errorf("frame too large: %d", len(payload))
	}

	// 合并 header 与 payload 到一次 Write，避免拆成两个 WebSocket 消息。
	frame := make([]byte, FrameHeaderSize+len(payload))
	binary.BigEndian.PutUint16(frame[:FrameHeaderSize], uint16(len(payload)))
	copy(frame[FrameHeaderSize:], payload)

	_, err := st.conn.Write(frame)
	return err
}

// drainReadBuf 把 readBuf 中已解密但尚未交付的数据拷贝给调用方。
func (st *SecureTunnel) drainReadBuf(p []byte) int {
	n := copy(p, st.readBuf)
	if n < len(st.readBuf) {
		st.readBuf = st.readBuf[n:]
	} else {
		st.readBuf = nil
	}
	return n
}

func (st *SecureTunnel) Read(p []byte) (int, error) {
	// Read 是流式消费端，必须串行：readBuf 的消费与下一次 readFrame 属于同一临界区。
	st.readMu.Lock()
	defer st.readMu.Unlock()

	if len(p) == 0 {
		return 0, nil
	}

	// 优先交付上一次解密后未读完的残留数据。
	if len(st.readBuf) > 0 {
		return st.drainReadBuf(p), nil
	}

	readAEAD, _ := st.aeads()

	packet, err := st.readFrame()
	if err != nil {
		return 0, err
	}
	if len(packet) == 0 {
		return 0, errors.New("empty packet received")
	}

	nonceSize := readAEAD.NonceSize()
	if len(packet) < nonceSize {
		return 0, fmt.Errorf("packet too small: expected at least %d bytes, got %d", nonceSize, len(packet))
	}

	plaintext, err := readAEAD.Open(nil, packet[:nonceSize], packet[nonceSize:], nil)
	if err != nil {
		return 0, fmt.Errorf("decryption failed: %w", err)
	}

	// 解密结果可能大于调用方缓冲区，余下部分留给下一次 Read。
	st.readBuf = plaintext
	return st.drainReadBuf(p), nil
}

func (st *SecureTunnel) Write(p []byte) (int, error) {
	_, writeAEAD := st.aeads()

	nonce := make([]byte, writeAEAD.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return 0, err
	}

	ciphertext := writeAEAD.Seal(nil, nonce, p, nil)

	// 线上格式为 nonce || ciphertext。
	packet := make([]byte, 0, len(nonce)+len(ciphertext))
	packet = append(packet, nonce...)
	packet = append(packet, ciphertext...)

	if err := st.writeFrame(packet); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (st *SecureTunnel) Close() error {
	return st.conn.Close()
}

// 以下方法把 net.Conn 的其余接口透传给底层连接。
// 补上之后 SecureTunnel 才真正满足 net.Conn，可以直接交给 proxy.Relay 等调用方；
// 此前它只有 Read/Write/Close，无法当作连接使用。
func (st *SecureTunnel) LocalAddr() net.Addr  { return st.conn.LocalAddr() }
func (st *SecureTunnel) RemoteAddr() net.Addr { return st.conn.RemoteAddr() }

func (st *SecureTunnel) SetDeadline(t time.Time) error { return st.conn.SetDeadline(t) }

func (st *SecureTunnel) SetReadDeadline(t time.Time) error { return st.conn.SetReadDeadline(t) }

func (st *SecureTunnel) SetWriteDeadline(t time.Time) error { return st.conn.SetWriteDeadline(t) }
