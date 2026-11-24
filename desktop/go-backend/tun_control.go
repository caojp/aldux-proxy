package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	tunHelperStartTimeout = 2 * time.Minute
	tunControlIOTimeout   = 15 * time.Second
)

type tunControlMessage struct {
	Type          string `json:"type"`
	Token         string `json:"token,omitempty"`
	InterfaceName string `json:"interfaceName,omitempty"`
	Error         string `json:"error,omitempty"`
}

type tunHelperEvent struct {
	message tunControlMessage
}

type tunHelperProcess struct {
	cmd      *exec.Cmd
	listener net.Listener
	conn     net.Conn
	decoder  *json.Decoder

	exited       chan struct{}
	disconnected chan struct{}
	events       chan tunHelperEvent
	done         chan struct{}

	stopRequested  atomic.Bool
	closeOnce      sync.Once
	disconnectOnce sync.Once
	waitErr        error
}

// exitCause 返回 helper 的退出原因，便于区分“UAC 被取消”和“helper 自身启动失败”。
func (h *tunHelperProcess) exitCause() error {
	if h.waitErr != nil {
		return h.waitErr
	}
	return errors.New("process exited with code 0 without connecting")
}

// writeTunHelperLog 把提权 helper 的失败原因落盘。
// helper 运行在隐藏的控制台里，stderr 无人接收，必须留文件才可诊断。
func writeTunHelperLog(format string, args ...any) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "aldux-proxy", "tun-helper.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = fmt.Fprintf(file, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

func tunHelperArgs(cfg tunConfig) []string {
	ips := ""
	for i, ip := range cfg.ServerIPs {
		if i > 0 {
			ips += ","
		}
		ips += ip
	}
	return []string{
		"-tun-helper",
		"-tun-control", cfg.ControlAddress,
		"-tun-control-token", cfg.ControlToken,
		"-tun-socks", cfg.SocksAddress,
		"-tun-server-host", cfg.ServerHost,
		"-tun-server-port", fmt.Sprint(cfg.ServerPort),
		"-tun-server-ips", ips,
	}
}

func launchTunHelper(cfg tunConfig, listener net.Listener) (*tunHelperProcess, string, error) {
	executable, err := os.Executable()
	if err != nil {
		_ = listener.Close()
		return nil, "", fmt.Errorf("locate desktop backend executable: %w", err)
	}
	cmd, err := newElevatedTunHelperCommand(executable, tunHelperArgs(cfg))
	if err != nil {
		_ = listener.Close()
		return nil, "", err
	}

	h := &tunHelperProcess{
		cmd:          cmd,
		listener:     listener,
		exited:       make(chan struct{}),
		disconnected: make(chan struct{}),
		events:       make(chan tunHelperEvent, 4),
		done:         make(chan struct{}),
	}
	if err := cmd.Start(); err != nil {
		_ = listener.Close()
		return nil, "", fmt.Errorf("request administrator privileges for TUN helper: %w", err)
	}
	go func() {
		h.waitErr = cmd.Wait()
		close(h.exited)
	}()

	type acceptResult struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan acceptResult, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		select {
		case accepted <- acceptResult{conn: conn, err: acceptErr}:
		case <-h.done:
			if conn != nil {
				_ = conn.Close()
			}
		}
	}()

	var conn net.Conn
	select {
	case result := <-accepted:
		if result.err != nil {
			h.cleanup()
			return nil, "", fmt.Errorf("accept TUN helper control connection: %w", result.err)
		}
		conn = result.conn
	case <-h.exited:
		h.cleanup()
		return nil, "", fmt.Errorf("elevated TUN helper exited before connecting (administrator approval may have been cancelled): %w", h.exitCause())
	case <-time.After(tunHelperStartTimeout):
		h.cleanup()
		return nil, "", errors.New("timed out waiting for TUN helper control connection")
	}

	h.conn = conn
	h.decoder = json.NewDecoder(conn)
	_ = conn.SetDeadline(time.Now().Add(tunControlIOTimeout))
	var hello tunControlMessage
	if err := h.decoder.Decode(&hello); err != nil {
		h.cleanup()
		return nil, "", fmt.Errorf("read TUN helper authentication: %w", err)
	}
	if hello.Type != "hello" || len(hello.Token) != len(cfg.ControlToken) ||
		subtle.ConstantTimeCompare([]byte(hello.Token), []byte(cfg.ControlToken)) != 1 {
		h.cleanup()
		return nil, "", errors.New("TUN helper authentication failed")
	}
	if err := json.NewEncoder(conn).Encode(tunControlMessage{Type: "start"}); err != nil {
		h.cleanup()
		return nil, "", fmt.Errorf("start authenticated TUN helper: %w", err)
	}
	_ = conn.SetDeadline(time.Time{})
	go h.watchControl()

	var interfaceName string
	select {
	case event := <-h.events:
		switch event.message.Type {
		case "ready":
			interfaceName = event.message.InterfaceName
			if interfaceName == "" {
				h.cleanup()
				return nil, "", errors.New("TUN helper reported an empty interface name")
			}
		case "error":
			message := event.message.Error
			if message == "" {
				message = "unknown TUN helper error"
			}
			h.cleanup()
			return nil, "", errors.New(message)
		default:
			h.cleanup()
			return nil, "", fmt.Errorf("unexpected TUN helper message %q", event.message.Type)
		}
	case <-h.exited:
		h.cleanup()
		return nil, "", errors.New("TUN helper exited before reporting ready")
	case <-h.disconnected:
		h.cleanup()
		return nil, "", errors.New("TUN helper disconnected before reporting ready")
	case <-time.After(tunHelperStartTimeout):
		h.cleanup()
		return nil, "", errors.New("timed out waiting for TUN helper to configure routes and DNS")
	}
	return h, interfaceName, nil
}

