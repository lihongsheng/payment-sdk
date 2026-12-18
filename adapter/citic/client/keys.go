package client

import (
	"bytes"
	"crypto/des"
	"crypto/md5"
	"crypto/sha1"
	"encoding/asn1"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"unicode/utf16"

	"github.com/tjfoc/gmsm/sm2"
	"github.com/tjfoc/gmsm/sm4"
	gmx509 "github.com/tjfoc/gmsm/x509"
	"golang.org/x/crypto/twofish"
)

func parsePrivate(s, password string) (*sm2.PrivateKey, error) {
	b, kind, err := decodeKey(s)
	if err != nil {
		return nil, err
	}
	if kind == "ENCRYPTED PRIVATE KEY" {
		return gmx509.ReadPrivateKeyFromPem(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: b}), []byte(password))
	}
	// 旧版中信工具格式：算法长度|SM2|8 字节盐|PBE 密文。
	if len(b) > 12 && bytes.Equal(b[:4], []byte{3, 'S', 'M', '2'}) {
		if password == "" {
			return nil, fmt.Errorf("private key password is required")
		}
		salt := b[4:12]
		ciphertext := b[12:]
		if len(utf16.Encode([]rune(password))) < 8 {
			block, e := twofish.NewCipher(pkcs12SHA1(password, salt, 1, 32))
			if e != nil {
				return nil, e
			}
			b, err = decryptCBC(block, pkcs12SHA1(password, salt, 2, 16), ciphertext)
		} else {
			// Java PBEWithMD5AndDES 使用 PBKDF1；此旧算法只允许 ASCII 密码。
			pass := []byte(password)
			for _, v := range pass {
				if v > 127 {
					return nil, fmt.Errorf("legacy PBE password must be ASCII")
				}
			}
			d := md5.Sum(append(append([]byte{}, pass...), salt...))
			for i := 1; i < 1000; i++ {
				d = md5.Sum(d[:])
			}
			block, e := des.NewCipher(d[:8])
			if e != nil {
				return nil, e
			}
			b, err = decryptCBC(block, d[8:], ciphertext)
		}
		if err != nil {
			return nil, err
		}
	} else if kind == "" && password != "" && len(b)%sm4.BlockSize == 0 && len(b) != 32 && len(b) != 96 {
		// 新版 SM2CrtUtil：MD5(UTF-8 密码) 派生 SM4 密钥，使用二进制零 IV。
		key := md5.Sum([]byte(password))
		block, e := sm4.NewCipher(key[:])
		if e != nil {
			return nil, e
		}
		b, err = decryptCBC(block, make([]byte, sm4.BlockSize), b)
		if err != nil {
			return nil, err
		}
	}
	if k, e := gmx509.ParsePKCS8UnecryptedPrivateKey(b); e == nil {
		return scalarPrivate(k.D.FillBytes(make([]byte, 32)))
	}
	if k, e := gmx509.ParseSm2PrivateKey(b); e == nil {
		return scalarPrivate(k.D.FillBytes(make([]byte, 32)))
	}
	// CFCA getDByBytesWithPublicKey 格式：D(32)|X(32)|Y(32)。
	if len(b) == 96 {
		k, e := scalarPrivate(b[:32])
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(k.X.FillBytes(make([]byte, 32)), b[32:64]) || !bytes.Equal(k.Y.FillBytes(make([]byte, 32)), b[64:]) {
			return nil, fmt.Errorf("SM2 private/public key mismatch")
		}
		return k, nil
	}
	if len(b) == 32 {
		return scalarPrivate(b)
	}
	// CFCA PKCS8 私钥可包含空曲线参数，使用其 ECPrivateKey 标量。
	var outer struct {
		Version   int
		Algorithm asn1.RawValue
		Key       []byte
	}
	if rest, e := asn1.Unmarshal(b, &outer); e == nil && len(rest) == 0 {
		var inner struct {
			Version int
			Key     []byte
			Rest    asn1.RawValue `asn1:"optional"`
		}
		if _, e = asn1.Unmarshal(outer.Key, &inner); e == nil {
			return scalarPrivate(inner.Key)
		}
	}
	return nil, fmt.Errorf("unsupported SM2 private key or incorrect password")
}

// pkcs12SHA1 实现旧版 Java PBEWithSHAAndTwofish-CBC 的 PKCS#12 派生规则。
// id=1 派生密钥，id=2 派生 IV；盐、迭代次数及 UTF-16BE 密码编码与官方工具一致。
func pkcs12SHA1(password string, salt []byte, id byte, size int) []byte {
	const blockSize = 64
	const iterations = 1000
	runes := utf16.Encode([]rune(password))
	pass := make([]byte, (len(runes)+1)*2)
	for i, r := range runes {
		binary.BigEndian.PutUint16(pass[i*2:], r)
	}
	repeat := func(b []byte) []byte {
		if len(b) == 0 {
			return nil
		}
		n := blockSize * ((len(b) + blockSize - 1) / blockSize)
		out := make([]byte, n)
		for i := range out {
			out[i] = b[i%len(b)]
		}
		return out
	}
	input := append(repeat(salt), repeat(pass)...)
	diversifier := bytes.Repeat([]byte{id}, blockSize)
	out := make([]byte, 0, size)
	for len(out) < size {
		a := sha1.Sum(append(append([]byte{}, diversifier...), input...))
		for i := 1; i < iterations; i++ {
			a = sha1.Sum(a[:])
		}
		out = append(out, a[:]...)
		for off := 0; off < len(input); off += blockSize {
			carry := 1
			for j := blockSize - 1; j >= 0; j-- {
				v := int(input[off+j]) + int(a[j%len(a)]) + carry
				input[off+j] = byte(v)
				carry = v >> 8
			}
		}
	}
	return out[:size]
}
