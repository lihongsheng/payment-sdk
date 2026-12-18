// Package testutil 提供本地国密网关，不向中信银行或其他外部地址发送测试请求。
package testutil

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/singer-stack-lab/payment-sdk/adapter/citic/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/config"
	"github.com/tjfoc/gmsm/sm2"
	gmx509 "github.com/tjfoc/gmsm/x509"
)

// Gateway 为具有独立银行和商户密钥的 HTTP 模拟网关。
type Gateway struct {
	// Config 为客户端使用的商户配置。
	Config config.Config
	// Bank 为银行侧加解密及签名组件。
	Bank *client.Cipher
	// Server 为本地 HTTP 服务。
	Server *httptest.Server
}

// Keys 生成临时 SM2 PEM 密钥，不依赖外部证书或仓库中的真实商户凭证。
func Keys(t *testing.T) (string, string) {
	t.Helper()
	k, e := sm2.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	sk, e := gmx509.WritePrivateKeyToPem(k, nil)
	if e != nil {
		t.Fatal(e)
	}
	pk, e := gmx509.WritePublicKeyToPem(&k.PublicKey)
	if e != nil {
		t.Fatal(e)
	}
	return string(sk), string(pk)
}

// New 建立完整加密协议的本地网关，handler 返回收单业务 data。
func New(t *testing.T, handler func(*http.Request, map[string]any) any) *Gateway {
	t.Helper()
	merchantSK, merchantPK := Keys(t)
	bankSK, bankPK := Keys(t)
	bank, e := client.NewCipher(bankSK, "", "", "", merchantPK)
	if e != nil {
		t.Fatal(e)
	}
	direct := false
	extra := ce.Extra{UseProxy: &direct, MerchantNo: "123456", TerminalID: "A0000001", AppVersion: "1.000000"}
	b, _ := json.Marshal(extra)
	g := &Gateway{Config: config.Config{MchID: "711101000000001", AppID: "wx-test", Cert: config.Cert{CertPrivateKey: merchantSK, PublicKey: bankPK, CertificateSerialNumber: "merchant-cert", PublicKeyID: "bank-cert"}, Extra: string(b)}, Bank: bank}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type %s", r.Header.Get("Content-Type"))
		}
		for k, v := range map[string]string{ce.HeaderMerchantNo: "123456", ce.HeaderSignCertNo: "merchant-cert", ce.HeaderEncryptCertNo: "merchant-cert", ce.HeaderCiticCertNo: "bank-cert", ce.HeaderVersion: ce.DefaultVersion} {
			if r.Header.Get(k) != v {
				t.Errorf("header %s=%s", k, r.Header.Get(k))
			}
		}
		if ts, e := time.Parse("2006-01-02-15.04.05.000000", r.Header.Get(ce.HeaderTimestamp)); e != nil || ts.Nanosecond() >= int(time.Millisecond) {
			t.Errorf("invalid Java tranTmpt: %q", r.Header.Get(ce.HeaderTimestamp))
		}
		raw, e := io.ReadAll(r.Body)
		if e != nil {
			t.Error(e)
			w.WriteHeader(500)
			return
		}
		plain, e := bank.Open(string(raw), r.Header.Get(ce.HeaderSessionKey), r.Header.Get(ce.HeaderSignature))
		if e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		var in map[string]any
		if e = json.Unmarshal(plain, &in); e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		serial := r.Header.Get(ce.HeaderSerialNo)
		switch r.Header.Get(ce.HeaderTranCode) {
		case ce.TranWechatJSAPI, ce.TranAlipayJSAPI:
			if serial == "" || serial != in["outTradeNo"] {
				t.Errorf("serialNo %q != outTradeNo %v", serial, in["outTradeNo"])
			}
		default:
			if _, err := strconv.ParseInt(serial, 10, 32); err != nil {
				t.Error(err)
			}
		}
		if in["mchId"] != g.Config.MchID {
			t.Errorf("mchId=%v", in["mchId"])
		}
		payload := handler(r, in)
		g.Respond(t, w, map[string]any{"code": ce.GatewaySuccess, "data": payload})
	}))
	t.Cleanup(g.Server.Close)
	g.Config.ApiHost = g.Server.URL + "/api/public"
	return g
}

// Respond 用银行侧密钥生成加密、加签响应。
func (g *Gateway) Respond(t *testing.T, w http.ResponseWriter, payload any) {
	t.Helper()
	b, e := json.Marshal(payload)
	if e != nil {
		t.Error(e)
		return
	}
	body, key, sig, e := g.Bank.Seal(b)
	if e != nil {
		t.Error(e)
		return
	}
	w.Header().Set(ce.HeaderSessionKey, key)
	w.Header().Set(ce.HeaderSignature, sig)
	_, e = io.WriteString(w, body)
	if e != nil {
		t.Error(e)
	}
}
