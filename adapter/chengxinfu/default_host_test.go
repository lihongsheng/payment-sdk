package chengxinfu_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/prepay"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/refund"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
)

type hostCaptureTransport func(*http.Request) (*http.Response, error)

func (f hostCaptureTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// TestPaymentRefundDefaultHost 验证空配置落到默认交易域名、显式配置仍可覆盖，且不发出外网请求。
func TestPaymentRefundDefaultHost(t *testing.T) {
	conf := testutil.New(t, testutil.Reply{})
	sentinel := errors.New("captured without sending HTTP")
	for _, host := range []string{"", " \t\n", "https://custom.example.test"} {
		t.Run(host, func(t *testing.T) {
			c := conf
			c.ApiHost = host
			want := host
			if host == "" || host == " \t\n" {
				want = ce.DefaultPaymentRefundAPIHost
			}
			payDriver, err := prepay.NewPay(c, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
			if err != nil {
				t.Fatal(err)
			}
			refundDriver, err := refund.NewRefund(c, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
			if err != nil {
				t.Fatal(err)
			}
			if payDriver.(*prepay.Pay).Extra.SignKey != ce.DefaultSignKey || refundDriver.(*refund.Refund).Extra.SignKey != ce.DefaultSignKey {
				t.Fatal("SDK default SignKey missing")
			}
			var got []string
			transport := hostCaptureTransport(func(req *http.Request) (*http.Response, error) {
				got = append(got, req.URL.Scheme+"://"+req.URL.Host+req.URL.Path)
				return nil, sentinel
			})
			payDriver.(*prepay.Pay).Client.HTTP.Transport = transport
			refundDriver.(*refund.Refund).Client.HTTP.Transport = transport
			ctx := context.Background()
			_, err = payDriver.Pay(ctx, &dto.PayOrder{Order: dto.Order{OrderNo: "m1", PayAmount: dto.Amount{Total: 1}}, Payer: dto.Payer{OpenID: "user"}, NotifyUrl: "https://example.test/notify", SceneInfo: &dto.SceneInfo{ClientIp: "192.0.2.1"}})
			if !errors.Is(err, sentinel) {
				t.Fatal(err)
			}
			_, err = payDriver.Query(ctx, dto.Query{OrderNo: "m1"})
			if !errors.Is(err, sentinel) {
				t.Fatal(err)
			}
			err = payDriver.Close(ctx, dto.CloseQuery{OrderNo: "m1"})
			if !errors.Is(err, sentinel) {
				t.Fatal(err)
			}
			_, err = refundDriver.Refund(ctx, &dto.RefundRequest{OrderNo: "m1", RefundNo: "r1", Amount: dto.Amount{Total: 1}})
			if !errors.Is(err, sentinel) {
				t.Fatal(err)
			}
			_, err = refundDriver.Query(ctx, dto.RefundQuery{RefundNo: "r1"})
			if !errors.Is(err, sentinel) {
				t.Fatal(err)
			}
			for i, path := range []string{"/industrial/payment/order", "/industrial/query/order", "/industrial/close/order", "/industrial/refund/order", "/industrial/refundQuery/order"} {
				if got[i] != want+path {
					t.Fatalf("request=%s want=%s", got[i], want+path)
				}
			}
			if c.ApiHost != host {
				t.Fatal("constructor mutated caller configuration")
			}
		})
	}
}

// TestSharedClientRequiresExplicitHost 防止支付退款默认域名泄漏至公共客户端或未来转账业务。
func TestSharedClientRequiresExplicitHost(t *testing.T) {
	c := testutil.New(t, testutil.Reply{})
	c.ApiHost = ""
	if _, err := client.New(c, "org1"); err == nil {
		t.Fatal("shared HTTP client unexpectedly supplies payment default")
	}
	if _, err := chengxinfu.NewApi(c); err == nil {
		t.Fatal("shared API unexpectedly supplies payment default")
	}
}
