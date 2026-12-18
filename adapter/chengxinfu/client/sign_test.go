package client

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
)

// TestNewCipherKeyFormats 用相同 RSA 密钥验证 PEM/DER 与 PKIX、PKCS#1、PKCS#8 格式的组合。
func TestNewCipherKeyFormats(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	publicFormats := []struct {
		name, label string
		der         []byte
	}{{"PKIX", "PUBLIC KEY", pkix}, {"PKCS1", "RSA PUBLIC KEY", x509.MarshalPKCS1PublicKey(&key.PublicKey)}}
	privateFormats := []struct {
		name, label string
		der         []byte
	}{{"PKCS8", "PRIVATE KEY", pkcs8}, {"PKCS1", "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key)}}
	for _, public := range publicFormats {
		for _, private := range privateFormats {
			for _, encoding := range []string{"PEM", "DER", "PEM-CRLF-BOM", "DER-whitespace"} {
				t.Run(public.name+"/"+private.name+"/"+encoding, func(t *testing.T) {
					encode := func(label string, der []byte) string {
						switch encoding {
						case "PEM":
							return string(pem.EncodeToMemory(&pem.Block{Type: label, Bytes: der}))
						case "PEM-CRLF-BOM":
							return " \t\r\n\ufeff" + strings.ReplaceAll(string(pem.EncodeToMemory(&pem.Block{Type: label, Bytes: der})), "\n", "\r\n") + " \t\r\n"
						case "DER-whitespace":
							s := base64.StdEncoding.EncodeToString(der)
							return "\n\t" + s[:40] + "\r\n " + s[40:] + "\n"
						default:
							return base64.StdEncoding.EncodeToString(der)
						}
					}
					cipher, err := NewCipher(encode(public.label, public.der), encode(private.label, private.der))
					if err != nil {
						t.Fatal(err)
					}
					if cipher.Public.N.Cmp(key.N) != 0 || cipher.Private.N.Cmp(key.N) != 0 {
						t.Fatal("parsed key differs from source")
					}
					plain := []byte(`{"order_title":"中文支付测试","order_amt":"0.01"}`)
					data, signature, err := cipher.Encrypt(plain)
					if err != nil {
						t.Fatal(err)
					}
					got, err := cipher.Decrypt(data, signature)
					if err != nil || !bytes.Equal(got, plain) {
						t.Fatalf("encrypt/decrypt failed: %v", err)
					}
				})
			}
		}
	}
}

// TestNewCipherRejectsInvalidKeys 确保缺失、损坏、非 RSA 和加密私钥不会被误认为有效配置。
func TestNewCipherRejectsInvalidKeys(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	public := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	private := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecPub, err := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	ecPriv, err := x509.MarshalPKCS8PrivateKey(ec)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, public, private string }{
		{"empty public", "", private}, {"empty private", public, " \r\n\t"},
		{"truncated public", "-----BEGIN PUBLIC KEY-----\nAAAA", private},
		{"truncated private", public, "-----BEGIN PRIVATE KEY-----\nAAAA"},
		{"invalid base64", "not-base64!", private},
		{"public instead of private", public, public},
		{"EC public", string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ecPub})), private},
		{"EC private", public, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecPriv}))},
		{"encrypted private", public, string(pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte("not a plain RSA key")}))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewCipher(tc.public, tc.private); err == nil {
				t.Fatal("invalid key accepted")
			}
		})
	}
}
