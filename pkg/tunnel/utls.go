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
	utls "github.com/refraction-networking/utls"
	"github.com/gorilla/websocket"
)

var (
	utlsConfig     *UTLSConfig
	utlsConfigOnce sync.Once
)

type UTLSConfig struct {
	ClientHelloID       utls.ClientHelloID
	sni                 string
	CertPinVerifier     *security.CertificatePinVerifier
	RequireCertPin      bool
	AllowedFingerprints []string
}

func GetUTLSConfig() *UTLSConfig {
	utlsConfigOnce.Do(func() {
		utlsConfig = &UTLSConfig{
			ClientHelloID:       utls.HelloChrome_Auto,
			sni:                 "www.google.com",
			RequireCertPin:      false,
			AllowedFingerprints: []string{},
			CertPinVerifier:     security.NewCertificatePinVerifier([]string{}, false),
		}
	})
	return utlsConfig
}

func SetCertPinFingerprints(fingerprints []string, requirePin bool) {
	cfg := GetUTLSConfig()
	cfg.AllowedFingerprints = fingerprints
	cfg.RequireCertPin = requirePin
	cfg.CertPinVerifier = security.NewCertificatePinVerifier(fingerprints, requirePin)
}

func SetUTLSFingerprint(fingerprint string) error {
	cfg := GetUTLSConfig()
	switch strings.ToLower(fingerprint) {
	case "chrome", "chrome120", "chrome_120":
		cfg.ClientHelloID = utls.HelloChrome_Auto
	case "chrome110", "chrome_110":
		cfg.ClientHelloID = utls.HelloChrome_Auto
	case "chrome100", "chrome_100":
		cfg.ClientHelloID = utls.HelloChrome_Auto
	case "firefox", "firefox120", "firefox_120":
		cfg.ClientHelloID = utls.HelloFirefox_Auto
	case "firefox110", "firefox_110":
		cfg.ClientHelloID = utls.HelloFirefox_Auto
	case "safari", "safari15", "safari_15":
		cfg.ClientHelloID = utls.HelloSafari_Auto
	case "ios", "ios15", "ios_15":
		cfg.ClientHelloID = utls.HelloIOS_Auto
	case "android", "android12", "android_12":
		cfg.ClientHelloID = utls.HelloChrome_Auto
	case "edge", "edge120", "edge_120":
		cfg.ClientHelloID = utls.HelloEdge_Auto
	case "golang":
		cfg.ClientHelloID = utls.HelloGolang
	default:
		return fmt.Errorf("不支持的指纹: %s", fingerprint)
	}
	return nil
}

func SetUTLSSNI(sni string) {
	cfg := GetUTLSConfig()
	cfg.sni = sni
}

func UTLSDialWebSocket(url string, httpHeader http.Header, sni string, certPool *x509.CertPool) (*websocket.Conn, *http.Response, error) {
	cfg := GetUTLSConfig()

	tlsConfig := &utls.Config{
		ServerName:         sni,
		InsecureSkipVerify: certPool == nil,
		RootCAs:            certPool,
		VerifyPeerCertificate: func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
			if !cfg.RequireCertPin || cfg.CertPinVerifier == nil {
				return nil
			}

			var chains [][]*x509.Certificate
			for _, rawCert := range rawCerts {
				cert, err := x509.ParseCertificate(rawCert)
				if err != nil {
					return fmt.Errorf("解析证书失败: %w", err)
				}
				chains = append(chains, []*x509.Certificate{cert})
			}

			if len(chains) > 0 {
				if err := cfg.CertPinVerifier.VerifyCertificate(chains[0]); err != nil {
					return fmt.Errorf("证书指纹验证失败: %w", err)
				}
			}

			return nil
		},
	}

	dialer := websocket.Dialer{
		// 使用 NetDialTLSContext 而不是 NetDial，避免与 wss:// URL 的自动 TLS 处理冲突
		NetDialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			tcpConn, err := net.Dial(network, addr)
			if err != nil {
				return nil, err
			}
			uConn := utls.UClient(tcpConn, tlsConfig, cfg.ClientHelloID)
			err = uConn.Handshake()
			if err != nil {
				tcpConn.Close()
				return nil, err
			}

			if cfg.RequireCertPin && cfg.CertPinVerifier != nil {
				state := uConn.ConnectionState()
				if err := cfg.CertPinVerifier.VerifyCertificate(state.PeerCertificates); err != nil {
					uConn.Close()
					return nil, err
				}
			}

			return uConn, nil
		},
	}

	return dialer.Dial(url, httpHeader)
}

type FingerprintInfo struct {
	Name        string
	Version     string
	OS          string
	Description string
}

var fingerprints = map[string]FingerprintInfo{
	"chrome":        {"Chrome", "120.0.6099.85", "Windows 10", "模拟 Chrome 120 浏览器 TLS 指纹"},
	"chrome110":     {"Chrome", "110.0.5485.77", "Windows 10", "模拟 Chrome 110 浏览器 TLS 指纹"},
	"chrome100":     {"Chrome", "100.0.5177.27", "Windows 10", "模拟 Chrome 100 浏览器 TLS 指纹"},
	"firefox":       {"Firefox", "120.0", "Windows 10", "模拟 Firefox 120 浏览器 TLS 指纹"},
	"firefox110":    {"Firefox", "110.0", "Windows 10", "模拟 Firefox 110 浏览器 TLS 指纹"},
	"safari":        {"Safari", "15.6.1", "macOS 12.6", "模拟 Safari 15.6 浏览器 TLS 指纹"},
	"ios":           {"iOS Safari", "15.6", "iPhone 14", "模拟 iOS Safari TLS 指纹"},
	"android":       {"Chrome", "120.0.6099.144", "Android 12", "模拟 Android 12 Chrome TLS 指纹"},
	"edge":           {"Edge", "120.0.2214.163", "Windows 10", "模拟 Edge 120 浏览器 TLS 指纹"},
	"golang":        {"Go", "1.20", "Linux", "标准 Go TLS 握手 (默认)"},
}

func GetFingerprintList() []FingerprintInfo {
	list := make([]FingerprintInfo, 0, len(fingerprints))
	for _, info := range fingerprints {
		list = append(list, info)
	}
	return list
}

func GetFingerprintInfo(name string) FingerprintInfo {
	if info, ok := fingerprints[name]; ok {
		return info
	}
	return FingerprintInfo{Name: "Unknown", Version: "Unknown", OS: "Unknown", Description: "未知指纹"}
}
