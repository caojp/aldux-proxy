package connection

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makeTestCert 生成一张自签名测试证书，返回证书对象与其 SHA256 指纹。
func makeTestCert(t *testing.T, cn string) (*x509.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	sum := sha256.Sum256(cert.Raw)
	return cert, hex.EncodeToString(sum[:])
}

func TestConnectionManager_CertPin(t *testing.T) {
	certA, fpA := makeTestCert(t, "node-a")
	certB, _ := makeTestCert(t, "node-b")

	// 正确指纹：校验通过
	cm := NewConnectionManager("t", false, "", []string{fpA}, true)
	tlsConfig, err := cm.createTLSConfig()
	require.NoError(t, err)
	require.NotNil(t, tlsConfig.VerifyPeerCertificate, "requirePin=true 时应设置指纹校验回调")
	err = tlsConfig.VerifyPeerCertificate([][]byte{certA.Raw}, nil)
	assert.NoError(t, err, "匹配指纹应通过")

	// 错误指纹：校验拒绝
	err = tlsConfig.VerifyPeerCertificate([][]byte{certB.Raw}, nil)
	assert.Error(t, err, "不匹配指纹应拒绝")
	assert.Contains(t, err.Error(), "certificate pinning failed")

	// 未配置指纹但 requirePin=true：构造时报错
	cm2 := NewConnectionManager("t", false, "", nil, true)
	_, err = cm2.createTLSConfig()
	assert.Error(t, err, "requirePin=true 但无指纹应报错")

	// requirePin=false：即使有指纹也不校验
	cm3 := NewConnectionManager("t", false, "", []string{fpA}, false)
	tlsConfig3, err := cm3.createTLSConfig()
	require.NoError(t, err)
	assert.Nil(t, tlsConfig3.VerifyPeerCertificate, "requirePin=false 时不应设置回调")

	// 空证书链：校验拒绝
	assert.Error(t, tlsConfig.VerifyPeerCertificate(nil, nil))
}
