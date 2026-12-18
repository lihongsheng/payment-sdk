package prepay

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/model"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
)

func payOrder() *dto.PayOrder {
	return &dto.PayOrder{Order: dto.Order{OrderNo: "ORDER_123", Subject: "测试商品", PayAmount: dto.Amount{Total: 123, Currency: ce.CurrencyCNY}, CreateAt: time.Unix(1760000000, 0)}, Payer: dto.Payer{OpenID: "test-user", AppID: "wx123"}, NotifyUrl: "https://merchant.example/notify", SceneInfo: &dto.SceneInfo{ClientIp: "192.0.2.1", DeviceID: "cabinet-1"}, TimeExpire: 1760003600, PassbackParams: "order-data"}
}

func TestPayWechatAndAlipay(t *testing.T) {
	for _, payment := range []p.Payment{p.Payment_Wxpay, p.Payment_Alipay} {
		for _, product := range []p.PaymentProduct{p.PaymentProduct_JSAPI, p.PaymentProduct_LITE} {
			t.Run(payment.String()+"/"+product.String(), func(t *testing.T) {
				order := payOrder()
				wantIP := order.SceneInfo.ClientIp
				if product == p.PaymentProduct_LITE {
					order.Order.OrderNo = "00175896687116300128738"
					order.SceneInfo.RealClientIP = "198.51.100.5"
					wantIP = order.SceneInfo.RealClientIP
				}
				gateway := testutil.New(t, func(r *http.Request, in map[string]any) any {
					if in["outTradeNo"] != order.Order.OrderNo || in["totalFee"] != float64(123) || in["attach"] != "order-data" || in["mchCreateIp"] != wantIP {
						t.Errorf("wrong payment parameters %v", in)
					}
					var term map[string]any
					if e := json.Unmarshal([]byte(in["terminalInfo"].(string)), &term); e != nil {
						t.Fatal(e)
					}
					if term["terminal_id"] != "A0000001" || term["terminal_type"] != ce.TerminalTypeAPI || term["terminal_ip"] != wantIP {
						t.Errorf("terminal %v", term)
					}
					if in["timeStart"] == nil || in["timeExpire"] == nil {
						t.Error("missing paired order times")
					}
					info := map[string]any{"tradeNO": "ALI-123", "extension": true}
					if payment == p.Payment_Wxpay {
						if r.Header.Get(ce.HeaderTranCode) != ce.TranWechatJSAPI || in["subOpenid"] != "test-user" || in["subAppid"] != "wx123" || in["isRaw"] != ce.FlagYes {
							t.Errorf("WeChat fields %v", in)
						}
						if product == p.PaymentProduct_LITE && in["isMinipg"] != ce.FlagYes {
							t.Error("missing mini program flag")
						}
						if product == p.PaymentProduct_JSAPI && in["isMinipg"] != nil {
							t.Error("unexpected mini program flag")
						}
						info = map[string]any{"appId": "wx123", "timeStamp": 1760000000, "nonceStr": "nonce", "package": "prepay_id=wx-prepay", "signType": "RSA", "paySign": "signature", "extension": map[string]any{"n": true}}
					} else if r.Header.Get(ce.HeaderTranCode) != ce.TranAlipayJSAPI || in["buyerId"] != "test-user" || in["subOpenid"] != nil {
						t.Errorf("Alipay fields %v", in)
					}
					b, _ := json.Marshal(info)
					return map[string]any{"status": "0", "resultCode": 0, "mchId": "711101000000001", "payInfo": string(b)}
				})
				driver, e := NewPay(gateway.Config, product, payment)
				if e != nil {
					t.Fatal(e)
				}
				out, e := driver.Pay(context.Background(), order)
				if e != nil {
					t.Fatal(e)
				}
				if out.Status != p.Status_Pending || out.OrderNo != order.Order.OrderNo || out.PayAmount.Total != 123 || out.PaymentProduct != product.String() {
					t.Fatalf("response %+v", out)
				}
				if payment == p.Payment_Wxpay {
					if len(out.Action.Parameters) != 6 || out.Action.Parameters["timeStamp"] != "1760000000" {
						t.Fatalf("params %v", out.Action.Parameters)
					}
				} else if out.Action.Parameters["tradeNO"] != "ALI-123" {
					t.Fatalf("params %v", out.Action.Parameters)
				}
			})
		}
	}
}

