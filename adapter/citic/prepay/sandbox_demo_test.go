//go:build citic_demo

package prepay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/singer-stack-lab/payment-sdk/adapter/citic"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/config"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
)

const (
	// demoPrivateKey 为银行 Demo 的加密商户私钥，仅用于测试。
	demoPrivateKey = "A1NNMlxDn+TjesBlZapz2e+v1BXXQRBsIjImM/R5C8d5CfNUIkXfI6hLMwEdhBAUpN/oD2QwGXwxajeKMmeUBMM1ankTmAbhsVU8EkLB3lxNhvYk/vf9hVmrJruNHeObrZ/6yyjtFU/XKzPn938YpNNOh/LNqvJvG2gHfw=="
	// demoPrivateKeyPassword 为银行 Demo 的私钥解密密码。
	demoPrivateKeyPassword = "111111"
	// demoBankCert 为中信测试平台国密证书。
	demoBankCert = "MIIB2jCCAYWgAwIBAgIGBzRJk5c4MAwGCCqBHM9VAYN1BQAwKzENMAsGA1UEAwwEVFBDRzENMAsGA1UECwwETEFBUzELMAkGA1UEBhMCQ04wHhcNMjIwOTA5MDYyMjM3WhcNMjUwOTA4MDYyMjM3WjArMQ0wCwYDVQQDDARUUENHMQ0wCwYDVQQLDARMQUFTMQswCQYDVQQGEwJDTjBZMBMGByqGSM49AgEGCCqBHM9VAYItA0IABMSXc2/d55C1tYpc+Y2hmcQz8WzPAqQEdodSmKqvwYa9/mhrh+TxX8o07U8A3LMKOforTpB9bOhXfV8CN3bGhWGjgZIwgY8wXgYDVR0jBFcwVYAUNk92kc/MqLujwQmiSRBTa6oIdFGhOqQ4MDYxCzAJBgNVBAMMAkFVMRYwFAYDVQQKDA1Cb3VuY3kgQ2FzdGxlMQ8wDQYDVQQLDAZUZXN0IDKCAQIwDgYDVR0PAQH/BAQDAgKEMB0GA1UdDgQWBBQ2T3aRz8you6PBCaJJEFNrqgh0UTAMBggqgRzPVQGDdQUAA0EAnIy+kcXaRP3+Qv8yYRWdK1JsVmA/W/+9PkmGOsrnPDzc5sia22P9ZfnYbFIEIrBbPohHE4Cyf6xduYQ+o/MgCw=="
	// demoSignCertNo 为测试商户签名证书编号。
	demoSignCertNo = "112756763174"
	// demoEncryptCertNo 为测试商户加密证书编号。
	demoEncryptCertNo = "112756763174"
	// demoBankCertNo 为中信测试平台证书编号。
	demoBankCertNo = "73449939738"
	// demoNotifyBody 为官方通知样本密文。
	demoNotifyBody = "j8z7BbhtTri749BcCP9/jQ+Z8T79IoLws+ErypDdo4tENUJpXsyKO7hDsZROVGYbfjIUZf7Frzmt3MbreI4mySv97kL43ESyZdv/omQ/kcpzYTQfxN49eNWI1l/bw6phYMhjBpVSe37rRlbeI6OyOo83kuaD80eTaEIIW3H5JUSIX4zvMiDOu9WeH7Y8+KSfOt+8Y0aAlE1jUs8kWbKaXT4poqrtp8do8XZE2k3ADitdQroGRbrbDB6tPEcAZeGhpN1qBXU5eCS3OWDE5u0WUlXq/WJzHgFo8IOT8TcHg1F4gwB1GA41NogAEgEWC0rfKF8i/irZQuGPmPMmyX3PiPkZkJtch+aifvE+iIaigJazgtSY+c9qutPA6QRCjvKaIfGrVX0XNBw2QZ4N5d6yo6lOeHVc/EYBG4b6HVvjS7oYv1/qd3Th4J+8TtAah7fR18CM/vVJOZrq/gm9mrzopHBbgkzx2CYL46QP4rwEelGqomATih0T752pBbSz/KGg"
	// demoNotifySessionKey 为官方通知样本的加密会话密钥。
	demoNotifySessionKey = "MHkCIQDWgBgDlFBS3KAnQ61ceC5LnD2pJ+6lhTaF5okEpnQ6jgIgS50MfiQJJqF4NAXYbr3oaXeiQQk053VFGH8TkXlab4sEIFNza1cO+LAiF3Rg+xwS4TU5f0p9RmWDrT5IG+8UOuRqBBAMrW/PQXJcW3FKK920koI9"
	// demoNotifySignature 为官方通知样本签名。
	demoNotifySignature = "TUVVQ0lGT3BuOUFMekxvTHNzcERLeTAwMURBNlZKNnJ6RlRxajI5bG8xZnkyanBEQWlFQWpYbTl0M1lOWmp2VlVRRDNBWkkyYkExUHMyVFFjR3FoeVEvT2Vlbkc2OWc9"
)

