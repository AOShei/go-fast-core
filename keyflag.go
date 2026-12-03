package gofastcore

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// KeyFlag is the shared -key flag of the commands: each use reads the
// private keys in a file, for Options.Keys.
type KeyFlag struct {
	keys  []crypto.Decrypter
	files []string
}

// AddKeyFlag defines -key on fs and returns it.
func AddKeyFlag(fs *flag.FlagSet) *KeyFlag {
	k := &KeyFlag{}
	fs.Var(k, "key", "file of a private key (RSA; PEM or DER, PKCS #1 or #8) for a file encrypted for its certificate, and for encrypted files embedded in it; may be given more than once")
	return k
}

// Keys returns the keys read, for Options.Keys; nil for none.
func (k *KeyFlag) Keys() []crypto.Decrypter { return k.keys }

func (k *KeyFlag) String() string {
	if k == nil {
		return ""
	}
	return strings.Join(k.files, ",")
}

// Set reads the keys in the file path.
func (k *KeyFlag) Set(path string) error {
	found, err := ReadKeyFile(path)
	if err != nil {
		return err
	}
	k.keys = append(k.keys, found...)
	k.files = append(k.files, path)
	return nil
}

// MaxKeyFile bounds the size of a key file. An RSA key of 16,384 bits is
// about 12 KB in PEM.
const MaxKeyFile = 1 << 20

// ReadKeyFile reads the RSA private keys in a file: PEM, with any number
// of keys and other blocks (certificates are passed over), or one key in
// DER. Keys are PKCS #1 or PKCS #8. What the file holds is never put in an
// error.
func ReadKeyFile(path string) ([]crypto.Decrypter, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxKeyFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxKeyFile {
		return nil, fmt.Errorf("%s: more than %d bytes, too large for a key file", path, MaxKeyFile)
	}
	var keys []crypto.Decrypter
	rest, pemFile := data, false
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		pemFile = true
		var key any
		switch block.Type {
		case "RSA PRIVATE KEY":
			key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		case "PRIVATE KEY":
			key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		case "ENCRYPTED PRIVATE KEY":
			return nil, fmt.Errorf("%s: the private key is encrypted, which is not read", path)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: a %s block that is not a readable key", path, block.Type)
		}
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("%s: a %s that is not an RSA key; only RSA keys open files encrypted for a certificate", path, strings.ToLower(block.Type))
		}
		keys = append(keys, rsaKey)
	}
	if !pemFile {
		key, err := x509.ParsePKCS8PrivateKey(data)
		if err != nil {
			key, err = x509.ParsePKCS1PrivateKey(data)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: neither PEM nor a private key in DER (PKCS #1 or #8)", path)
		}
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("%s: not an RSA key; only RSA keys open files encrypted for a certificate", path)
		}
		keys = append(keys, rsaKey)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%s: no private key in it", path)
	}
	return keys, nil
}
