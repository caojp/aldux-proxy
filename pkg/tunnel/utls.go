// DEPRECATED（2026-10-18 产品决策）：uTLS 集成（TLS 指纹伪装）当前零生产引用，
// 未接入任何客户端。当前客户场景无强审查网络需求，标记废弃避免"文档声称已实现"的误导；
// 文件保留可逆，未来有抗封锁需求时可恢复接入（UTLSDialWebSocket 已就绪）。
package tunnel

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"

	"aldux-proxy/pkg/security"
	"github.com/gorilla/websocket"
	utls "github.com/refraction-networking/utls"
)

const defaultSNI = "www.google.com"

type UTLSConfig struct {
	ClientHelloID       utls.ClientHelloID
	sni                 string
	CertPinVerifier     *security.CertificatePinVerifier
	RequireCertPin      bool
	AllowedFingerprints []string
}

// utlsCfg 是进程级配置。所有读写都必须经过 utlsCfgMu：
// 旧实现让 GetUTLSConfig 直接返回共享指针，调用方可以在任何时刻改写它，
// 与并发的 Set*/Dial 构成数据竞争。
var (
	utlsCfgMu sync.RWMutex
	utlsCfg   = &UTLSConfig{
		ClientHelloID:       utls.HelloChrome_Auto,
		sni:                 defaultSNI,
		AllowedFingerprints: []string{},
		CertPinVerifier:     security.NewCertificatePinVerifier([]string{}, false),
	}
)

// fingerprintSpec 是单个指纹的唯一事实来源：别名、uTLS 标识与展示信息绑定在一起。
//
// 旧实现把「别名 → ClientHelloID」写在 SetUTLSFingerprint 的 switch 里，
// 把「名称 → 展示信息」写在另一个 map 里，两处必须手工保持同步。
// aliases[0] 为该指纹的规范名。
type fingerprintSpec struct {
	aliases []string
	helloID utls.ClientHelloID
	info    FingerprintInfo
}

