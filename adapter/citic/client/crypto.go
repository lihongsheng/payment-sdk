package client

import (
	"bytes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/asn1"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"

	"github.com/tjfoc/gmsm/sm2"
	"github.com/tjfoc/gmsm/sm4"
	gmx509 "github.com/tjfoc/gmsm/x509"
)

// Cipher 持有商户签名/解密私钥及中信平台公钥，按官方 Java Demo 处理报文。
type Cipher struct {
	// signKey 为商户签名私钥。
	signKey *sm2.PrivateKey
	// decryptKey 为商户解密私钥，可与签名私钥共用。
	decryptKey *sm2.PrivateKey
	// publicKey 为固定配置的中信平台加密和验签公钥。
	publicKey *sm2.PublicKey
}

// NewCipher 支持 PEM、Base64 DER 证书以及中信工具导出的密码加密私钥。
func NewCipher(privateKey, password, decryptKey, decryptPassword, publicKey string) (*Cipher, error) {
	sk, err := parsePrivate(privateKey, password)
	if err != nil {
		return nil, fmt.Errorf("citic: signing private key: %w", err)
	}
	dk := sk
	if decryptKey != "" {
		dk, err = parsePrivate(decryptKey, decryptPassword)
		if err != nil {
			return nil, fmt.Errorf("citic: decryption private key: %w", err)
		}
	}
	pk, err := parsePublic(publicKey)
	if err != nil {
		return nil, fmt.Errorf("citic: platform public key: %w", err)
	}
	return &Cipher{sk, dk, pk}, nil
}

// sm4IV 为 Java Demo 指定的 ASCII 零字符 IV，不是十六个零字节。
const sm4IV = "0000000000000000"

// Seal 返回 Base64 密文、SM2 加密会话密钥和双层 Base64 的签名。
func (c *Cipher) Seal(plain []byte) (body, sessionKey, signature string, err error) {
	key := make([]byte, sm4.BlockSize)
	if _, err = rand.Read(key); err != nil {
		return
	}
	block, e := sm4.NewCipher(key)
	if e != nil {
		err = e
		return
	}
	padded := pad(plain, block.BlockSize())
	encrypted := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(sm4IV)).CryptBlocks(encrypted, padded)
	wrapped, e := sm2.EncryptAsn1(c.publicKey, key, rand.Reader)
	if e != nil {
		err = e
		return
	}
	sig, e := c.signKey.Sign(rand.Reader, plain, nil)
	if e != nil {
		err = e
		return
	}
	body = base64.StdEncoding.EncodeToString(encrypted)
	sessionKey = base64.StdEncoding.EncodeToString(wrapped)
	// CFCA p1SignMessage 本身返回 Base64 签名，Demo 再做一次 Base64。
	signature = base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString(sig)))
	return
}

// sm2Envelope 为 ASN.1 SM2 密文，解密前校验边界与曲线点，避免底层库处理畸形数据。
type sm2Envelope struct {
	// X、Y 为临时公钥坐标。
	X, Y *big.Int
	// Hash 为 SM3 完整性校验值。
	Hash []byte
	// Data 为会话密钥密文。
	Data []byte
}

// Open 解密并验签原始明文；任何验签或填充失败均不返回业务数据。
func (c *Cipher) Open(body, sessionKey, signature string) ([]byte, error) {
	encrypted, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, fmt.Errorf("citic: invalid encrypted body")
	}
	wrapped, err := base64.StdEncoding.DecodeString(sessionKey)
	if err != nil {
		return nil, fmt.Errorf("citic: invalid encrypted session key")
	}
	var env sm2Envelope
	rest, err := asn1.Unmarshal(wrapped, &env)
	if err != nil || len(rest) != 0 || env.X == nil || env.Y == nil || !sm2.P256Sm2().IsOnCurve(env.X, env.Y) || len(env.Hash) != 32 || len(env.Data) != sm4.BlockSize {
		return nil, fmt.Errorf("citic: malformed SM2 session key")
	}
	key, err := sm2.DecryptAsn1(c.decryptKey, wrapped)
	if err != nil {
		return nil, fmt.Errorf("citic: decrypt session key: %w", err)
	}
	block, err := sm4.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain, err := decryptCBC(block, []byte(sm4IV), encrypted)
	if err != nil {
		return nil, err
	}
	inner, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return nil, fmt.Errorf("citic: invalid signature encoding")
	}
	sig, err := base64.StdEncoding.DecodeString(string(inner))
	if err != nil {
		return nil, fmt.Errorf("citic: invalid inner signature encoding")
	}
	if !c.publicKey.Verify(plain, sig) {
		return nil, fmt.Errorf("citic: response signature verification failed")
	}
	return plain, nil
}

