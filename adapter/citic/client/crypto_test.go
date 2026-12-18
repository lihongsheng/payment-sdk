package client

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/tjfoc/gmsm/sm2"
	gmx509 "github.com/tjfoc/gmsm/x509"
)

func TestJavaDemoInteroperability(t *testing.T) {
	// 固定报文由交付 Demo 自带的 cryppkg-1.14.jar / sadk-3.0.0.2.jar 生成。
	// 证书和私钥为本地临时生成，仅用于算法互通测试。
	b, e := os.ReadFile("testdata/java-sm2-fixture.json")
	if e != nil {
		t.Fatal(e)
	}
	var f map[string]string
	if e = json.Unmarshal(b, &f); e != nil {
		t.Fatal(e)
	}
	expected, e := base64.StdEncoding.DecodeString(f["plain"])
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ name, key, password string }{
		{"raw CFCA", f["private"], ""}, {"PKCS8", f["pkcs8"], ""},
		{"PEM PKCS8", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustBase64(t, f["pkcs8"])})), ""},
		{"PBE Twofish", f["private_short"], "111111"}, {"PBE DES", f["private_long"], "12345678"}, {"SM4 password", f["private_modern"], "123456"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, e := NewCipher(tc.key, tc.password, "", "", f["public"])
			if e != nil {
				t.Fatal(e)
			}
			out, e := c.Open(f["body"], f["session_key"], f["signature"])
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(out, expected) {
				t.Fatalf("Java plaintext mismatch: %s", out)
			}
		})
	}
	for _, k := range []string{"private_short", "private_long", "private_modern"} {
		if _, e := parsePrivate(f[k], "wrong-password"); e == nil {
			t.Fatalf("accepted wrong password for %s", k)
		}
	}
}
func mustBase64(t *testing.T, s string) []byte {
	t.Helper()
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestCipherRejectsTampering(t *testing.T) {
	k, e := sm2.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	sk, _ := gmx509.WritePrivateKeyToPem(k, nil)
	pk, _ := gmx509.WritePublicKeyToPem(&k.PublicKey)
	c, e := NewCipher(string(sk), "", "", "", string(pk))
	if e != nil {
		t.Fatal(e)
	}
	body, key, sig, e := c.Seal([]byte(`{"test":123}`))
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ name, b, k, s string }{
		{"missing body", "", key, sig}, {"missing key", body, "", sig}, {"missing signature", body, key, ""},
		{"bad key", body, base64.StdEncoding.EncodeToString([]byte{0x30, 0}), sig}, {"bad signature", body, key, base64.StdEncoding.EncodeToString([]byte("AAAA"))},
		{"bad body", base64.StdEncoding.EncodeToString(make([]byte, 16)), key, sig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := c.Open(tc.b, tc.k, tc.s); e == nil {
				t.Fatal("accepted invalid ciphertext/signature")
			}
		})
	}
	// 有效签名只能匹配原始明文，不能接受其他报文的签名。
	_, _, other, e := c.Seal([]byte(`{"test":124}`))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Open(body, key, other); e == nil {
		t.Fatal("accepted signature from different plaintext")
	}
}

func TestPrivateKeyFormatsAndValidation(t *testing.T) {
	k, e := sm2.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	for _, password := range [][]byte{nil, []byte("password123")} {
		b, e := gmx509.WritePrivateKeyToPem(k, password)
		if e != nil {
			t.Fatal(e)
		}
		out, e := parsePrivate(string(b), string(password))
		if e != nil {
			t.Fatal(e)
		}
		if out.D.Cmp(k.D) != 0 {
			t.Fatal("different private scalar")
		}
	}
	for _, s := range []string{"", "invalid", base64.StdEncoding.EncodeToString(make([]byte, 32)), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{255}, 32))} {
		if _, e := parsePrivate(s, ""); e == nil {
			t.Fatal("invalid key accepted")
		}
	}
}

func TestPlatformCertificateFormats(t *testing.T) {
	key, e := sm2.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	template := &gmx509.Certificate{SerialNumber: big.NewInt(123), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), SignatureAlgorithm: gmx509.SM2WithSM3}
	cert, e := gmx509.CreateCertificateToPem(template, template, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	block, _ := pem.Decode(cert)
	for _, value := range []string{string(cert), base64.StdEncoding.EncodeToString(block.Bytes)} {
		out, e := parsePublic(value)
		if e != nil {
			t.Fatal(e)
		}
		if out.X.Cmp(key.X) != 0 || out.Y.Cmp(key.Y) != 0 {
			t.Fatal("wrong certificate public key")
		}
	}
	for _, value := range []string{"invalid", base64.StdEncoding.EncodeToString(make([]byte, 65))} {
		if _, e := parsePublic(value); e == nil {
			t.Fatal("invalid public key accepted")
		}
	}
}

func TestDistinctSigningAndDecryptionKeys(t *testing.T) {
	makeKey := func() (string, string) {
		k, e := sm2.GenerateKey(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		sk, _ := gmx509.WritePrivateKeyToPem(k, nil)
		pk, _ := gmx509.WritePublicKeyToPem(&k.PublicKey)
		return string(sk), string(pk)
	}
	signingSK, signingPK := makeKey()
	decryptSK, decryptPK := makeKey()
	bankSK, bankPK := makeKey()
	merchant, e := NewCipher(signingSK, "", decryptSK, "", bankPK)
	if e != nil {
		t.Fatal(e)
	}
	bankReceiver, e := NewCipher(bankSK, "", "", "", signingPK)
	if e != nil {
		t.Fatal(e)
	}
	body, key, sig, e := merchant.Seal([]byte("request"))
	if e != nil {
		t.Fatal(e)
	}
	out, e := bankReceiver.Open(body, key, sig)
	if e != nil || string(out) != "request" {
		t.Fatalf("merchant signature: %s %v", out, e)
	}
	bankSender, e := NewCipher(bankSK, "", "", "", decryptPK)
	if e != nil {
		t.Fatal(e)
	}
	body, key, sig, e = bankSender.Seal([]byte("response"))
	if e != nil {
		t.Fatal(e)
	}
	out, e = merchant.Open(body, key, sig)
	if e != nil || string(out) != "response" {
		t.Fatalf("merchant decryption: %s %v", out, e)
	}
}
