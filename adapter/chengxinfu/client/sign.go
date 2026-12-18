package client

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Cipher 保存平台公钥和机构私钥，分别用于请求加密和响应解密。
type Cipher struct {
	// Public 程心付平台 RSA 公钥，用于加密请求的随机 AES 密钥。
	Public *rsa.PublicKey
	// Private 机构 RSA 私钥，用于解密响应中的随机 AES 密钥。
	Private *rsa.PrivateKey
}

// keyBytes 兼容带 BEGIN/END 标记的 PEM 和纯 Base64 DER，容忍配置首尾空白及 UTF-8 BOM。
func keyBytes(s string) ([]byte, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\ufeff"))
	if s == "" {
		return nil, errors.New("chengxinfu: RSA key is empty")
	}
	if b, _ := pem.Decode([]byte(s)); b != nil {
		return b.Bytes, nil
	}
	if strings.Contains(s, "-----BEGIN ") {
		return nil, errors.New("chengxinfu: malformed PEM key")
	}
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
}

// NewCipher 加载至少 2048 位 RSA 密钥，支持纯 Base64 DER 或以下 PEM 格式：
// PUBLIC KEY（PKIX）、RSA PUBLIC KEY（PKCS#1）、PRIVATE KEY（PKCS#8）、RSA PRIVATE KEY（PKCS#1）。
// 仅接受未加密的私钥；加密私钥需要调用方先解密。
func NewCipher(public, private string) (*Cipher, error) {
	b, e := keyBytes(public)
	if e != nil {
		return nil, e
	}
	var pub *rsa.PublicKey
	if k, e := x509.ParsePKIXPublicKey(b); e == nil {
		pub, _ = k.(*rsa.PublicKey)
	} else {
		pub, _ = x509.ParsePKCS1PublicKey(b)
	}
	if pub == nil || pub.N.BitLen() < 2048 {
		return nil, errors.New("chengxinfu: RSA public key must be at least 2048 bits")
	}
	b, e = keyBytes(private)
	if e != nil {
		return nil, e
	}
	var priv *rsa.PrivateKey
	if k, e := x509.ParsePKCS8PrivateKey(b); e == nil {
		priv, _ = k.(*rsa.PrivateKey)
	} else {
		priv, _ = x509.ParsePKCS1PrivateKey(b)
	}
	if priv == nil || priv.N.BitLen() < 2048 {
		return nil, errors.New("chengxinfu: invalid RSA private key")
	}
	return &Cipher{pub, priv}, nil
}

// Encrypt 为每次请求生成独立的 16 位字母数字 AES 密钥，以 ECB 模式加密业务 JSON 并按块长填充；signature 存放 RSA 加密后的 AES 密钥。
func (c *Cipher) Encrypt(data []byte) (string, string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	key := make([]byte, 16)
	for i := range key {
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if e != nil {
			return "", "", e
		}
		key[i] = alphabet[n.Int64()]
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return "", "", e
	}
	pad := aes.BlockSize - len(data)%aes.BlockSize
	plain := append(append([]byte{}, data...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(plain))
	for i := 0; i < len(out); i += aes.BlockSize {
		block.Encrypt(out[i:i+aes.BlockSize], plain[i:i+aes.BlockSize])
	}
	enc, e := rsa.EncryptPKCS1v15(rand.Reader, c.Public, key)
	if e != nil {
		return "", "", e
	}
	return base64.StdEncoding.EncodeToString(out), base64.StdEncoding.EncodeToString(enc), nil
}

// Decrypt 使用机构私钥还原 AES 密钥，再解密业务数据并校验密文块长和填充。
func (c *Cipher) Decrypt(data, signature string) ([]byte, error) {
	sig, e := base64.StdEncoding.DecodeString(signature)
	if e != nil {
		return nil, e
	}
	key, e := rsa.DecryptPKCS1v15(rand.Reader, c.Private, sig)
	if e != nil {
		return nil, errors.New("chengxinfu: invalid encrypted key")
	}
	if len(key) != 16 {
		return nil, errors.New("chengxinfu: invalid AES key length")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	b, e := base64.StdEncoding.DecodeString(data)
	if e != nil {
		return nil, e
	}
	if len(b) == 0 || len(b)%aes.BlockSize != 0 {
		return nil, errors.New("chengxinfu: invalid ciphertext length")
	}
	out := make([]byte, len(b))
	for i := 0; i < len(b); i += aes.BlockSize {
		block.Decrypt(out[i:i+aes.BlockSize], b[i:i+aes.BlockSize])
	}
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || !bytes.Equal(out[len(out)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, errors.New("chengxinfu: invalid padding")
	}
	return out[:len(out)-pad], nil
}

// CallbackSign 排除 sign 和空值，按字段名 ASCII 排序拼接 key=value，追加 &key=专用密钥后计算 UTF-8 字节的 MD5 大写值。
func CallbackSign(values map[string]string, key string) string {
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if k != "sign" && v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+values[k])
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + "&key=" + key))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// VerifyCallback 用回调专用密钥验签，以恒定时间比较签名；回调 sign 与报文 signature 的算法不同。
func VerifyCallback(values map[string]string, key string) error {
	if key == "" || subtle.ConstantTimeCompare([]byte(values["sign"]), []byte(CallbackSign(values, key))) != 1 {
		return fmt.Errorf("chengxinfu: invalid callback signature")
	}
	return nil
}
