package proxy

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// bufferConn 是只关心写入内容的最小 net.Conn 实现。
type bufferConn struct {
	bytes.Buffer
	writeErr error
}

func (c *bufferConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *bufferConn) Close() error                     { return nil }
func (c *bufferConn) LocalAddr() net.Addr              { return nil }
func (c *bufferConn) RemoteAddr() net.Addr             { return nil }
func (c *bufferConn) SetDeadline(time.Time) error      { return nil }
func (c *bufferConn) SetReadDeadline(time.Time) error  { return nil }
func (c *bufferConn) SetWriteDeadline(time.Time) error { return nil }

func (c *bufferConn) Write(p []byte) (int, error) {
	if c.writeErr != nil {
		return 0, c.writeErr
	}
	return c.Buffer.Write(p)
}

func TestReplyFailure_WritesUnspecifiedBoundAddress(t *testing.T) {
	conn := &bufferConn{}

	ReplyFailure(conn, ConnectionRefused)

	want := []byte{Version, ConnectionRefused, 0x00, IPv4, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(conn.Bytes(), want) {
		t.Errorf("失败应答 = %v, want %v", conn.Bytes(), want)
	}
}

func TestReply_WritesBoundAddressAndPort(t *testing.T) {
	conn := &bufferConn{}

	if err := Reply(conn, Succeeded, "127.0.0.1", 8080); err != nil {
		t.Fatalf("Reply 返回错误: %v", err)
	}

	want := []byte{Version, Succeeded, 0x00, IPv4, 127, 0, 0, 1, 0x1F, 0x90}
	if !bytes.Equal(conn.Bytes(), want) {
		t.Errorf("成功应答 = %v, want %v", conn.Bytes(), want)
	}
}

// 非 IP 的绑定地址按域名编码。
func TestReply_EncodesNonIPBoundAddressAsDomain(t *testing.T) {
	conn := &bufferConn{}

	if err := Reply(conn, Succeeded, "localhost", 1080); err != nil {
		t.Fatalf("Reply 返回错误: %v", err)
	}

	want := []byte{Version, Succeeded, 0x00, DomainName, 9}
	want = append(want, []byte("localhost")...)
	want = append(want, 0x04, 0x38) // 1080

	if !bytes.Equal(conn.Bytes(), want) {
		t.Errorf("域名绑定应答 = %v, want %v", conn.Bytes(), want)
	}
}

func TestReply_PropagatesWriteError(t *testing.T) {
	errWrite := errors.New("write failed")
	conn := &bufferConn{writeErr: errWrite}

	if err := Reply(conn, Succeeded, UnspecifiedHost, 0); !errors.Is(err, errWrite) {
		t.Errorf("Reply 错误 = %v, want %v", err, errWrite)
	}
}

// ReplyFailure 忽略写入错误：连接已不可用时无处上报。
func TestReplyFailure_IgnoresWriteError(t *testing.T) {
	conn := &bufferConn{writeErr: errors.New("write failed")}

	ReplyFailure(conn, GeneralFailure)
}

// 应答报文必须能被 ReadResponse 解析回来，避免两侧编码漂移。
func TestReply_RoundTripsThroughReadResponse(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()

	go func() {
		if err := Reply(peer, Succeeded, "127.0.0.1", 8080); err != nil {
			t.Errorf("Reply 返回错误: %v", err)
		}
		peer.Close()
	}()

	resp, err := ReadResponse(client)
	if err != nil {
		t.Fatalf("ReadResponse 返回错误: %v", err)
	}
	if resp.Reply != Succeeded || resp.BndAddr != "127.0.0.1" || resp.BndPort != 8080 {
		t.Errorf("解析结果 = %+v", resp)
	}
}