func (h *tunHelperProcess) watchControl() {
	defer h.disconnectOnce.Do(func() { close(h.disconnected) })
	for {
		var message tunControlMessage
		if err := h.decoder.Decode(&message); err != nil {
			return
		}
		select {
		case h.events <- tunHelperEvent{message: message}:
		case <-h.done:
			return
		}
	}
}

func (h *tunHelperProcess) stop(timeout time.Duration) error {
	if h.conn != nil {
		_ = h.conn.SetWriteDeadline(time.Now().Add(tunControlIOTimeout))
		if err := json.NewEncoder(h.conn).Encode(tunControlMessage{Type: "stop"}); err != nil {
			select {
			case <-h.exited:
			case <-h.disconnected:
			default:
				return fmt.Errorf("send stop to TUN helper: %w", err)
			}
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	disconnected := h.disconnected
	for {
		select {
		case event := <-h.events:
			if event.message.Type == "stopped" {
				if event.message.Error != "" {
					return errors.New(event.message.Error)
				}
				return nil
			}
			return fmt.Errorf("unexpected TUN helper message %q while stopping", event.message.Type)
		case <-h.exited:
			return h.waitErr
		case <-disconnected:
			// 等待 helper 完成回滚并退出，不能因连接先断开就立即 Kill。
			disconnected = nil
		case <-timer.C:
			return errors.New("timed out waiting for TUN helper to restore routes and DNS")
		}
	}
}

func (h *tunHelperProcess) cleanup() {
	h.closeOnce.Do(func() {
		close(h.done)
		if h.conn != nil {
			_ = h.conn.Close()
		}
		if h.listener != nil {
			_ = h.listener.Close()
		}
		if h.cmd != nil && h.cmd.Process != nil {
			select {
			case <-h.exited:
			default:
				_ = h.cmd.Process.Kill()
			}
		}
	})
}

// runTunHelper 是同一个 binary 的提权子进程入口。
func runTunHelper(cfg tunConfig) (returnErr error) {
	if err := validateTunConfig(cfg); err != nil {
		return err
	}
	if cfg.ControlAddress == "" || cfg.ControlToken == "" {
		return errors.New("TUN helper control address and token are required")
	}

	conn, err := net.DialTimeout("tcp", cfg.ControlAddress, tunControlIOTimeout)
	if err != nil {
		return fmt.Errorf("connect to desktop backend: %w", err)
	}
	defer conn.Close()

	// SIGTERM 默认行为不会运行 defer；关闭控制连接让主循环退出并统一回滚。
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	helperDone := make(chan struct{})
	defer close(helperDone)
	go func() {
		select {
		case <-signals:
			_ = conn.Close()
		case <-helperDone:
		}
	}()

	encoder := json.NewEncoder(conn)
	decoder := json.NewDecoder(conn)
	_ = conn.SetDeadline(time.Now().Add(tunControlIOTimeout))
	if err := encoder.Encode(tunControlMessage{Type: "hello", Token: cfg.ControlToken}); err != nil {
		return fmt.Errorf("authenticate with desktop backend: %w", err)
	}
	var start tunControlMessage
	if err := decoder.Decode(&start); err != nil {
		return fmt.Errorf("wait for desktop backend start command: %w", err)
	}
	if start.Type != "start" {
		return fmt.Errorf("unexpected desktop backend command %q", start.Type)
	}
	_ = conn.SetDeadline(time.Time{})

	data, err := startTunDataPlane(cfg)
	if err != nil {
		_ = encoder.Encode(tunControlMessage{Type: "error", Error: err.Error()})
		return err
	}
	dataClosed := false
	defer func() {
		if !dataClosed {
			if err := data.Close(); err != nil && returnErr == nil {
				returnErr = err
			}
		}
	}()
	if err := encoder.Encode(tunControlMessage{Type: "ready", InterfaceName: data.interfaceName}); err != nil {
		return fmt.Errorf("report TUN ready: %w", err)
	}

	for {
		var message tunControlMessage
		if err := decoder.Decode(&message); err != nil {
			// 主进程退出或控制连接断开都必须触发 defer 中的数据面回滚。
			return nil
		}
		if message.Type != "stop" {
			continue
		}
		// 关闭数据面必须有上限：helper 卡住的话，提权控制台窗口会一直留在桌面上。
		closeErr := closeTunDataPlane(data, 8*time.Second)
		dataClosed = true
		stopped := tunControlMessage{Type: "stopped"}
		if closeErr != nil {
			stopped.Error = closeErr.Error()
		}
		_ = encoder.Encode(stopped)
		return closeErr
	}
}
