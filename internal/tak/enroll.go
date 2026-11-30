package tak

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// EnrollResult holds paths and metadata after enrollment or P12 import.
type EnrollResult struct {
	CertFile   string `json:"cert_file"`
	KeyFile    string `json:"key_file"`
	CAFile     string `json:"ca_file"`
	EnrolledAt string `json:"enrolled_at,omitempty"`
	CertExpiry string `json:"cert_expiry,omitempty"`
}

// DefaultCertDir is the conventional feeder TAK cert directory.
func DefaultCertDir(dataDir string) string {
	if dataDir == "" {
		dataDir = "/var/lib/meshrelay-feeder"
	}
	return filepath.Join(dataDir, "tak")
}

// Marti enrollment endpoints used by ATAK / iTAK / TAK Server certificate enrollment.
// HTTPS with Basic auth; enrollment listener is commonly :8446 (separate from CoT :8089).
const (
	pathTLSConfig     = "/Marti/api/tls/config"
	pathSignClient    = "/Marti/api/tls/signClient"
	pathSignClientAlt = "/Marti/api/tls/sign"
)

// EnrollHTTP is the subset of http.Client used during enrollment (mockable in tests).
type EnrollHTTP interface {
	Do(*http.Request) (*http.Response, error)
}

// Enroll generates a key + CSR, fetches trust material, and requests a signed client cert.
// Enrollment uses InsecureSkipVerify because the server cert may chain only after ca.pem is known.
func Enroll(host string, port int, username, password, outDir string) (EnrollResult, error) {
	return EnrollWithClient(host, port, username, password, outDir, nil)
}

// EnrollWithClient is Enroll using a custom HTTP client (tests).
func EnrollWithClient(host string, port int, username, password, outDir string, client EnrollHTTP) (EnrollResult, error) {
	if host == "" {
		return EnrollResult{}, errors.New("host is required")
	}
	if username == "" || password == "" {
		return EnrollResult{}, errors.New("username and password are required")
	}
	if port == 0 {
		port = 8446
	}
	if err := os.MkdirAll(outDir, 0700); err != nil {
		return EnrollResult{}, fmt.Errorf("create cert dir: %w", err)
	}

	key, keyPEM, err := generateKeyPEM()
	if err != nil {
		return EnrollResult{}, err
	}
	csrPEM, err := createCSRPEM(key, username)
	if err != nil {
		return EnrollResult{}, err
	}

	keyPath := filepath.Join(outDir, "key.pem")
	if err := writeFile0600(keyPath, keyPEM); err != nil {
		return EnrollResult{}, err
	}

	if client == nil {
		client = newEnrollHTTPClient()
	}
	base := fmt.Sprintf("https://%s:%d", host, port)

	caPEM, err := fetchTruststore(client, base, username, password)
	if err != nil {
		return EnrollResult{}, fmt.Errorf("%w — upload a client cert via POST /api/tak/import or place cert.pem/key.pem/ca.pem manually", err)
	}
	caPath := filepath.Join(outDir, "ca.pem")
	if err := writeFile0600(caPath, caPEM); err != nil {
		return EnrollResult{}, err
	}

	certPEM, err := signCSR(client, base, username, password, csrPEM)
	if err != nil {
		return EnrollResult{}, err
	}
	certPath := filepath.Join(outDir, "cert.pem")
	if err := writeFile0600(certPath, certPEM); err != nil {
		return EnrollResult{}, err
	}

	res := EnrollResult{
		CertFile:   certPath,
		KeyFile:    keyPath,
		CAFile:     caPath,
		EnrolledAt: time.Now().UTC().Format(time.RFC3339),
	}
	if exp := certNotAfter(certPEM); exp != "" {
		res.CertExpiry = exp
	}
	return res, nil
}

