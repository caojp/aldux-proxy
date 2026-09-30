package tunnel

import (
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"aldux-proxy/pkg/security"
	"github.com/gorilla/websocket"
)

// 回归用例：别名与展示信息此前分散在 switch 与 map 两处，必须保证二者一致。
func TestFingerprintSpecsAreConsistent(t *testing.T) {
	if len(fingerprintSpecs) == 0 {
		t.Fatal("fingerprintSpecs 不应为空")
	}

	seen := make(map[string]string) // 小写别名 → 规范名
	for i := range fingerprintSpecs {
		spec := &fingerprintSpecs[i]
		if len(spec.aliases) == 0 {
			t.Fatalf("fingerprintSpecs[%d] 缺少别名", i)
		}

		for _, alias := range spec.aliases {
			key := strings.ToLower(alias)
			if owner, dup := seen[key]; dup {
				t.Errorf("别名 %q 同时属于 %q 和 %q", alias, owner, spec.aliases[0])
			}
			seen[key] = spec.aliases[0]

			indexed, ok := fingerprintAliases[key]
			if !ok {
				t.Errorf("别名 %q 未建立索引", alias)
				continue
			}
			if indexed != spec {
				t.Errorf("别名 %q 索引到了错误的指纹定义", alias)
			}
		}
	}
}

func TestSetUTLSFingerprintResolvesAliases(t *testing.T) {
	original := GetUTLSConfig().ClientHelloID
	t.Cleanup(func() {
		utlsCfgMu.Lock()
		utlsCfg.ClientHelloID = original
		utlsCfgMu.Unlock()
	})

	tests := []struct {
		name       string
		wantClient string
	}{
		{"Chrome", "Chrome"},
		{"CHROME120", "Chrome"},
		{"chrome_120", "Chrome"},
		{"firefox110", "Firefox"},
		{"firefox_110", "Firefox"},
		{"Safari", "Safari"},
		{"ios15", "iOS"},
		{"android_12", "Chrome"},
		{"edge", "Edge"},
		{"golang", "Golang"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := SetUTLSFingerprint(tc.name); err != nil {
				t.Fatalf("SetUTLSFingerprint(%q): %v", tc.name, err)
			}
			if got := GetUTLSConfig().ClientHelloID.Client; got != tc.wantClient {
				t.Errorf("ClientHelloID.Client = %q, want %q", got, tc.wantClient)
			}
		})
	}

	if err := SetUTLSFingerprint("netscape"); err == nil {
		t.Error("未知指纹应当返回错误")
	}
}

// 回归用例：旧实现遍历 map 返回指纹列表，顺序在两次调用之间都可能不同。
func TestGetFingerprintListIsStable(t *testing.T) {
	first := GetFingerprintList()
	if len(first) != len(fingerprintSpecs) {
		t.Fatalf("指纹数量 = %d, want %d", len(first), len(fingerprintSpecs))
	}

	for i := 0; i < 5; i++ {
		if got := GetFingerprintList(); !reflect.DeepEqual(got, first) {
			t.Fatalf("GetFingerprintList 顺序不稳定:\n第一次 %+v\n第 %d 次 %+v", first, i+2, got)
		}
	}
}

func TestGetFingerprintInfoResolvesEveryAlias(t *testing.T) {
	for i := range fingerprintSpecs {
		spec := &fingerprintSpecs[i]
		for _, alias := range spec.aliases {
			if got := GetFingerprintInfo(alias); got != spec.info {
				t.Errorf("GetFingerprintInfo(%q) = %+v, want %+v", alias, got, spec.info)
			}
		}
	}

	// 大小写不敏感。
	if got := GetFingerprintInfo("CHROME"); got.Name != "Chrome" {
		t.Errorf("GetFingerprintInfo(\"CHROME\") = %+v, want Chrome", got)
	}

	if got := GetFingerprintInfo("netscape"); got.Name != "Unknown" {
		t.Errorf("未知指纹应返回 Unknown, got %+v", got)
	}
}

// 回归用例：旧实现把全局配置指针直接交给调用方，任何持有者都能改写全局状态。
func TestGetUTLSConfigReturnsIsolatedCopy(t *testing.T) {
	original := GetUTLSConfig()
	t.Cleanup(func() {
		SetUTLSSNI(original.sni)
		SetCertPinFingerprints(original.AllowedFingerprints, original.RequireCertPin)
	})

	SetCertPinFingerprints([]string{"aa"}, true)

	snapshot := GetUTLSConfig()
	snapshot.RequireCertPin = false
	snapshot.AllowedFingerprints = append(snapshot.AllowedFingerprints, "bb")

	fresh := GetUTLSConfig()
	if !fresh.RequireCertPin {
		t.Error("修改返回值不应影响全局配置的 RequireCertPin")
	}
	if len(fresh.AllowedFingerprints) != 1 {
		t.Errorf("AllowedFingerprints 被污染: %v", fresh.AllowedFingerprints)
	}
}