// demoConfig 只允许连接中信测试网关。网关地址与 TestDemo.java 的 TEST_URL 保持一致。
func demoConfig(t *testing.T) config.Config {
	t.Helper()
	const mchID = "711101000000001"      // Java Demo 请求体中的业务商户号。
	const merchantNo = "731691000000370" // 本次尝试用银行提供的测试商户号作为网关编号。
	if ce.SandboxAPIHost != "https://tseb.laastg.test.citicbank.com:38443/api/public/dmzPlubClus" {
		t.Fatal("中信测试网关与 Java Demo 的 TEST_URL 不一致")
	}
	useProxy := false
	extra, err := json.Marshal(ce.Extra{
		MerchantNo: merchantNo, UseProxy: &useProxy,
		PrivateKeyPassword: demoPrivateKeyPassword,
		EncryptCertNo:      demoEncryptCertNo,
		TerminalID:         "C0002320", TerminalType: ce.TerminalTypeAPI, AppVersion: "1.000000",
	})
	if err != nil {
		t.Fatal(err)
	}
	return config.Config{
		ApiHost: ce.SandboxAPIHost, MchID: mchID, AppID: "wx3f64e658810cca0f", Extra: string(extra),
		Cert: config.Cert{
			CertPrivateKey:          demoPrivateKey,
			PublicKey:               demoBankCert,
			CertificateSerialNumber: demoSignCertNo,
			PublicKeyID:             demoBankCertNo,
		},
	}
}

// TestCiticDemoNotification 用银行提供的通知密文验证商户私钥、平台证书和验签算法，不联网。
func TestCiticDemoNotification(t *testing.T) {
	api, err := citic.NewApi(demoConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := api.Client.Cipher.Open(demoNotifyBody, demoNotifySessionKey, demoNotifySignature)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Fatal("通知明文不是有效 JSON")
	}
}

// TestCiticDemoWechatJSAPI 向测试网关发送一笔 1 分钱的公众号预下单，不调用微信付款。
// go test -tags citic_demo ./adapter/citic/prepay -run '^TestCiticDemo' -count=1 -v
func TestCiticDemoWechatJSAPI(t *testing.T) {
	runDemoWechatJSAPI(t, demoConfig(t))
}

func runDemoWechatJSAPI(t *testing.T, c config.Config) {
	t.Helper()
	driver, err := NewPay(c, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	orderNo := fmt.Sprintf("%d", now.UnixNano())
	req := &dto.PayOrder{
		Order:     dto.Order{OrderNo: orderNo, Subject: "中信公众号联调", PayAmount: dto.Amount{Total: 1, Currency: ce.CurrencyCNY}, CreateAt: now},
		Payer:     dto.Payer{OpenID: "o_AhQ5Ewoe0dlRDoXZU8CYe2GRlQ", AppID: c.AppID},
		SceneInfo: &dto.SceneInfo{ClientIp: "127.0.0.1", DeviceID: "C0002320"},
		NotifyUrl: "https://example.test/citic/notify", TimeExpire: now.Add(10 * time.Minute).Unix(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	t.Logf("公众号预下单 %s，金额 1 分，测试网关 %s", orderNo, c.ApiHost)
	out, err := driver.Pay(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != p.Status_Pending || out.OrderNo != orderNo || out.Action.Parameters["appId"] != c.AppID || out.Action.Parameters["paySign"] == "" {
		t.Fatal("返回的订单状态、订单号或微信调起参数不符合预期")
	}
}

// TestCiticDemoWechatPayload 用临时网关证书验证同一笔公众号请求的业务字段，完全离线。
func TestCiticDemoWechatPayload(t *testing.T) {
	c := demoConfig(t)
	g := testutil.New(t, func(r *http.Request, in map[string]any) any {
		if r.Header.Get(ce.HeaderTranCode) != ce.TranWechatJSAPI || in["mchId"] != "711101000000001" ||
			in["totalFee"] != float64(1) || in["subAppid"] != "wx3f64e658810cca0f" ||
			in["subOpenid"] != "o_AhQ5Ewoe0dlRDoXZU8CYe2GRlQ" || in["isRaw"] != "1" || in["isMinipg"] != nil {
			t.Error("公众号下单参数不匹配")
		}
		var terminal map[string]string
		raw, _ := in["terminalInfo"].(string)
		if json.Unmarshal([]byte(raw), &terminal) != nil || terminal["terminal_type"] != "11" ||
			terminal["terminal_id"] != "C0002320" || terminal["app_version"] != "1.000000" ||
			terminal["terminal_ip"] != in["mchCreateIp"] {
			t.Error("终端参数不匹配")
		}
		return map[string]any{"status": "0", "resultCode": "0", "mchId": c.MchID, "outTradeNo": in["outTradeNo"],
			"payInfo": map[string]any{"appId": c.AppID, "timeStamp": 123, "nonceStr": "test", "package": "prepay_id=demo", "signType": "RSA", "paySign": "mock"}}
	})
	// 仅替换模拟网关所需的证书和网关编号，保留 Demo 业务商户号及银行给出的 AppID 和终端参数。
	var extra ce.Extra
	if err := json.Unmarshal([]byte(c.Extra), &extra); err != nil {
		t.Fatal(err)
	}
	if extra.MerchantNo != "731691000000370" {
		t.Fatal("测试网关商户编号不匹配")
	}
	extra.MerchantNo, extra.EncryptCertNo, extra.PrivateKeyPassword = "123456", "", ""
	b, err := json.Marshal(extra)
	if err != nil {
		t.Fatal(err)
	}
	g.Config.MchID = c.MchID
	c.Extra, c.ApiHost, c.Cert = string(b), g.Config.ApiHost, g.Config.Cert
	runDemoWechatJSAPI(t, c)
}
