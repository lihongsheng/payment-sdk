package prepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
	"github.com/singer-stack-lab/payment-sdk/config"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	"github.com/singer-stack-lab/payment-sdk/enum/action"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
)

// 灰度下单参数直接在本文件维护；以下是占位值，实际联调前替换为有效测试参数。
const (
	// grayOpenID 测试用户在对应微信应用下的 openid。
	grayOpenID = "sdk-test-placeholder-openid"
	// grayAppID 与测试 openid 对应的微信应用 AppID。
	grayAppID = "wx0000000000000000"
	// grayNotifyURL 支付结果通知地址，替换为可接收回调的测试地址。
	grayNotifyURL = "https://example.test/chengxinfu/notify"
	// grayOrderIP 下单用户的真实客户端 IP；此处文档示例 IP 仅作占位。
	grayOrderIP = "192.0.2.1"
)

const wxParameters = `{"appId":"wx1","timeStamp":"123","nonceStr":"nonce","package":"prepay_id=prepay1","signType":"RSA","paySign":"signature"}`

func order() *dto.PayOrder {
	return &dto.PayOrder{Order: dto.Order{OrderNo: "order1", Subject: "商品", PayAmount: dto.Amount{Total: 123, Currency: "CNY"}}, Payer: dto.Payer{OpenID: "user1", AppID: "app1"}, NotifyUrl: "https://example.test/notify", SceneInfo: &dto.SceneInfo{ClientIp: "192.0.2.1"}}
}

