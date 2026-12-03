package gofastcore

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// -key reads RSA keys in PEM (PKCS #1 and #8, among certificates) and in
// DER, from as many files as it is given; anything else is refused with
// a message that names the file and never shows what it holds.
func TestKeyFlag(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(key)
	pkcs1 := x509.MarshalPKCS1PrivateKey(key)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ec8, _ := x509.MarshalPKCS8PrivateKey(ec)
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	block := func(typ string, b []byte) []byte { return pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: b}) }
	both := write("both.pem", append(append(block("CERTIFICATE", []byte("not read")), block("RSA PRIVATE KEY", pkcs1)...), block("PRIVATE KEY", pkcs8)...))
	der := write("one.der", pkcs8)

	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	k := AddKeyFlag(fs)
	if err := fs.Parse([]string{"-key", both, "-key", der}); err != nil {
		t.Fatal(err)
	}
	if len(k.Keys()) != 3 || k.String() != both+","+der {
		t.Errorf("%d keys from %q", len(k.Keys()), k.String())
	}

	secret := "SECRET-CONTENT"
	for name, data := range map[string][]byte{
		"certs.pem":     block("CERTIFICATE", []byte(secret)),
		"encrypted.pem": block("ENCRYPTED PRIVATE KEY", []byte(secret)),
		"ec.pem":        block("PRIVATE KEY", ec8),
		"ec.der":        ec8,
		"broken.pem":    block("RSA PRIVATE KEY", []byte(secret)),
		"text.txt":      []byte(secret),
		"large.pem":     []byte(strings.Repeat("x", MaxKeyFile+1)),
	} {
		_, err := ReadKeyFile(write(name, data))
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ReadKeyFile(filepath.Join(dir, "missing.pem")); err == nil {
		t.Error("a missing file is read")
	}
}
