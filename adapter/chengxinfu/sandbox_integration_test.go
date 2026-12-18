//go:build integration
// +build integration

package chengxinfu_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/internal/testutil"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/prepay"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/refund"
	"github.com/singer-stack-lab/payment-sdk/config"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
)

const sandboxHost = "https://stg5-qr.wpgjcs.com"

// sandboxConfig 从官方测试参数页动态读取公开测试密钥，不将私钥落盘或写入日志。
func sandboxConfig(t *testing.T) config.Config {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "https://wpdocs.chengxinfu.com/node/trade/5.测试参数.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("test documentation HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile(`(?s)<pre[^>]*>.*?<code[^>]*>(.*?)</code>.*?</pre>`).FindAllStringSubmatch(string(raw), -1)
	var public, private string
	for _, block := range blocks {
		value := html.UnescapeString(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(block[1], ""))
		value = strings.Join(strings.Fields(value), "")
		if strings.HasPrefix(value, "MIIBIj") {
			public = value
		}
		if strings.HasPrefix(value, "MIIEv") {
			private = value
		}
	}
	if public == "" || private == "" {
		t.Fatal("official test key format changed; inspect the test parameter page")
	}
	// 只允许文档确认的测试和灰度地址，默认仍使用测试环境。
	apiHost := os.Getenv("CHENGXINFU_API_HOST")
	if apiHost == "" {
		apiHost = sandboxHost
	}
	if apiHost != sandboxHost && apiHost != "https://qr.chengxinfu.com" {
		t.Fatal("CHENGXINFU_API_HOST must be the official sandbox or gray host")
	}
	keySource := os.Getenv("CHENGXINFU_KEY_SOURCE")
	if keySource == "java-demo" {
		public, private = testutil.JavaDemoPublicKey, testutil.JavaDemoPrivateKey
	} else if keySource != "" && keySource != "test-doc" {
		t.Fatal("CHENGXINFU_KEY_SOURCE must be test-doc or java-demo")
	}
	t.Logf("integration API host: %s; Java Demo keys: %t", apiHost, keySource == "java-demo")
	return config.Config{ApiHost: apiHost, Cert: config.Cert{PublicKey: public, CertPrivateKey: private}, Extra: `{"organiz_no":"105549","mer_no":"99911325651RE1R","mer_code":"K20241200111267","term_code":"1011215692596"}`}
}

// captureTransport 仅记录响应码，避免在联调日志中暴露密钥或用户数据。
type captureTransport struct {
	code        string
	encode      bool
	contentType string
}

