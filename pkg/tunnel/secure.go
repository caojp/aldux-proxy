package tunnel

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
	"time"

	"aldux-proxy/pkg/crypto"
	"aldux-proxy/pkg/kex"
)

const (
	HandshakeTimeout = 30 * time.Second
	FrameHeaderSize  = 2
	MaxFrameSize     = 65535
)

type SecureTunnel struct {
	conn          *WebSocketConn
	readAEAD      crypto.AEAD
	writeAEAD     crypto.AEAD
	closed        bool
	serverLongKey *kex.Ed25519Keypair
	mu            sync.Mutex
	readBuf       []byte // 保存未读取的解密数据
}

func NewSecureTunnel(conn *WebSocketConn, serverLongKey *kex.Ed25519Keypair, isServer bool) (*SecureTunnel, error) {
	st := &SecureTunnel{
		conn:          conn,
		serverLongKey: serverLongKey,
	}

	if isServer {
		if err := st.doServerHandshake(); err != nil {
			return nil, fmt.Errorf("server handshake failed: %w", err)
		}
	} else {
		if err := st.doClientHandshake(); err != nil {
			return nil, fmt.Errorf("client handshake failed: %w", err)
		}
	}

	return st, nil
}

func (st *SecureTunnel) doServerHandshake() error {
	ephemeral, err := kex.GenerateX25519Keypair()
	if err != nil {
		return err
	}

	hello := bytes.NewBuffer(nil)
	hello.Write(ephemeral.PublicKey.Bytes())
	
	if st.serverLongKey != nil {
		signature := st.serverLongKey.Sign(ephemeral.PublicKey.Bytes())
		hello.Write(signature)
	}

	if err := st.writeFrameRaw(hello.Bytes()); err != nil {
		return err
	}

	resp, err := st.readFrame()
	if err != nil {
		return err
	}

	if len(resp) < 32 {
		return fmt.Errorf("invalid response length")
	}

	clientPubKey := resp[:32]
	sharedSecret, err := ephemeral.ComputeSharedSecret(clientPubKey)
	if err != nil {
		return err
	}

	c2sKey, s2cKey, _, err := crypto.DeriveKeys(sharedSecret, []byte("aldux-proxy-kdf-salt"))
	if err != nil {
		return err
	}

	c, err := crypto.GetCipher("aes-256-gcm")
	if err != nil {
		return err
	}
	st.readAEAD, err = c.New(c2sKey)
	if err != nil {
		return err
	}
	st.writeAEAD, err = c.New(s2cKey)
	if err != nil {
		return err
	}

	return nil
}

func (st *SecureTunnel) doClientHandshake() error {
	serverHello, err := st.readFrame()
	if err != nil {
		return err
	}

	if len(serverHello) < 32 {
		return fmt.Errorf("invalid server hello length")
	}

	serverEphemeralPubKey := serverHello[:32]

	clientEphemeral, err := kex.GenerateX25519Keypair()
	if err != nil {
		return err
	}

	sharedSecret, err := clientEphemeral.ComputeSharedSecret(serverEphemeralPubKey)
	if err != nil {
		return err
	}

	c2sKey, s2cKey, _, err := crypto.DeriveKeys(sharedSecret, []byte("aldux-proxy-kdf-salt"))
	if err != nil {
		return err
	}

	c, err := crypto.GetCipher("aes-256-gcm")
	if err != nil {
		return err
	}
	st.writeAEAD, err = c.New(c2sKey)
	if err != nil {
		return err
	}
	st.readAEAD, err = c.New(s2cKey)
	if err != nil {
		return err
	}

	if err := st.writeFrameRaw(clientEphemeral.PublicKey.Bytes()); err != nil {
		return err
	}

	return nil
}

func (st *SecureTunnel) readFrame() ([]byte, error) {
	header := make([]byte, 2)
	_, err := io.ReadFull(st.conn, header)
	if err != nil {
		return nil, err
	}

	length := binary.BigEndian.Uint16(header)
	if length > MaxFrameSize {
		return nil, fmt.Errorf("frame too large: %d", length)
	}

	data := make([]byte, length)
	_, err = io.ReadFull(st.conn, data)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (st *SecureTunnel) writeFrame(data []byte) error {
	if len(data) > MaxFrameSize {
		return fmt.Errorf("frame too large: %d", len(data))
	}

	frame := make([]byte, 2+len(data))
	binary.BigEndian.PutUint16(frame, uint16(len(data)))
	copy(frame[2:], data)

	return st.writeFrameWithPadding(frame)
}

func (st *SecureTunnel) writeFrameRaw(data []byte) error {
	if len(data) > MaxFrameSize {
		return fmt.Errorf("frame too large: %d", len(data))
	}

	// 合并 header 和 data 到一次 Write，避免分成两个 WebSocket 消息
	frame := make([]byte, 2+len(data))
	binary.BigEndian.PutUint16(frame[:2], uint16(len(data)))
	copy(frame[2:], data)

	_, err := st.conn.Write(frame)
	return err
}

func (st *SecureTunnel) writeFrameWithPadding(data []byte) error {
	if len(data) > MaxFrameSize {
		return fmt.Errorf("frame too large: %d", len(data))
	}

	frame := make([]byte, 2+len(data))
	binary.BigEndian.PutUint16(frame, uint16(len(data)))
	copy(frame[2:], data)

	_, err := st.conn.Write(frame)
	if err != nil {
		return err
	}
	return nil
}

func (st *SecureTunnel) Read(p []byte) (int, error) {
	st.mu.Lock()
	readAEAD := st.readAEAD
	st.mu.Unlock()

	// 优先返回之前未读完的解密数据
	if len(st.readBuf) > 0 {
		n := copy(p, st.readBuf)
		if n < len(st.readBuf) {
			st.readBuf = st.readBuf[n:]
		} else {
			st.readBuf = nil
		}
		return n, nil
	}

	packet, err := st.readFrame()
	if err != nil {
		return 0, err
	}

	if len(packet) == 0 {
		return 0, fmt.Errorf("empty packet received")
	}

	nonceSize := readAEAD.NonceSize()
	if len(packet) < nonceSize {
		return 0, fmt.Errorf("packet too small: expected at least %d bytes, got %d", nonceSize, len(packet))
	}

	nonce := packet[:nonceSize]
	ciphertext := packet[nonceSize:]

	plaintext, err := readAEAD.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return 0, fmt.Errorf("decryption failed: %w", err)
	}

	// 如果解密后的数据大于读取缓冲区，保存剩余数据供下次 Read 使用
	n := copy(p, plaintext)
	if n < len(plaintext) {
		st.readBuf = plaintext[n:]
	}
	return n, nil
}

func (st *SecureTunnel) Write(p []byte) (int, error) {
	st.mu.Lock()
	writeAEAD := st.writeAEAD
	st.mu.Unlock()

	nonce := make([]byte, writeAEAD.NonceSize())
	_, err := rand.Read(nonce)
	if err != nil {
		return 0, err
	}

	ciphertext := writeAEAD.Seal(nil, nonce, p, nil)
	packet := make([]byte, len(nonce)+len(ciphertext))
	copy(packet, nonce)
	copy(packet[len(nonce):], ciphertext)

	if err := st.writeFrameRaw(packet); err != nil {
		return 0, err
	}

	return len(p), nil
}

func (st *SecureTunnel) Close() error {
	return st.conn.Close()
}