func TestInvalidRealClientIPDoesNotFallBack(t *testing.T) {
	order := payOrder()
	order.SceneInfo.RealClientIP = "invalid"
	if _, err := new(Pay).Pay(context.Background(), order); err == nil {
		t.Fatal("invalid RealClientIP was ignored")
	}
}

func TestQueryCloseAndStatuses(t *testing.T) {
	for _, tc := range []struct {
		state string
		want  p.Status
	}{{ce.TradeSuccess, p.Status_Success}, {ce.TradeNotPay, p.Status_Pending}, {ce.TradeRefund, p.Status_Refund}, {ce.TradeClosed, p.Status_Close}, {ce.TradeRevoked, p.Status_Cancel}, {ce.TradeReverse, p.Status_Cancel}, {"NEW_STATE", p.Status_Status_UNKNOWN}} {
		t.Run(tc.state, func(t *testing.T) {
			gateway := testutil.New(t, func(r *http.Request, in map[string]any) any {
				code := r.Header.Get(ce.HeaderTranCode)
				if code != ce.TranQuery && code != ce.TranClose {
					t.Error(code)
				}
				if code == ce.TranQuery && in["transactionId"] != "BANK-123" {
					t.Error(in)
				}
				return map[string]any{"status": "0", "resultCode": "0", "mchId": "711101000000001", "outTradeNo": "ORDER_123", "transactionId": "BANK-123", "tradeState": tc.state, "totalFee": "123", "timeEnd": "20261214123456"}
			})
			driver, e := NewPay(gateway.Config, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
			if e != nil {
				t.Fatal(e)
			}
			out, e := driver.Query(context.Background(), dto.Query{TradeNo: "BANK-123"})
			if e != nil {
				t.Fatal(e)
			}
			if out.Status != tc.want || out.PayAmount.Total != 123 {
				t.Fatalf("%+v", out)
			}
			if (out.SuccessTime > 0) != (tc.want == p.Status_Success) {
				t.Fatal("wrong success time")
			}
			if e = driver.Close(context.Background(), dto.CloseQuery{OrderNo: "ORDER_123"}); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestPayValidationAndMalformedPayInfo(t *testing.T) {
	gateway := testutil.New(t, func(*http.Request, map[string]any) any { t.Error("unexpected HTTP call"); return nil })
	driver, e := NewPay(gateway.Config, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*dto.PayOrder){func(r *dto.PayOrder) { r.Order.PayAmount.Total = 0 }, func(r *dto.PayOrder) { r.SceneInfo = nil }, func(r *dto.PayOrder) { r.Payer.OpenID = "" }, func(r *dto.PayOrder) { r.NotifyUrl = "" }, func(r *dto.PayOrder) { r.Order.PayAmount.Currency = "USD" }, func(r *dto.PayOrder) { r.TimeExpire = 1 }} {
		req := payOrder()
		mutate(req)
		if _, e := driver.Pay(context.Background(), req); e == nil {
			t.Fatal("invalid payment accepted")
		}
	}
	if _, e := driver.Pay(context.Background(), nil); e == nil {
		t.Fatal("nil payment accepted")
	}
	if _, e := NewPay(gateway.Config, p.PaymentProduct_Native, p.Payment_Wxpay); e == nil {
		t.Fatal("unsupported product accepted")
	}
	if _, e := driver.Complete(context.Background(), payOrder()); e == nil {
		t.Fatal("Complete supported unexpectedly")
	}
	for _, s := range []string{`{}`, `{"appId":true}`, `{"appId":"wx","timeStamp":true}`, `{"appId":"wx","timeStamp":1.2}`, `null`} {
		if _, e := actionParams(model.JSONValue(s), p.Payment_Wxpay); e == nil {
			t.Fatalf("invalid payInfo %s accepted", s)
		}
	}
	for _, k := range []string{"tradeNO", "tradeNo", "trade_no"} {
		if _, e := actionParams(model.JSONValue(`{"`+k+`":"ALI-123","other":[1,2]}`), p.Payment_Alipay); e != nil {
			t.Fatal(e)
		}
	}
}
