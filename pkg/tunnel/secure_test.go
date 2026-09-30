package tunnel

import (
	"bytes"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aldux-proxy/pkg/kex"
	"github.com/gorilla/websocket"
)

// newWebSocketPair 建立一对真实的 WebSocket 连接（服务端 / 客户端各一端），
// 用于端到端验证 SecureTunnel 的握手与加解密。
func newWebSocketPair(t *testing.T) (server, client *WebSocketConn) {
	t.Helper()

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	serverCh := make(chan *WebSocketConn, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		serverCh <- NewWebSocketConn(raw)
	}))

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	rawClient, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		srv.Close()
		t.Fatalf("客户端 WebSocket 拨号失败: %v", err)
	}

	select {
	case server = <-serverCh:
	case <-time.After(3 * time.Second):
		srv.Close()
		t.Fatal("等待服务端 WebSocket 连接超时")
	}
	client = NewWebSocketConn(rawClient)

	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		srv.Close()
	})
	return server, client
}

// handshakePair 在给定连接对上并发完成双向握手。
func handshakePair(t *testing.T, server, client *WebSocketConn, timeout time.Duration) (serverST, clientST *SecureTunnel) {
	t.Helper()

	longKey, err := kex.GenerateEd25519Keypair(rand.Reader)
	if err != nil {
		t.Fatalf("生成服务端长钥失败: %v", err)
	}

	type result struct {
		st  *SecureTunnel
		err error
	}
	serverCh := make(chan result, 1)
	go func() {
		st, err := newSecureTunnel(server, longKey, true, timeout)
		serverCh <- result{st, err}
	}()

	clientST, err = newSecureTunnel(client, nil, false, timeout)
	if err != nil {
		t.Fatalf("客户端握手失败: %v", err)
	}

	res := <-serverCh
	if res.err != nil {
		t.Fatalf("服务端握手失败: %v", res.err)
	}
	return res.st, clientST
}