// 回归用例：旧实现写入 cfg.sni 但拨号时只读函数参数，SetUTLSSNI 实际无效。
func TestResolveSNIPriority(t *testing.T) {
	original := GetUTLSConfig().sni
	t.Cleanup(func() { SetUTLSSNI(original) })

	SetUTLSSNI("configured.example.com")

	if got := resolveSNI("explicit.example.com"); got != "explicit.example.com" {
		t.Errorf("显式参数应优先: got %q", got)
	}
	if got := resolveSNI(""); got != "configured.example.com" {
		t.Errorf("空参数应回退到全局配置: got %q", got)
	}

	SetUTLSSNI("")
	if got := resolveSNI(""); got != defaultSNI {
		t.Errorf("全局配置也为空时应回退到默认值: got %q", got)
	}
}

func TestSetUTLSSNI(t *testing.T) {
	original := GetUTLSConfig().sni
	t.Cleanup(func() { SetUTLSSNI(original) })

	SetUTLSSNI("example.com")
	if got := GetUTLSConfig().sni; got != "example.com" {
		t.Errorf("sni = %q, want %q", got, "example.com")
	}
}

func TestPinEnabled(t *testing.T) {
	enabled := security.NewCertificatePinVerifier([]string{"ff"}, true)

	tests := []struct {
		name string
		cfg  *UTLSConfig
		want bool
	}{
		{"默认关闭", &UTLSConfig{}, false},
		{"开启但无校验器", &UTLSConfig{RequireCertPin: true}, false},
		{"有校验器但未开启", &UTLSConfig{CertPinVerifier: enabled}, false},
		{"开启且有校验器", &UTLSConfig{RequireCertPin: true, CertPinVerifier: enabled}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := pinEnabled(tc.cfg); got != tc.want {
				t.Errorf("pinEnabled = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVerifyCertPin(t *testing.T) {
	// 未开启固定：空证书链也应通过。
	if err := verifyCertPin(&UTLSConfig{}, nil); err != nil {
		t.Errorf("未开启固定时不应报错: %v", err)
	}

	cfg := &UTLSConfig{
		RequireCertPin:  true,
		CertPinVerifier: security.NewCertificatePinVerifier([]string{"ff"}, true),
	}

	if err := verifyCertPin(cfg, nil); err == nil {
		t.Error("证书链为空时应报错")
	}

	cert := &x509.Certificate{Raw: []byte("not-the-pinned-cert")}
	if err := verifyCertPin(cfg, []*x509.Certificate{cert}); err == nil {
		t.Error("指纹不匹配时应报错")
	}
}

func TestParseCertificates(t *testing.T) {
	if _, err := parseCertificates([][]byte{{0x01, 0x02, 0x03}}); err == nil {
		t.Error("非法证书应解析失败")
	}

	certs, err := parseCertificates(nil)
	if err != nil {
		t.Errorf("空输入不应报错: %v", err)
	}
	if len(certs) != 0 {
		t.Errorf("空输入应返回空链, got %d 项", len(certs))
	}
}

// 端到端验证 uTLS 拨号链路：真实 TLS 服务端 + 指纹模拟 + 证书池校验。
func TestUTLSDialWebSocketEndToEnd(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("pong"))
	}))
	defer srv.Close()

	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())

	host, _, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("解析监听地址失败: %v", err)
	}

	originalHello := GetUTLSConfig().ClientHelloID
	originalSNI := GetUTLSConfig().sni
	t.Cleanup(func() {
		utlsCfgMu.Lock()
		utlsCfg.ClientHelloID = originalHello
		utlsCfg.sni = originalSNI
		utlsCfgMu.Unlock()
	})

	if err := SetUTLSFingerprint("golang"); err != nil {
		t.Fatalf("SetUTLSFingerprint: %v", err)
	}

	// 证书是为 127.0.0.1 签发的，SNI 必须与之匹配才能通过校验。
	url := "wss" + strings.TrimPrefix(srv.URL, "https")
	conn, _, err := UTLSDialWebSocket(url, nil, host, pool)
	if err != nil {
		t.Fatalf("UTLSDialWebSocket 失败: %v", err)
	}
	defer conn.Close()

	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("读取消息失败: %v", err)
	}
	if string(msg) != "pong" {
		t.Errorf("收到 %q, want %q", msg, "pong")
	}
}
