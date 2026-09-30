package security

import (
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"strings"
)

type CertificatePinVerifier struct {
	allowedFingerprints []string
	requirePin          bool
}

func NewCertificatePinVerifier(allowedFingerprints []string, requirePin bool) *CertificatePinVerifier {
	return &CertificatePinVerifier{
		allowedFingerprints: allowedFingerprints,
		requirePin:          requirePin,
	}
}

func (v *CertificatePinVerifier) VerifyCertificate(chain []*x509.Certificate) error {
	if !v.requirePin || len(v.allowedFingerprints) == 0 {
		return nil
	}

	if len(chain) == 0 {
		return fmt.Errorf("证书链为空")
	}

	leafCert := chain[0]
	fingerprint := computeFingerprint(leafCert)

	for _, allowed := range v.allowedFingerprints {
		if strings.EqualFold(strings.TrimSpace(allowed), fingerprint) {
			return nil
		}
	}

	return fmt.Errorf("证书指纹验证失败: 期望 %v, 实际 %s", v.allowedFingerprints, fingerprint)
}

func (v *CertificatePinVerifier) GetFingerprint(cert *x509.Certificate) string {
	return computeFingerprint(cert)
}

func computeFingerprint(cert *x509.Certificate) string {
	hash := sha256.Sum256(cert.Raw)
	return fmt.Sprintf("%x", hash)
}

func (v *CertificatePinVerifier) SetFingerprints(fingerprints []string) {
	v.allowedFingerprints = fingerprints
}

func (v *CertificatePinVerifier) EnablePin(enable bool) {
	v.requirePin = enable
}
