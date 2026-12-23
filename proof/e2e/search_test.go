package e2e

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"slices"
	"strings"
	"testing"
)

const (
	textWindow = 10
	hexWindow  = 16
	rawWindow  = 8
	bodyAt     = len("p2p_as_")
)

type search map[string]string

func (s search) add(name, secret string) {
	unique := secret
	if strings.HasPrefix(secret, "p2p_") {
		unique = secret[bodyAt:]
		raw, _ := base64.RawURLEncoding.DecodeString(unique)
		s.addBytes(name, raw)
	}
	s.addWindows(name, strings.ToLower(unique), textWindow)
	s.addBytes(name, []byte(unique))
}

func (s search) addBytes(name string, raw []byte) {
	s.addWindows(name, string(raw), rawWindow)
	s.addWindows(name, hex.EncodeToString(raw), hexWindow)
	for before := range 3 {
		text := base64.RawURLEncoding.EncodeToString(slices.Concat(make([]byte, before), raw))
		s.addWindows(name, strings.ToLower(text[before*2:len(text)-1]), textWindow)
	}
}

func (s search) addWindows(name, text string, size int) {
	for i := range len(text) - size + 1 {
		s[text[i:i+size]] = name
	}
}

func (s search) in(content []byte) []string {
	plain := strings.NewReplacer("+", "-", "/", "_").Replace(strings.ToLower(string(content)))
	var found []string
	for text, sizes := range map[string][]int{string(content): {rawWindow}, plain: {textWindow, hexWindow}} {
		for _, size := range sizes {
			for i := range max(0, len(text)-size+1) {
				if name, there := s[text[i:i+size]]; there && !slices.Contains(found, name) {
					found = append(found, name)
				}
			}
		}
	}
	return found
}

func TestSearchFindsEveryForm(t *testing.T) {
	const secret = "p2p_as_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU"
	s := search{}
	s.add("a secret", secret)
	raw, err := base64.RawURLEncoding.DecodeString(secret[bodyAt:])
	if err != nil {
		t.Fatal(err)
	}
	for name, form := range map[string]string{
		"the text":               secret,
		"capital letters":        strings.ToUpper(secret),
		"the first part":         secret[:bodyAt+textWindow],
		"the last part":          secret[len(secret)-textWindow:],
		"the bytes":              string(raw),
		"some of the bytes":      string(raw[5:20]),
		"hexadecimal":            hex.EncodeToString(raw),
		"hexadecimal of a text":  strings.ToUpper(hex.EncodeToString([]byte(secret))),
		"Base64 of the bytes":    base64.StdEncoding.EncodeToString(raw),
		"Base64 after one byte":  base64.StdEncoding.EncodeToString(append([]byte("x"), raw...)),
		"Base64 after two bytes": base64.StdEncoding.EncodeToString(append([]byte("xy"), raw...)),
		"Base64 of the text":     base64.StdEncoding.EncodeToString([]byte(secret)),
		"Base64 of user:text":    base64.StdEncoding.EncodeToString([]byte("user:" + secret)),
	} {
		if found := s.in(bytes.Join([][]byte{[]byte("before "), []byte(form), []byte(" after")}, nil)); len(found) != 1 {
			t.Errorf("the search does not find %s", name)
		}
	}
	if found := s.in([]byte("p2p_as_ and p2p_[hidden] and the digest of a pass")); len(found) != 0 {
		t.Errorf("the search finds %v in a text without a secret", found)
	}
}

func privateNumber(t *testing.T, file []byte) []byte {
	t.Helper()
	block, _ := pem.Decode(file)
	if block == nil {
		t.Fatal("a file with a private key has no PEM block")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	number, err := key.(*ecdsa.PrivateKey).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return number
}
