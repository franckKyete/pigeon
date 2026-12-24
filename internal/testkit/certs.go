// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Certificate is a test server's certificate, as files.
type Certificate struct{ CertFile, KeyFile string }

// Load reads it for a server written in Go.
func (c Certificate) Load(t testing.TB) tls.Certificate {
	t.Helper()
	pair, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// Authority issues certificates for test servers.
type Authority struct {
	// File is what a program has to trust: SSL_CERT_FILE.
	File string

	t    testing.TB
	dir  string
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// NewAuthority makes one for a test.
func NewAuthority(t testing.TB) *Authority {
	t.Helper()
	a := &Authority{t: t, dir: t.TempDir()}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Pigeon test authority"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	a.key = newKey(t)
	a.cert, a.File = a.sign("authority", template, template, &a.key.PublicKey, a.key)
	return a
}

// Issue makes a certificate that the authority vouches for, for 127.0.0.1.
func (a *Authority) Issue() Certificate { return a.issue(serverTemplate()) }

// IssueExpired makes one that is no longer valid.
func (a *Authority) IssueExpired() Certificate {
	template := serverTemplate()
	template.NotAfter = time.Now().Add(-time.Minute)
	return a.issue(template)
}

// IssueFor makes one for another server than 127.0.0.1.
func (a *Authority) IssueFor(name string) Certificate {
	template := serverTemplate()
	template.IPAddresses, template.DNSNames = nil, []string{name}
	return a.issue(template)
}

func (a *Authority) issue(template *x509.Certificate) Certificate {
	key := newKey(a.t)
	_, file := a.sign("server", template, a.cert, &key.PublicKey, a.key)
	return Certificate{file, a.writeKey(key)}
}

// SelfSigned makes a certificate that nobody vouches for.
func SelfSigned(t testing.TB) Certificate {
	t.Helper()
	a := &Authority{t: t, dir: t.TempDir()}
	key := newKey(t)
	_, file := a.sign("self", serverTemplate(), serverTemplate(), &key.PublicKey, key)
	return Certificate{file, a.writeKey(key)}
}

func serverTemplate() *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "Pigeon test server"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(0, 1, 0),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
}

func newKey(t testing.TB) *ecdsa.PrivateKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (a *Authority) sign(name string, template, parent *x509.Certificate, public *ecdsa.PublicKey, by *ecdsa.PrivateKey) (*x509.Certificate, string) {
	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, by)
	if err != nil {
		a.t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		a.t.Fatal(err)
	}
	return cert, a.write(name+"-*.pem", "CERTIFICATE", der)
}

func (a *Authority) writeKey(key *ecdsa.PrivateKey) string {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		a.t.Fatal(err)
	}
	return a.write("key-*.pem", "PRIVATE KEY", der)
}

func (a *Authority) write(pattern, kind string, der []byte) string {
	f, err := os.CreateTemp(a.dir, pattern)
	if err != nil {
		a.t.Fatal(err)
	}
	defer f.Close()
	if err := pem.Encode(f, &pem.Block{Type: kind, Bytes: der}); err != nil {
		a.t.Fatal(err)
	}
	return filepath.Join(a.dir, filepath.Base(f.Name()))
}