func (c *captureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if c.contentType != "" {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		req.Body.Close()
		body, err := url.QueryUnescape(string(b))
		if err != nil {
			return nil, err
		}
		if c.encode {
			body = url.QueryEscape(body)
		}
		req.Body = io.NopCloser(strings.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	if c.contentType != "" {
		req.Header.Set("Content-Type", c.contentType)
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(strings.NewReader(string(b)))
	var env model.Envelope
	if err = json.Unmarshal(b, &env); err != nil {
		return nil, fmt.Errorf("sandbox returned non-JSON HTTP %d", resp.StatusCode)
	}
	c.code = env.Code
	return resp, nil
}

// TestSandboxQueries 对不存在的随机订单发送真实查询，不产生交易；网络或平台配置错误会明确失败。
func TestSandboxQueries(t *testing.T) {
	conf := sandboxConfig(t)
	for _, tc := range []struct {
		name, path, want string
		request          interface{}
	}{
		{"payment", "/industrial/query/order", ce.ResponseCodeOrderNotFound, model.QueryRequest{Merchant: model.Merchant{OrganizNo: "105549", MerNo: "99911325651RE1R"}, MerOrderID: fmt.Sprintf("SDKTEST%d", time.Now().UnixNano())}},
		{"refund", "/industrial/refundQuery/order", ce.ResponseCodeRefundOrderNotFound, model.RefundQuery{Merchant: model.Merchant{OrganizNo: "105549", MerNo: "99911325651RE1R"}, MerOrderID: fmt.Sprintf("SDKREFUND%d", time.Now().UnixNano())}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, err := client.New(conf, "105549")
			if err != nil {
				t.Fatal(err)
			}
			capture := &captureTransport{}
			cl.HTTP.Transport = capture
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, _, err = cl.Post(ctx, tc.path, tc.request)
			if capture.code != tc.want && capture.code != ce.ResponseCodeEmptyContent {
				t.Fatalf("sandbox response code=%q want=%q: %v", capture.code, tc.want, err)
			}
			if err == nil || !strings.Contains(err.Error(), capture.code) {
				t.Fatalf("expected platform error %s, got %v", tc.want, err)
			}
			if capture.code == ce.ResponseCodeEmptyContent && ((tc.name == "payment" && !strings.Contains(err.Error(), "订单不存在")) || (tc.name == "refund" && !strings.Contains(err.Error(), "内容为空"))) {
				t.Fatalf("unexpected empty-content error: %v", err)
			}
			t.Logf("real sandbox response code=%s (expected nonexistent order)", capture.code)
		})
	}
}

// TestSandboxPay 仅在已提供有效测试用户参数时发起 0.01 元微信下单；缺省占位值不会发送给平台。
func TestSandboxPay(t *testing.T) {
	openid := os.Getenv("CHENGXINFU_OPEN_ID")
	if openid == "" {
		openid = "replace-with-test-openid"
	}
	appid := os.Getenv("CHENGXINFU_APP_ID")
	notify := os.Getenv("CHENGXINFU_NOTIFY_URL")
	orderIP := os.Getenv("CHENGXINFU_ORDER_IP")
	if openid == "replace-with-test-openid" || appid == "" || notify == "" || orderIP == "" {
		t.Skip("set CHENGXINFU_OPEN_ID, CHENGXINFU_APP_ID CHENGXINFU_NOTIFY_URL and CHENGXINFU_ORDER_IP to enable real payment")
	}
	adapter, err := prepay.NewPay(sandboxConfig(t), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	capture := &captureTransport{}
	adapter.(*prepay.Pay).Client.HTTP.Transport = capture
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	got, err := adapter.Pay(ctx, &dto.PayOrder{Order: dto.Order{OrderNo: fmt.Sprintf("SDKPAY%d", time.Now().UnixNano()), Subject: "SDK测试", PayAmount: dto.Amount{Total: 1, Currency: "CNY"}}, Payer: dto.Payer{OpenID: openid, AppID: appid}, SceneInfo: &dto.SceneInfo{ClientIp: orderIP}, NotifyUrl: notify})
	if err != nil {
		t.Fatalf("platform response code=%q: %v", capture.code, err)
	}
	if got.TradeNo == "" || got.Action.Parameters["paySign"] == "" {
		t.Fatal("missing payment parameters")
	}
}

// TestSandboxRefund 仅在提供已支付测试订单和固定退款单号时发起 0.01 元退款，重复运行复用退款号避免重复退款。
func TestSandboxRefund(t *testing.T) {
	orderID := os.Getenv("CHENGXINFU_PAID_ORDER_ID")
	refundNo := os.Getenv("CHENGXINFU_REFUND_NO")
	if orderID == "" || refundNo == "" {
		t.Skip("set CHENGXINFU_PAID_ORDER_ID and CHENGXINFU_REFUND_NO to enable real refund")
	}
	adapter, err := refund.NewRefund(sandboxConfig(t), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	got, err := adapter.Refund(ctx, &dto.RefundRequest{TradeNo: orderID, RefundNo: refundNo, Amount: dto.Amount{Total: 1, Currency: "CNY"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.RefundNo == "" {
		t.Fatal("missing refund number")
	}
	if _, err = adapter.Query(ctx, dto.RefundQuery{RefundNo: refundNo}); err != nil {
		t.Fatal(err)
	}
}

// TestSandboxWireEncoding 对照官方 Java Demo 的 URLEncoder.encode 整包传输方式，仅查询不存在的订单。
func TestSandboxWireEncoding(t *testing.T) {
	conf := sandboxConfig(t)
	for _, tc := range []struct {
		name, contentType string
		encode            bool
	}{
		{"raw-json", "application/json", false}, {"escaped-text", "text/plain;charset=UTF-8", true}, {"escaped-json", "application/json", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, err := client.New(conf, "105549")
			if err != nil {
				t.Fatal(err)
			}
			capture := &captureTransport{encode: tc.encode, contentType: tc.contentType}
			cl.HTTP.Transport = capture
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, _, err = cl.Post(ctx, "/industrial/query/order", model.QueryRequest{Merchant: model.Merchant{OrganizNo: "105549", MerNo: "99911325651RE1R"}, MerOrderID: fmt.Sprintf("SDKWIRE%d", time.Now().UnixNano())})
			t.Logf("encode=%t contentType=%s responseCode=%s error=%v", tc.encode, tc.contentType, capture.code, err)
			want := ce.ResponseCodeSignatureVerificationFailed
			if tc.encode {
				want = ce.ResponseCodeEmptyContent
			}
			if capture.code != want {
				t.Fatalf("encoding regression: response code=%s want=%s", capture.code, want)
			}
			if tc.encode && (err == nil || !strings.Contains(err.Error(), "订单不存在")) {
				t.Fatalf("expected nonexistent-order response, got %v", err)
			}
			if capture.code == "" {
				t.Fatal("no platform response")
			}
		})
	}
}
