package mux

import (
	"io"
	"net"
	"sync"
	"time"

	"github.com/xtaci/smux"
)

type MuxSession struct {
	session   *smux.Session
	isServer  bool
	streams   map[uint32]*MuxStream
	streamMux sync.RWMutex
	nextID    uint32
	idMux     sync.Mutex
}

type MuxStream struct {
	stream *smux.Stream
	id     uint32
}

func DefaultConfig() *smux.Config {
	config := smux.DefaultConfig()
	config.KeepAliveInterval = 10 * time.Second
	config.KeepAliveTimeout = 30 * time.Second
	// 使用 smux 默认值，避免缓冲区过小导致流阻塞和连接超时
	// config.MaxFrameSize = 32768       // 32KB（smux 默认）
	// config.MaxReceiveBuffer = 4194304 // 4MB（smux 默认）
	return config
}

func NewClientSession(conn io.ReadWriteCloser) (*MuxSession, error) {
	config := DefaultConfig()
	session, err := smux.Client(conn, config)
	if err != nil {
		return nil, err
	}

	return &MuxSession{
		session:  session,
		isServer: false,
		streams:  make(map[uint32]*MuxStream),
		nextID:   1,
	}, nil
}

func NewServerSession(conn io.ReadWriteCloser) (*MuxSession, error) {
	config := DefaultConfig()
	session, err := smux.Server(conn, config)
	if err != nil {
		return nil, err
	}

	return &MuxSession{
		session:  session,
		isServer: true,
		streams:  make(map[uint32]*MuxStream),
		nextID:   1,
	}, nil
}

func (ms *MuxSession) OpenStream() (net.Conn, error) {
	stream, err := ms.session.OpenStream()
	if err != nil {
		return nil, err
	}

	ms.idMux.Lock()
	id := ms.nextID
	ms.nextID++
	ms.idMux.Unlock()

	muxStream := &MuxStream{
		stream: stream,
		id:     id,
	}

	ms.streamMux.Lock()
	ms.streams[id] = muxStream
	ms.streamMux.Unlock()

	return muxStream, nil
}

func (ms *MuxSession) AcceptStream() (net.Conn, error) {
	stream, err := ms.session.AcceptStream()
	if err != nil {
		return nil, err
	}

	ms.idMux.Lock()
	id := ms.nextID
	ms.nextID++
	ms.idMux.Unlock()

	muxStream := &MuxStream{
		stream: stream,
		id:     id,
	}

	ms.streamMux.Lock()
	ms.streams[id] = muxStream
	ms.streamMux.Unlock()

	return muxStream, nil
}

func (ms *MuxSession) Close() error {
	return ms.session.Close()
}

// IsClosed 检查 mux session 是否已关闭
func (ms *MuxSession) IsClosed() bool {
	return ms.session.IsClosed()
}

func (ms *MuxSession) NumStreams() int {
	return ms.session.NumStreams()
}

func (m *MuxStream) Read(b []byte) (n int, err error) {
	return m.stream.Read(b)
}

func (m *MuxStream) Write(b []byte) (n int, err error) {
	return m.stream.Write(b)
}

func (m *MuxStream) Close() error {
	return m.stream.Close()
}

func (m *MuxStream) LocalAddr() net.Addr {
	return m.stream.LocalAddr()
}

func (m *MuxStream) RemoteAddr() net.Addr {
	return m.stream.RemoteAddr()
}

func (m *MuxStream) SetDeadline(t time.Time) error {
	return m.stream.SetDeadline(t)
}

func (m *MuxStream) SetReadDeadline(t time.Time) error {
	return m.stream.SetReadDeadline(t)
}

func (m *MuxStream) SetWriteDeadline(t time.Time) error {
	return m.stream.SetWriteDeadline(t)
}
