package lab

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
	"time"
)

type Authority struct {
	Roots *x509.CertPool
	File  string

	lab         *Lab
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

type Pair struct {
	Certificate, Key string
}

func (l *Lab) NewAuthority(name string) *Authority {
	return newAuthority(l, name)
}

func newAuthority(l *Lab, name string) *Authority {
	a := &Authority{lab: l, Roots: x509.NewCertPool()}
	form := &x509.Certificate{
		Subject: pkix.Name{CommonName: name}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
	}
	a.key = l.newKey()
	a.certificate = l.sign(form, form, a.key, a.key)
	a.Roots.AddCert(a.certificate)
	a.File = l.Write(name+".crt", pemText("CERTIFICATE", a.certificate.Raw))
	return a
}

func (a *Authority) Issue(name, address string, from, until time.Time) Pair {
	key := a.lab.newKey()
	certificate := a.lab.sign(&x509.Certificate{
		Subject: pkix.Name{CommonName: name}, IPAddresses: []net.IP{net.ParseIP(address)},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		NotBefore: from, NotAfter: until,
	}, a.certificate, key, a.key)
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	a.lab.must(err)
	return Pair{
		Certificate: a.lab.Write(name+".crt", pemText("CERTIFICATE", certificate.Raw)),
		Key:         a.lab.Write(name+".key", pemText("PRIVATE KEY", raw)),
	}
}

func (a *Authority) issueToday(name, address string) Pair {
	return a.Issue(name, address, time.Now().Add(-time.Hour), time.Now().Add(23*time.Hour))
}

func (a *Authority) serverConfig(name, address string) *tls.Config {
	pair := a.issueToday(name, address)
	certificate, err := tls.LoadX509KeyPair(pair.Certificate, pair.Key)
	a.lab.must(err)
	return &tls.Config{Certificates: []tls.Certificate{certificate}}
}

func (l *Lab) newKey() *ecdsa.PrivateKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	l.must(err)
	return key
}

func (l *Lab) sign(form, parent *x509.Certificate, key, signer *ecdsa.PrivateKey) *x509.Certificate {
	form.SerialNumber = big.NewInt(time.Now().UnixNano())
	raw, err := x509.CreateCertificate(rand.Reader, form, parent, key.Public(), signer)
	l.must(err)
	certificate, err := x509.ParseCertificate(raw)
	l.must(err)
	return certificate
}

func pemText(kind string, raw []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw}))
}
