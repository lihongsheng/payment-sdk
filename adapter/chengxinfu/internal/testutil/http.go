// Package testutil 提供程心付适配器测试共用的本地加密 HTTP 服务，不访问支付平台。
package testutil

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
	"github.com/singer-stack-lab/payment-sdk/config"
)

// Reply 指定 mock 业务响应和公共应答码；Request 可检查解密后的实际请求。
type Reply struct {
	Result    model.Result                    // 解密后的业务响应。
	Code      string                          // 公共应答码，默认调用成功。
	EmptyData bool                            // 模拟处理中尚未返回业务数据。
	Request   func(string, map[string]string) // 校验接口路径及业务参数。
}

// New 创建隔离的 HTTP 服务，使用临时 RSA 密钥执行真实协议加解密。
func New(t *testing.T, reply Reply) config.Config {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	public := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))
	private := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	cipher, err := client.NewCipher(public, private)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		fail := func(err error) { t.Error(err); http.Error(w, "mock protocol error", 500) }
		var envelope model.Envelope
		body, err := io.ReadAll(req.Body)
		if err != nil {
			fail(err)
			return
		}
		if !strings.HasPrefix(string(body), "%7B") {
			t.Error("request must URL-encode the complete JSON envelope")
		}
		plainEnvelope, err := url.QueryUnescape(string(body))
		if err != nil {
			fail(err)
			return
		}
		if err := json.Unmarshal([]byte(plainEnvelope), &envelope); err != nil {
			fail(err)
			return
		}
		var encrypted string
		if err := json.Unmarshal(envelope.Data, &encrypted); err != nil {
			fail(err)
			return
		}
		plain, err := cipher.Decrypt(encrypted, envelope.Signature)
		if err != nil {
			fail(err)
			return
		}
		var values map[string]string
		if err := json.Unmarshal(plain, &values); err != nil {
			fail(err)
			return
		}
		if req.Method != http.MethodPost || req.Header.Get("Content-Type") != "text/plain;charset=UTF-8" {
			t.Error("incorrect HTTP method or content type")
		}
		if envelope.OrganizNo != "org1" || values["organiz_no"] != "org1" || values["mer_no"] != "mer1" {
			t.Error("incorrect merchant identifiers")
		}
		if reply.Request != nil {
			reply.Request(req.URL.Path, values)
		}
		code := reply.Code
		if code == "" {
			code = ce.ResponseCodeSuccess
		}
		response := model.Envelope{SerialNo: envelope.SerialNo, Code: code}
		if !reply.EmptyData {
			b, err := json.Marshal(reply.Result)
			if err != nil {
				fail(err)
				return
			}
			data, sig, err := cipher.Encrypt(b)
			if err != nil {
				fail(err)
				return
			}
			response.Data, err = json.Marshal(data)
			if err != nil {
				fail(err)
				return
			}
			response.Signature = sig
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return config.Config{ApiHost: server.URL, Cert: config.Cert{PublicKey: public, CertPrivateKey: private}, Extra: `{"organiz_no":"org1","mer_no":"mer1","mer_code":"code1","term_code":"term1"}`}
}