func pad(data []byte, size int) []byte {
	n := size - len(data)%size
	out := make([]byte, len(data)+n)
	copy(out, data)
	copy(out[len(data):], bytes.Repeat([]byte{byte(n)}, n))
	return out
}
func decryptCBC(block cipher.Block, iv, data []byte) ([]byte, error) {
	if len(data) == 0 || len(data)%block.BlockSize() != 0 {
		return nil, fmt.Errorf("citic: invalid CBC ciphertext length")
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	n := int(out[len(out)-1])
	if n < 1 || n > block.BlockSize() || n > len(out) || !bytes.Equal(out[len(out)-n:], bytes.Repeat([]byte{byte(n)}, n)) {
		return nil, fmt.Errorf("citic: invalid CBC padding or private key password")
	}
	return out[:len(out)-n], nil
}

func decodeKey(s string) ([]byte, string, error) {
	s = strings.TrimSpace(s)
	if b, _ := pem.Decode([]byte(s)); b != nil {
		return b.Bytes, b.Type, nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		return nil, "", fmt.Errorf("expected PEM or Base64 key")
	}
	return b, "", nil
}

func parsePublic(s string) (*sm2.PublicKey, error) {
	b, _, err := decodeKey(s)
	if err != nil {
		return nil, err
	}
	if cert, e := gmx509.ParseCertificate(b); e == nil {
		switch k := cert.PublicKey.(type) {
		case *sm2.PublicKey:
			if k.Curve != sm2.P256Sm2() {
				return nil, fmt.Errorf("not SM2")
			}
			return k, nil
		case *ecdsa.PublicKey:
			if k.Curve != sm2.P256Sm2() {
				return nil, fmt.Errorf("not SM2")
			}
			return &sm2.PublicKey{Curve: k.Curve, X: k.X, Y: k.Y}, nil
		}
	}
	if k, e := gmx509.ParseSm2PublicKey(b); e == nil && k.X != nil && k.Y != nil && k.Curve.IsOnCurve(k.X, k.Y) {
		return k, nil
	}
	// 官方 SM2.getPublicKey 返回未压缩的 04|X|Y 点。
	if len(b) == 65 {
		x, y := elliptic.Unmarshal(sm2.P256Sm2(), b)
		if x != nil {
			return &sm2.PublicKey{Curve: sm2.P256Sm2(), X: x, Y: y}, nil
		}
	}
	return nil, fmt.Errorf("unsupported SM2 certificate/public key")
}

func scalarPrivate(b []byte) (*sm2.PrivateKey, error) {
	if len(b) != 32 {
		return nil, fmt.Errorf("invalid SM2 scalar length")
	}
	d := new(big.Int).SetBytes(b)
	curve := sm2.P256Sm2()
	limit := new(big.Int).Sub(curve.Params().N, big.NewInt(1))
	if d.Sign() <= 0 || d.Cmp(limit) >= 0 {
		return nil, fmt.Errorf("invalid SM2 scalar")
	}
	x, y := curve.ScalarBaseMult(b)
	return &sm2.PrivateKey{PublicKey: sm2.PublicKey{Curve: curve, X: x, Y: y}, D: d}, nil
}
