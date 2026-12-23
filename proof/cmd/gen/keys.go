package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/credential"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

func makeKeys(folder string) {
	check(os.MkdirAll(folder, 0o755))
	put := func(name, content string) { check(os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600)) }
	authority, authorityKey := certificate(nil, nil)
	node, nodeKey := certificate(authority, authorityKey)
	put("ca.crt", block("CERTIFICATE", authority.Raw))
	put("server.crt", block("CERTIFICATE", node.Raw))
	put("server.key", privateKey(nodeKey))
	bundleKey := newKey()
	public, err := x509.MarshalPKIXPublicKey(&bundleKey.PublicKey)
	check(err)
	put("opa-signing.key", privateKey(bundleKey))
	put("opa-signing.pub", block("PUBLIC KEY", public))
	signing, checkKey := credential.NewSigningKey(sha256.Sum256([]byte("speed signing key")))
	put("node-signing.key", signing+"\n")
	put("node-check.key", checkKey+"\n")
	put("node-storage.yml", "access_key_id: speed\nsecret_access_key: speed\n")
}

func newKey() *ecdsa.PrivateKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(err)
	return key
}

func privateKey(key *ecdsa.PrivateKey) string {
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	check(err)
	return block("PRIVATE KEY", raw)
}

func block(kind string, raw []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw}))
}

func certificate(issuer *x509.Certificate, issuerKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	key := newKey()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "speed"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		DNSNames:     []string{"localhost"},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if issuer == nil {
		template.Subject.CommonName = "speed authority"
		template.IsCA, template.BasicConstraintsValid = true, true
		template.KeyUsage |= x509.KeyUsageCertSign
		issuer, issuerKey = template, key
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, issuer, &key.PublicKey, issuerKey)
	check(err)
	made, err := x509.ParseCertificate(raw)
	check(err)
	return made, key
}

func newApp(id string) question.App {
	secret := credential.New(credential.AppSecret, sha256.Sum256([]byte("speed "+id)))
	pass, err := secret.Derive(credential.AppPass)
	check(err)
	digest := pass.Digest()
	return question.App{App: id, Pass: pass.Reveal(), Digest: hex.EncodeToString(digest[:])}
}