// readExactly 精确读取 n 字节，超时即失败。
func readExactly(t *testing.T, r io.Reader, n int) []byte {
	t.Helper()

	buf := make([]byte, n)
	done := make(chan error, 1)
	go func() {
		_, err := io.ReadFull(r, buf)
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("读取 %d 字节失败: %v", n, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("读取 %d 字节超时", n)
	}
	return buf
}

func TestSecureTunnelHandshakeAndRoundTrip(t *testing.T) {
	serverConn, clientConn := newWebSocketPair(t)
	serverST, clientST := handshakePair(t, serverConn, clientConn, 5*time.Second)

	// 客户端 → 服务端
	upload := []byte("hello aldus proxy")
	if _, err := clientST.Write(upload); err != nil {
		t.Fatalf("客户端写入失败: %v", err)
	}
	if got := readExactly(t, serverST, len(upload)); !bytes.Equal(got, upload) {
		t.Errorf("服务端收到 %q, want %q", got, upload)
	}

	// 服务端 → 客户端：验证双向密钥没有装反。
	download := []byte("hello back")
	if _, err := serverST.Write(download); err != nil {
		t.Fatalf("服务端写入失败: %v", err)
	}
	if got := readExactly(t, clientST, len(download)); !bytes.Equal(got, download) {
		t.Errorf("客户端收到 %q, want %q", got, download)
	}
}

func TestSecureTunnelReadSpansMultipleBuffers(t *testing.T) {
	serverConn, clientConn := newWebSocketPair(t)
	serverST, clientST := handshakePair(t, serverConn, clientConn, 5*time.Second)

	// 单帧远大于调用方缓冲区，强制走 readBuf 残留分支。
	payload := bytes.Repeat([]byte("0123456789abcdef"), 512) // 8192 字节
	if _, err := clientST.Write(payload); err != nil {
		t.Fatalf("写入失败: %v", err)
	}

	chunk := make([]byte, 7) // 故意用非整除的小块读取
	got := make([]byte, 0, len(payload))
	for len(got) < len(payload) {
		n, err := serverST.Read(chunk)
		if err != nil {
			t.Fatalf("第 %d 次 Read 失败: %v", len(got), err)
		}
		if n == 0 {
			t.Fatalf("第 %d 次 Read 返回 0 字节且无错误", len(got))
		}
		got = append(got, chunk[:n]...)
	}

	if !bytes.Equal(got, payload) {
		t.Errorf("跨缓冲区读取结果不一致: got %d 字节, want %d 字节", len(got), len(payload))
	}
}

func TestSecureTunnelReadWithEmptyBuffer(t *testing.T) {
	serverConn, clientConn := newWebSocketPair(t)
	serverST, _ := handshakePair(t, serverConn, clientConn, 5*time.Second)

	// 空缓冲区必须直接返回 (0, nil)，且不得消费任何帧。
	n, err := serverST.Read(nil)
	if n != 0 || err != nil {
		t.Errorf("Read(nil) = (%d, %v), want (0, nil)", n, err)
	}
}

func TestSecureTunnelRejectsTamperedFrame(t *testing.T) {
	serverConn, clientConn := newWebSocketPair(t)
	serverST, _ := handshakePair(t, serverConn, clientConn, 5*time.Second)

	// 用底层连接伪造一个“长度合法但密文被篡改”的帧。
	forged := bytes.Repeat([]byte{0x00}, 40)
	if err := (&SecureTunnel{conn: clientConn}).writeFrame(forged); err != nil {
		t.Fatalf("写入伪造帧失败: %v", err)
	}

	if _, err := serverST.Read(make([]byte, 64)); err == nil {
		t.Fatal("篡改的密文应当导致解密失败")
	}
}

func TestSecureTunnelHandshakeTimesOut(t *testing.T) {
	// 服务端刻意不参与握手。
	_, clientConn := newWebSocketPair(t)

	start := time.Now()
	_, err := newSecureTunnel(clientConn, nil, false, 200*time.Millisecond)
	if err == nil {
		t.Fatal("对端无响应时握手应当失败")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("握手超时未生效，实际耗时 %v", elapsed)
	}
	if !strings.Contains(err.Error(), "client handshake failed") {
		t.Errorf("错误信息应标明握手阶段: %v", err)
	}
}

func TestFrameWriteReadRoundTrip(t *testing.T) {
	serverConn, clientConn := newWebSocketPair(t)

	writer := &SecureTunnel{conn: clientConn}
	reader := &SecureTunnel{conn: serverConn}

	payloads := [][]byte{
		{},
		[]byte("a"),
		bytes.Repeat([]byte{0xAB}, 1000),
		bytes.Repeat([]byte{0xCD}, MaxFrameSize),
	}
	for _, want := range payloads {
		if err := writer.writeFrame(want); err != nil {
			t.Fatalf("writeFrame(%d 字节): %v", len(want), err)
		}
		got, err := reader.readFrame()
		if err != nil {
			t.Fatalf("readFrame(%d 字节): %v", len(want), err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("分帧往返不一致: 写入 %d 字节, 读回 %d 字节", len(want), len(got))
		}
	}

	if err := writer.writeFrame(make([]byte, MaxFrameSize+1)); err == nil {
		t.Error("超过 MaxFrameSize 的帧应当被拒绝")
	}
}

func TestSecureTunnelForwardsNetConnMethods(t *testing.T) {
	_, clientConn := newWebSocketPair(t)

	st := &SecureTunnel{conn: clientConn}

	if st.LocalAddr() == nil {
		t.Error("LocalAddr 不应为 nil")
	}
	if st.RemoteAddr() == nil {
		t.Error("RemoteAddr 不应为 nil")
	}
	if err := st.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Errorf("SetDeadline: %v", err)
	}
	if err := st.SetReadDeadline(time.Time{}); err != nil {
		t.Errorf("SetReadDeadline: %v", err)
	}
	if err := st.SetWriteDeadline(time.Time{}); err != nil {
		t.Errorf("SetWriteDeadline: %v", err)
	}
}

func TestReadPeerPublicKeyRejectsShortFrame(t *testing.T) {
	serverConn, clientConn := newWebSocketPair(t)

	// 一帧只有 8 字节，不足以容纳 32 字节公钥。
	if err := (&SecureTunnel{conn: clientConn}).writeFrame([]byte("12345678")); err != nil {
		t.Fatalf("写入短帧失败: %v", err)
	}

	_, err := (&SecureTunnel{conn: serverConn}).readPeerPublicKey("response")
	if err == nil {
		t.Fatal("公钥长度不足时应当报错")
	}
	if !strings.Contains(err.Error(), "invalid response length") {
		t.Errorf("错误信息应包含原始语义: %v", err)
	}
}
