// DEPRECATED（2026-10-18 产品决策）：会话密钥轮换当前零生产引用，未接入任何组件。
// 现有加密隧道已使用 X25519 ECDHE 每次会话独立密钥（具备前向保密），轮换收益低、
// 改动涉及两端协议，成本高，故标记废弃；文件保留可逆，未来需要时可恢复（KeyRotationManager 已就绪）。
package tunnel

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"

	"aldux-proxy/pkg/crypto"
	"aldux-proxy/pkg/kex"
)

const (
	DefaultKeyRotationInterval = 30 * time.Minute
	MinKeyRotationInterval     = 5 * time.Minute
	MaxKeyRotationInterval     = 120 * time.Minute

	rotationSaltSize  = 16
	rotationReadInfo  = "client-read"
	rotationWriteInfo = "client-write"
)

// clampRotationInterval 把轮换间隔夹到 [Min, Max]。
// 构造函数与 SetInterval 此前各写了一遍完全相同的两段 if。
func clampRotationInterval(interval time.Duration) time.Duration {
	if interval < MinKeyRotationInterval {
		return MinKeyRotationInterval
	}
	if interval > MaxKeyRotationInterval {
		return MaxKeyRotationInterval
	}
	return interval
}

// KeyRotationManager 周期性地在 SecureTunnel 上重新协商会话密钥。
//
// 注意：本管理器目前没有任何调用方，且 rotateKeys 尚不具备与对端互操作的能力，
// 详见 rotateKeys 的说明。启用前需要先补齐线协议。
type KeyRotationManager struct {
	secureTunnel *SecureTunnel

	mu       sync.Mutex
	interval time.Duration
	stop     chan struct{} // 当前轮换周期的停止信号；nil 表示未运行
	done     chan struct{} // 与 stop 同生命周期，关闭即表示轮换 goroutine 已退出
}

func NewKeyRotationManager(st *SecureTunnel, interval time.Duration) *KeyRotationManager {
	return &KeyRotationManager{
		secureTunnel: st,
		interval:     clampRotationInterval(interval),
	}
}

// Start 启动轮换循环。重复调用无副作用；Stop 之后可以再次 Start。
func (m *KeyRotationManager) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.stop != nil {
		return // 已在运行
	}

	// 每个周期使用全新的 channel。旧实现复用同一个 stopChan，
	// 于是 Stop → Start 会对已关闭的 channel 再次 close 而 panic。
	stop := make(chan struct{})
	done := make(chan struct{})
	m.stop, m.done = stop, done

	go m.loop(stop, done, m.interval)
}

// Stop 停止轮换循环，可安全重复调用。
// 本方法不等待轮换 goroutine 退出（它可能正阻塞在网络读上）；
// 需要确定性的关闭顺序时请再调用 Wait。
func (m *KeyRotationManager) Stop() {
	m.mu.Lock()
	stop := m.stop
	m.stop = nil
	m.mu.Unlock()

	if stop != nil {
		close(stop)
	}
}

// Wait 阻塞直到轮换 goroutine 退出。未运行或已退出时立即返回。
func (m *KeyRotationManager) Wait() {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()

	if done != nil {
		<-done
	}
}

// IsRunning 报告轮换循环是否处于运行状态。
func (m *KeyRotationManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stop != nil
}

// SetInterval 调整轮换间隔。若正在运行，会重启轮换周期使新间隔立即生效
// ——旧实现只改字段，而 ticker 已按旧间隔创建，改动实际不生效。
func (m *KeyRotationManager) SetInterval(interval time.Duration) {
	interval = clampRotationInterval(interval)

	m.mu.Lock()
	changed := m.interval != interval
	m.interval = interval
	running := m.stop != nil
	m.mu.Unlock()

	if !changed || !running {
		return
	}

	m.Stop()
	m.Wait()
	m.Start()
}

func (m *KeyRotationManager) loop(stop, done chan struct{}, interval time.Duration) {
	defer close(done)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			// 旧实现直接丢弃返回值，轮换失败会静默发生。
			if err := m.rotateKeys(); err != nil {
				fmt.Printf("[KeyRotation] 密钥轮换失败: %v\n", err)
			}
		}
	}
}

// rotateKeys 与对端重新协商会话密钥。
//
// ⚠️ 以当前线协议，本函数无法与任何对端互操作，启用前必须先解决两点：
//
//  1. salt 只在本端随机生成、从未发送给对端。两端各自派生出的 read/write key
//     完全不同，第一次轮换后隧道即刻不可用。
//  2. 轮换握手帧是明文帧，与 Read/Write 使用的 AEAD 数据帧共用同一条流，
//     且没有任何帧类型标识。轮换期间并发的 Read 会把 32 字节公钥当密文去解密，
//     并发的 Write 也会插进请求/响应之间。
//
// 两者都需要在线上增加“帧类型标识 + 由发起方下发的 salt/nonce”才能修复，
// 因此本轮重构只修复可独立验证的状态机缺陷，未改动线协议。
func (m *KeyRotationManager) rotateKeys() error {
	clientEphemeral, err := kex.GenerateX25519Keypair()
	if err != nil {
		return err
	}

	if err := m.secureTunnel.writeFrame(clientEphemeral.PublicKey.Bytes()); err != nil {
		return err
	}

	serverPubKey, err := m.secureTunnel.readPeerPublicKey("server public key")
	if err != nil {
		return err
	}

	sharedSecret, err := clientEphemeral.ComputeSharedSecret(serverPubKey)
	if err != nil {
		return err
	}

	salt := make([]byte, rotationSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("failed to generate salt: %w", err)
	}

	readKey, writeKey, err := crypto.DeriveKeysForTunnel(
		sharedSecret, string(salt), []byte(rotationReadInfo), []byte(rotationWriteInfo))
	if err != nil {
		return err
	}

	cipher, err := crypto.GetCipher(defaultCipher)
	if err != nil {
		return err
	}

	readAEAD, err := cipher.New(readKey)
	if err != nil {
		return err
	}
	writeAEAD, err := cipher.New(writeKey)
	if err != nil {
		return err
	}

	m.secureTunnel.setAEAD(readAEAD, writeAEAD)
	return nil
}