// ImportP12 decodes a PKCS#12 bundle and writes cert.pem, key.pem, and ca.pem under outDir.
func ImportP12(p12PathOrBytes any, password, outDir string) (EnrollResult, error) {
	var raw []byte
	switch v := p12PathOrBytes.(type) {
	case string:
		b, err := os.ReadFile(v)
		if err != nil {
			return EnrollResult{}, fmt.Errorf("read p12: %w", err)
		}
		raw = b
	case []byte:
		raw = v
	default:
		return EnrollResult{}, errors.New("p12 must be file path or bytes")
	}
	if err := os.MkdirAll(outDir, 0700); err != nil {
		return EnrollResult{}, fmt.Errorf("create cert dir: %w", err)
	}

	key, cert, caCerts, err := pkcs12.DecodeChain(raw, password)
	if err != nil {
		key, cert, err = pkcs12.Decode(raw, password)
		if err != nil {
			return EnrollResult{}, fmt.Errorf("decode p12: %w", err)
		}
		caCerts = nil
	}

	keyPEM, err := marshalPrivateKey(key)
	if err != nil {
		return EnrollResult{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	var caBuf bytes.Buffer
	for _, c := range caCerts {
		_ = pem.Encode(&caBuf, &pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
	}
	if caBuf.Len() == 0 {
		caBuf.WriteString("# no CA certs in bundle\n")
	}

	keyPath := filepath.Join(outDir, "key.pem")
	certPath := filepath.Join(outDir, "cert.pem")
	caPath := filepath.Join(outDir, "ca.pem")
	for path, data := range map[string][]byte{keyPath: keyPEM, certPath: certPEM, caPath: caBuf.Bytes()} {
		if err := writeFile0600(path, data); err != nil {
			return EnrollResult{}, err
		}
	}

	return EnrollResult{
		CertFile:   certPath,
		KeyFile:    keyPath,
		CAFile:     caPath,
		EnrolledAt: time.Now().UTC().Format(time.RFC3339),
		CertExpiry: cert.NotAfter.UTC().Format(time.RFC3339),
	}, nil
}

func newEnrollHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   2 * time.Minute,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}},
	}
}

func enrollDo(client EnrollHTTP, method, rawURL, user, pass string, body io.Reader, contentType string) ([]byte, int, error) {
	req, err := http.NewRequest(method, rawURL, body)
	if err != nil {
		return nil, 0, err
	}
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return data, resp.StatusCode, fmt.Errorf("%s %s: HTTP %d", method, rawURL, resp.StatusCode)
	}
	return data, resp.StatusCode, nil
}

func fetchTruststore(client EnrollHTTP, base, user, pass string) ([]byte, error) {
	urls := []string{base + pathTLSConfig, base + "/Marti/api/tls"}
	var lastErr error
	for _, u := range urls {
		data, _, err := enrollDo(client, http.MethodGet, u, user, pass, nil, "")
		if err == nil && len(data) > 0 {
			return normalizePEM(data), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("empty truststore response")
	}
	return nil, fmt.Errorf("fetch TAK truststore from %s: %w", base+pathTLSConfig, lastErr)
}

func signCSR(client EnrollHTTP, base, user, pass string, csrPEM []byte) ([]byte, error) {
	form := url.Values{}
	form.Set("csr", string(csrPEM))

	paths := []string{pathSignClient, pathSignClientAlt}
	var lastErr error
	for _, p := range paths {
		body := strings.NewReader(form.Encode())
		u := base + p
		data, _, err := enrollDo(client, http.MethodPost, u, user, pass, body, "application/x-www-form-urlencoded")
		if err == nil && len(data) > 0 {
			return normalizePEM(data), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("empty certificate response")
	}
	return nil, fmt.Errorf("sign client CSR at %s: %w", base+pathSignClient, lastErr)
}

func generateKeyPEM() (*ecdsa.PrivateKey, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate key: %w", err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
}

func createCSRPEM(key *ecdsa.PrivateKey, username string) ([]byte, error) {
	tpl := x509.CertificateRequest{Subject: pkix.Name{CommonName: username}}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &tpl, key)
	if err != nil {
		return nil, fmt.Errorf("create CSR: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER}), nil
}

func marshalPrivateKey(key interface{}) ([]byte, error) {
	switch k := key.(type) {
	case *ecdsa.PrivateKey:
		der, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			return nil, err
		}
		return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
	default:
		return nil, fmt.Errorf("unsupported private key type %T", key)
	}
}

func normalizePEM(data []byte) []byte {
	trim := bytes.TrimSpace(data)
	if bytes.HasPrefix(trim, []byte("-----BEGIN")) {
		return trim
	}
	if dec, err := base64.StdEncoding.DecodeString(string(trim)); err == nil && len(dec) > 0 {
		if p, _ := pem.Decode(dec); p != nil {
			return pem.EncodeToMemory(p)
		}
	}
	return trim
}

func writeFile0600(path string, data []byte) error {
	return os.WriteFile(path, data, 0600)
}

func certNotAfter(certPEM []byte) string {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return ""
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return ""
	}
	return c.NotAfter.UTC().Format(time.RFC3339)
}