// TestPayHTTPMock 验证两类支付产品的请求字段和前端调起参数，区分平台订单号与支付宝交易号。
func TestPayHTTPMock(t *testing.T) {
	for _, payment := range []p.Payment{p.Payment_Wxpay, p.Payment_Alipay} {
		for _, product := range []p.PaymentProduct{p.PaymentProduct_JSAPI, p.PaymentProduct_LITE} {
			t.Run(payment.String()+"/"+product.String(), func(t *testing.T) {
				conf := testutil.New(t, testutil.Reply{Result: model.Result{OrderID: "platform1", TradeNo: "ali1", WxJSAPI: wxParameters}, Request: func(path string, v map[string]string) {
					if path != "/industrial/payment/order" {
						t.Errorf("path=%s", path)
					}
					want := map[string]string{"mer_code": "code1", "term_code": "term1", "mer_order_id": "order1", "order_amt": "1.23", "open_id": "user1", "sub_appid": "app1", "order_title": "商品", "notifyurl": "https://example.test/notify", "order_ip": "192.0.2.1", "payway_code": ce.Payway(payment, product)}
					for k, s := range want {
						if v[k] != s {
							t.Errorf("%s=%q want %q", k, v[k], s)
						}
					}
				}})
				pay, err := NewPay(conf, product, payment)
				if err != nil {
					t.Fatal(err)
				}
				got, err := pay.Pay(context.Background(), order())
				if err != nil {
					t.Fatal(err)
				}
				if got.OrderNo != "order1" || got.TradeNo != "platform1" || got.PayAmount.Total != 123 || got.PayAmount.Currency != "CNY" || got.Status != p.Status_Pending || got.PaymentProduct != product.String() || got.OriginResponse == "" || got.Action.Action != action.Action_Prepay.String() {
					t.Fatalf("unexpected response: %+v", got)
				}
				if payment == p.Payment_Alipay {
					if got.Action.Parameters["tradeNO"] != "ali1" {
						t.Fatal("incorrect Alipay tradeNO")
					}
				} else {
					var want map[string]string
					json.Unmarshal([]byte(wxParameters), &want)
					for k, v := range want {
						if got.Action.Parameters[k] != v {
							t.Errorf("incorrect WeChat parameter %s", k)
						}
					}
				}
			})
		}
	}
}
func TestPayResponseErrors(t *testing.T) {
	cases := []struct {
		name       string
		result     model.Result
		payment    p.Payment
		code, want string
	}{
		{"missing platform ID", model.Result{}, p.Payment_Wxpay, "", "missing order_id"},
		{"invalid WeChat JSON", model.Result{OrderID: "p1", WxJSAPI: "{"}, p.Payment_Wxpay, "", "invalid wxjsapistr"},
		{"missing Alipay ID", model.Result{OrderID: "p1"}, p.Payment_Alipay, "", "missing Alipay tradeNo"},
		{"business failure", model.Result{}, p.Payment_Wxpay, ce.ResponseCodePaymentFailed, ce.ResponseCodePaymentFailed},
	}
	for _, field := range []string{"appId", "timeStamp", "nonceStr", "package", "signType", "paySign"} {
		var values map[string]string
		json.Unmarshal([]byte(wxParameters), &values)
		delete(values, field)
		b, _ := json.Marshal(values)
		cases = append(cases, struct {
			name       string
			result     model.Result
			payment    p.Payment
			code, want string
		}{"missing " + field, model.Result{OrderID: "p1", WxJSAPI: string(b)}, p.Payment_Wxpay, "", "missing WeChat parameter " + field})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pay, err := NewPay(testutil.New(t, testutil.Reply{Result: tc.result, Code: tc.code}), p.PaymentProduct_JSAPI, tc.payment)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = pay.Pay(context.Background(), order()); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v want %s", err, tc.want)
			}
		})
	}
}
func TestQueryHTTPMock(t *testing.T) {
	cases := []struct {
		name, state, resultCode, amount, tradeTime string
		status                                     p.Status
		wantErr                                    bool
	}{
		{"initialized", ce.PaymentStateInitialized, "", "1.23", "", p.Status_Pending, false},
		{"unpaid", ce.PaymentStateUnpaid, "", "1.23", "", p.Status_Pending, false},
		{"paid", ce.PaymentStatePaid, "", "1.23", "2026-12-11 10:00:00", p.Status_Success, false},
		{"failed", ce.PaymentStateFailed, "", "1.23", "", p.Status_Failed, false},
		{"refunded", ce.PaymentStateRefunded, "", "1.23", "", p.Status_Refund, false},
		{"partial refund", ce.PaymentStatePartiallyRefunded, "", "1.23", "", p.Status_Success, false},
		{"closed", ce.PaymentStateFailed, "e92", "1.23", "", p.Status_Close, false},
		{"expired", ce.PaymentStateFailed, "e99", "1.23", "", p.Status_Close, false},
		{"unknown", "unknown", "", "1.23", "", p.Status_Status_UNKNOWN, false},
		{"invalid amount", ce.PaymentStatePaid, "", "bad", "", 0, true},
		{"invalid time", ce.PaymentStatePaid, "", "1.23", "bad", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conf := testutil.New(t, testutil.Reply{Result: model.Result{OrderID: "p1", MerOrderID: "m1", OrderAmt: tc.amount, OrderStatus: model.Text(tc.state), ResultCode: tc.resultCode, TradeTime: tc.tradeTime}, Request: func(path string, v map[string]string) {
				if path != "/industrial/query/order" || v["order_id"] != "p1" || v["mer_order_id"] != "m1" {
					t.Errorf("incorrect query: %s %v", path, v)
				}
			}})
			pay, err := NewPay(conf, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pay.Query(context.Background(), dto.Query{OrderNo: "m1", TradeNo: "p1"})
			if tc.wantErr {
				if err == nil {
					t.Fatal("invalid response accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.status || got.OrderNo != "m1" || got.TradeNo != "p1" || got.PayAmount.Total != 123 || got.OriginResponse == "" {
				t.Fatalf("unexpected query: %+v", got)
			}
			if tc.tradeTime == "" && got.SuccessTime != 0 {
				t.Fatal("missing time became nonzero")
			}
			if tc.tradeTime != "" && got.SuccessTime != 1796954400 {
				t.Fatal("incorrect Beijing time conversion")
			}
		})
	}
}
func TestCloseHTTPMock(t *testing.T) {
	for _, code := range []string{ce.ResponseCodeSuccess, ce.ResponseCodeOrderNotFound} {
		t.Run(code, func(t *testing.T) {
			conf := testutil.New(t, testutil.Reply{Code: code, Request: func(path string, v map[string]string) {
				if path != "/industrial/close/order" || v["mer_order_id"] != "m1" {
					t.Errorf("incorrect close: %s %v", path, v)
				}
			}})
			pay, err := NewPay(conf, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
			if err != nil {
				t.Fatal(err)
			}
			err = pay.Close(context.Background(), dto.CloseQuery{OrderNo: "m1"})
			if (err != nil) != (code != ce.ResponseCodeSuccess) {
				t.Fatalf("close error=%v", err)
			}
		})
	}
}
func TestPayValidation(t *testing.T) {
	pay := &Pay{}
	for _, field := range []string{"nil", "order", "amount", "openid", "notify", "currency", "missing scene", "invalid IP"} {
		t.Run(field, func(t *testing.T) {
			req := order()
			switch field {
			case "nil":
				req = nil
			case "order":
				req.Order.OrderNo = ""
			case "amount":
				req.Order.PayAmount.Total = 0
			case "openid":
				req.Payer.OpenID = ""
			case "notify":
				req.NotifyUrl = ""
			case "missing scene":
				req.SceneInfo = nil
			case "invalid IP":
				req.SceneInfo.ClientIp = "bad"
			case "currency":
				req.Order.PayAmount.Currency = "USD"
			}
			if _, err := pay.Pay(context.Background(), req); err == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
	if _, err := pay.Query(context.Background(), dto.Query{}); err == nil {
		t.Fatal("empty query accepted")
	}
	if err := pay.Close(context.Background(), dto.CloseQuery{}); err == nil {
		t.Fatal("empty close accepted")
	}
	if _, err := pay.Complete(context.Background(), nil); err == nil {
		t.Fatal("unsupported Complete accepted")
	}
	if _, err := NewPay(config.Config{}, p.PaymentProduct_H5, p.Payment_Wxpay); err == nil {
		t.Fatal("unsupported product accepted")
	}
	if _, err := NewPay(config.Config{}, p.PaymentProduct_JSAPI, p.Payment_Wxpay); err == nil {
		t.Fatal("invalid configuration accepted")
	}
}
func TestPayCancelledRequests(t *testing.T) {
	pay, err := NewPay(testutil.New(t, testutil.Reply{}), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = pay.Pay(ctx, order()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Pay error=%v", err)
	}
	if _, err = pay.Query(ctx, dto.Query{OrderNo: "m1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Query error=%v", err)
	}
	if err = pay.Close(ctx, dto.CloseQuery{OrderNo: "m1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close error=%v", err)
	}
}

// TestPayGrayCreateOrder 使用官方 Java Demo 的灰度域名真实创建 0.01 元微信支付单。
// 无开关，直接发送请求；使用占位参数时允许明确的商户/参数错误，以验证是否进入业务校验。
func TestPayGrayCreateOrder(t *testing.T) {
	const grayURL = "https://qr.chengxinfu.com"

	openID := grayOpenID
	appID := grayAppID
	notifyURL := grayNotifyURL
	orderIP := grayOrderIP
	conf := testutil.GrayConfig(t, grayURL)
	adapter, err := NewPay(conf, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	orderNo := fmt.Sprintf("SDKGRAYPAY%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	got, err := adapter.Pay(ctx, &dto.PayOrder{Order: dto.Order{OrderNo: orderNo, Subject: "SDK灰度联调", PayAmount: dto.Amount{Total: 1, Currency: "CNY"}}, Payer: dto.Payer{OpenID: openID, AppID: appID}, NotifyUrl: notifyURL, SceneInfo: &dto.SceneInfo{ClientIp: orderIP}})
	if err != nil {
		testutil.CheckGrayBusinessResult(t, err, "创建支付单")
		return
	}
	if got.OrderNo != orderNo || got.TradeNo == "" || got.Status != p.Status_Pending || got.PayAmount.Total != 1 || got.Action.Parameters["paySign"] == "" {
		t.Fatalf("invalid gray payment result: %+v", got)
	}
	t.Logf("gray URL=%s merchant order=%s platform order=%s", grayURL, got.OrderNo, got.TradeNo)
}

// TestPayGrayQuery 使用指定的程心付支付订单号请求灰度查询接口，不发起新交易。
func TestPayGrayQuery(t *testing.T) {
	const grayURL = "https://qr.chengxinfu.com"

	orderID := os.Getenv("CHENGXINFU_ORDER_ID")
	if orderID == "" {
		t.Skip("支付结果查询需要 CHENGXINFU_ORDER_ID，本测试不自动创建已支付订单")
	}
	adapter, err := NewPay(testutil.GrayConfig(t, grayURL), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	got, err := adapter.Query(ctx, dto.Query{TradeNo: orderID})
	if err != nil {
		t.Fatal(err)
	}
	if got.TradeNo != orderID || got.Status == p.Status_Status_UNKNOWN {
		t.Fatalf("invalid gray query result: %+v", got)
	}
	t.Logf("gray URL=%s platform order=%s state=%s", grayURL, got.TradeNo, got.Status)
}

// TestWechatMixedJSONParameters 验证平台扩展字段不影响解析，且仅向前端返回六个微信调起字段。
func TestWechatMixedJSONParameters(t *testing.T) {
	cases := []struct {
		name      string
		change    func(map[string]any)
		wantError string
		timestamp string
	}{
		{"non-string extras", func(v map[string]any) {
			v["amount"] = 123
			v["enabled"] = true
			v["detail"] = map[string]any{"items": []any{1, "text"}}
			v["optional"] = nil
		}, "", "123"},
		{"numeric timestamp", func(v map[string]any) { v["timeStamp"] = 1754483154 }, "", "1754483154"},
		{"bad package escape", func(v map[string]any) { v["package"] = "prepay_id=%zz" }, "parse SdkPackage error", ""},
		{"missing prepay ID", func(v map[string]any) { v["package"] = "other=value" }, "prepayID", ""},
		{"empty prepay ID", func(v map[string]any) { v["package"] = "prepay_id=" }, "prepayID", ""},
		{"invalid required type", func(v map[string]any) { v["paySign"] = map[string]any{"value": "bad"} }, "invalid WeChat parameter paySign", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]any{}
			if err := json.Unmarshal([]byte(wxParameters), &values); err != nil {
				t.Fatal(err)
			}
			tc.change(values)
			b, err := json.Marshal(values)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := NewPay(testutil.New(t, testutil.Reply{Result: model.Result{OrderID: "platform1", WxJSAPI: string(b)}}), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
			if err != nil {
				t.Fatal(err)
			}
			got, err := adapter.Pay(context.Background(), order())
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("error=%v want %s", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			params := got.Action.Parameters
			if len(params) != 6 || params["appId"] != "wx1" || params["timeStamp"] != tc.timestamp || params["nonceStr"] != "nonce" || params["package"] != "prepay_id=prepay1" || params["signType"] != "RSA" || params["paySign"] != "signature" {
				t.Fatalf("unexpected parameters: %v", params)
			}
		})
	}
}
