package tak

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

func TestCreateCSRPEM(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := createCSRPEM(key, "feeder-user")
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(csr)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		t.Fatalf("bad csr pem: %q", block)
	}
	req, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if req.Subject.CommonName != "feeder-user" {
		t.Fatalf("cn: %s", req.Subject.CommonName)
	}
}

func TestEnrollSigningFlow(t *testing.T) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test TAK CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathTLSConfig:
			_, _ = w.Write(caPEM)
		case pathSignClient:
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			csrPEM := []byte(r.FormValue("csr"))
			block, _ := pem.Decode(csrPEM)
			if block == nil {
				http.Error(w, "no csr", http.StatusBadRequest)
				return
			}
			csr, err := x509.ParseCertificateRequest(block.Bytes)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			leafTpl := &x509.Certificate{
				SerialNumber: big.NewInt(2),
				Subject:      csr.Subject,
				NotBefore:    time.Now().Add(-time.Hour),
				NotAfter:     time.Now().Add(48 * time.Hour),
				KeyUsage:     x509.KeyUsageDigitalSignature,
				ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
			}
			der, err := x509.CreateCertificate(rand.Reader, leafTpl, caTpl, csr.PublicKey, caKey)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	enrollClient := &http.Client{
		Timeout: srv.Client().Timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12},
		},
	}

	probe, err := http.NewRequest(http.MethodGet, srv.URL+pathTLSConfig, nil)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(probe.URL.Port())
	if err != nil {
		t.Fatal(err)
	}
	base := "https://" + probe.URL.Hostname() + ":" + strconv.Itoa(port)

	out := filepath.Join(t.TempDir(), "tak")
	if err := os.MkdirAll(out, 0700); err != nil {
		t.Fatal(err)
	}
	key, keyPEM, err := generateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	csrPEM, err := createCSRPEM(key, "user")
	if err != nil {
		t.Fatal(err)
	}

	caOut, err := fetchTruststore(enrollClient, base, "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	certPEM, err := signCSR(enrollClient, base, "user", "pass", csrPEM)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][]byte{caOut, certPEM, keyPEM} {
		if len(p) == 0 {
			t.Fatal("empty pem chunk")
		}
	}
	if certNotAfter(certPEM) == "" {
		t.Fatal("missing expiry")
	}
}

func TestImportP12Generated(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	p12, err := pkcs12.Encode(rand.Reader, key, cert, nil, "secret")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "tak")
	res, err := ImportP12(p12, "secret", out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(res.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("PRIVATE KEY")) {
		t.Fatalf("key pem: %s", data)
	}
}