// fingerprintSpecs 的顺序即 GetFingerprintList 的返回顺序。
// 旧实现遍历 map，返回顺序在每次调用之间都会变化。本变量只读，不得修改。
var fingerprintSpecs = []fingerprintSpec{
	{
		aliases: []string{"chrome", "chrome120", "chrome_120"}, helloID: utls.HelloChrome_Auto,
		info: FingerprintInfo{Name: "Chrome", Version: "120.0.6099.85", OS: "Windows 10", Description: "模拟 Chrome 120 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"chrome110", "chrome_110"}, helloID: utls.HelloChrome_Auto,
		info: FingerprintInfo{Name: "Chrome", Version: "110.0.5485.77", OS: "Windows 10", Description: "模拟 Chrome 110 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"chrome100", "chrome_100"}, helloID: utls.HelloChrome_Auto,
		info: FingerprintInfo{Name: "Chrome", Version: "100.0.5177.27", OS: "Windows 10", Description: "模拟 Chrome 100 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"firefox", "firefox120", "firefox_120"}, helloID: utls.HelloFirefox_Auto,
		info: FingerprintInfo{Name: "Firefox", Version: "120.0", OS: "Windows 10", Description: "模拟 Firefox 120 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"firefox110", "firefox_110"}, helloID: utls.HelloFirefox_Auto,
		info: FingerprintInfo{Name: "Firefox", Version: "110.0", OS: "Windows 10", Description: "模拟 Firefox 110 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"safari", "safari15", "safari_15"}, helloID: utls.HelloSafari_Auto,
		info: FingerprintInfo{Name: "Safari", Version: "15.6.1", OS: "macOS 12.6", Description: "模拟 Safari 15.6 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"ios", "ios15", "ios_15"}, helloID: utls.HelloIOS_Auto,
		info: FingerprintInfo{Name: "iOS Safari", Version: "15.6", OS: "iPhone 14", Description: "模拟 iOS Safari TLS 指纹"},
	},
	{
		aliases: []string{"android", "android12", "android_12"}, helloID: utls.HelloChrome_Auto,
		info: FingerprintInfo{Name: "Chrome", Version: "120.0.6099.144", OS: "Android 12", Description: "模拟 Android 12 Chrome TLS 指纹"},
	},
	{
		aliases: []string{"edge", "edge120", "edge_120"}, helloID: utls.HelloEdge_Auto,
		info: FingerprintInfo{Name: "Edge", Version: "120.0.2214.163", OS: "Windows 10", Description: "模拟 Edge 120 浏览器 TLS 指纹"},
	},
	{
		aliases: []string{"golang"}, helloID: utls.HelloGolang,
		info: FingerprintInfo{Name: "Go", Version: "1.20", OS: "Linux", Description: "标准 Go TLS 握手 (默认)"},
	},
}

// fingerprintAliases 是「小写别名 → 指纹定义」的索引，由 fingerprintSpecs 派生，避免两份数据源。
var fingerprintAliases = func() map[string]*fingerprintSpec {
	index := make(map[string]*fingerprintSpec, len(fingerprintSpecs)*3)
	for i := range fingerprintSpecs {
		spec := &fingerprintSpecs[i]
		for _, alias := range spec.aliases {
			index[strings.ToLower(alias)] = spec
		}
	}
	return index
}()

// GetUTLSConfig 返回当前配置的副本。
// 返回副本而非共享指针：调用方拿到之后无法绕过 Set* 函数改写全局状态。
func GetUTLSConfig() *UTLSConfig {
	utlsCfgMu.RLock()
	defer utlsCfgMu.RUnlock()

	snapshot := *utlsCfg
	snapshot.AllowedFingerprints = append([]string(nil), utlsCfg.AllowedFingerprints...)
	return &snapshot
}

func SetCertPinFingerprints(fingerprints []string, requirePin bool) {
	utlsCfgMu.Lock()
	defer utlsCfgMu.Unlock()

	utlsCfg.AllowedFingerprints = append([]string(nil), fingerprints...)
	utlsCfg.RequireCertPin = requirePin
	utlsCfg.CertPinVerifier = security.NewCertificatePinVerifier(fingerprints, requirePin)
}

// SetUTLSFingerprint 按名称设置 ClientHello 指纹，名称不区分大小写，支持别名。
func SetUTLSFingerprint(fingerprint string) error {
	spec, ok := fingerprintAliases[strings.ToLower(fingerprint)]
	if !ok {
		return fmt.Errorf("不支持的指纹: %s", fingerprint)
	}

	utlsCfgMu.Lock()
	utlsCfg.ClientHelloID = spec.helloID
	utlsCfgMu.Unlock()
	return nil
}

// SetUTLSSNI 设置握手使用的 SNI。
// 旧实现确实写了 cfg.sni，但 UTLSDialWebSocket 只读函数参数，该设置完全无效；
// 现在 UTLSDialWebSocket 在参数为空时会回退到这里设置的值。
func SetUTLSSNI(sni string) {
	utlsCfgMu.Lock()
	utlsCfg.sni = sni
	utlsCfgMu.Unlock()
}

// resolveSNI 决定实际使用的 SNI：显式参数优先，其次全局配置，最后兜底默认值。
func resolveSNI(explicit string) string {
	if explicit != "" {
		return explicit
	}

	utlsCfgMu.RLock()
	configured := utlsCfg.sni
	utlsCfgMu.RUnlock()

	if configured != "" {
		return configured
	}
	return defaultSNI
}

// UTLSDialWebSocket 使用 uTLS 指纹发起 WebSocket 连接。
// sni 为空时回退到 SetUTLSSNI 设置的值，两者都为空则使用 defaultSNI。
func UTLSDialWebSocket(url string, httpHeader http.Header, sni string, certPool *x509.CertPool) (*websocket.Conn, *http.Response, error) {
	return newUTLSDialer(GetUTLSConfig(), resolveSNI(sni), certPool).Dial(url, httpHeader)
}

// newUTLSDialer 组装带 uTLS 指纹与证书固定校验的 WebSocket 拨号器。
func newUTLSDialer(cfg *UTLSConfig, sni string, certPool *x509.CertPool) *websocket.Dialer {
	tlsConfig := &utls.Config{
		ServerName:         sni,
		InsecureSkipVerify: certPool == nil,
		RootCAs:            certPool,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			// 先做廉价的开关判断，避免在未开启固定时白白解析整条证书链。
			if !pinEnabled(cfg) {
				return nil
			}
			certs, err := parseCertificates(rawCerts)
			if err != nil {
				return err
			}
			return verifyCertPin(cfg, certs)
		},
	}

	return &websocket.Dialer{
		// 使用 NetDialTLSContext 而不是 NetDial，避免与 wss:// URL 的自动 TLS 处理冲突。
		NetDialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			tcpConn, err := net.Dial(network, addr)
			if err != nil {
				return nil, err
			}

			uConn := utls.UClient(tcpConn, tlsConfig, cfg.ClientHelloID)
			if err := uConn.Handshake(); err != nil {
				tcpConn.Close()
				return nil, err
			}

			// 二次确认：各 TLS 实现对 InsecureSkipVerify 与 VerifyPeerCertificate
			// 的组合行为存在差异，这里显式再校验一次，避免固定策略被静默跳过。
			if err := verifyCertPin(cfg, uConn.ConnectionState().PeerCertificates); err != nil {
				uConn.Close()
				return nil, err
			}

			return uConn, nil
		},
	}
}

// pinEnabled 报告是否需要对端证书做固定校验。
func pinEnabled(cfg *UTLSConfig) bool {
	return cfg.RequireCertPin && cfg.CertPinVerifier != nil
}

// parseCertificates 解析原始证书链，任一证书解析失败即返回错误。
func parseCertificates(rawCerts [][]byte) ([]*x509.Certificate, error) {
	certs := make([]*x509.Certificate, 0, len(rawCerts))
	for _, raw := range rawCerts {
		cert, err := x509.ParseCertificate(raw)
		if err != nil {
			return nil, fmt.Errorf("解析证书失败: %w", err)
		}
		certs = append(certs, cert)
	}
	return certs, nil
}

// verifyCertPin 对证书链执行证书固定校验；未开启固定时直接通过。
// 旧实现把同一段校验逻辑在 VerifyPeerCertificate 与握手后各写了一遍。
func verifyCertPin(cfg *UTLSConfig, certs []*x509.Certificate) error {
	if !pinEnabled(cfg) {
		return nil
	}
	if len(certs) == 0 {
		return fmt.Errorf("证书链为空，无法校验指纹")
	}
	if err := cfg.CertPinVerifier.VerifyCertificate(certs); err != nil {
		return fmt.Errorf("证书指纹验证失败: %w", err)
	}
	return nil
}

type FingerprintInfo struct {
	Name        string
	Version     string
	OS          string
	Description string
}

// GetFingerprintList 按固定顺序返回全部指纹。
func GetFingerprintList() []FingerprintInfo {
	list := make([]FingerprintInfo, 0, len(fingerprintSpecs))
	for i := range fingerprintSpecs {
		list = append(list, fingerprintSpecs[i].info)
	}
	return list
}

// GetFingerprintInfo 按名称（不区分大小写，支持别名）返回指纹信息。
func GetFingerprintInfo(name string) FingerprintInfo {
	if spec, ok := fingerprintAliases[strings.ToLower(name)]; ok {
		return spec.info
	}
	return FingerprintInfo{Name: "Unknown", Version: "Unknown", OS: "Unknown", Description: "未知指纹"}
}
