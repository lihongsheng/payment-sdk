package chengxinfu_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/config"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
	r "github.com/singer-stack-lab/payment-sdk/enum/refund"
)

// 回调签名密钥明文放在测试文件中，与 RSA 请求密钥无关，不能用于真实商户。
const callbackTestSignKey = "callback-unit-test-sign-key"

func callbackTestConfig() config.Config {
	return config.Config{Extra: `{"mer_no":"callback-merchant","sign_key":"callback-unit-test-sign-key"}`}
}
func callbackTestRequest(t *testing.T, refund, form, numeric bool) *http.Request {
	t.Helper()
	v := map[string]string{"mer_no": "callback-merchant", "mer_order_id": "merchant-order", "order_id": "platform-order"}
	if refund {
		v["refund_id"] = "platform-refund"
		v["refund_amt"] = "0.01"
		v["refund_status"] = "1"
		v["refund_time"] = "2026-12-11 10:00:00"
	} else {
		v["order_amt"] = "0.01"
		v["order_status"] = "1"
		v["trade_time"] = "2026-12-11 10:00:00"
	}
	v["sign"] = client.CallbackSign(v, callbackTestSignKey)
	if form {
		values := url.Values{}
		for k, s := range v {
			values.Set(k, s)
		}
		req := httptest.NewRequest("POST", "/callback", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		return req
	}
	payload := map[string]interface{}{}
	for k, s := range v {
		payload[k] = s
	}
	payload["optional_field"] = nil
	if numeric {
		if refund {
			payload["refund_status"] = 1
		} else {
			payload["order_status"] = 1
		}
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/callback", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	return req
}

// TestCallbackPaymentParse 覆盖表单、字符串状态 JSON、数字状态 JSON，确保金额和订单号映射一致。
func TestCallbackPaymentParse(t *testing.T) {
	for _, format := range []string{"form", "json", "numeric-json"} {
		t.Run(format, func(t *testing.T) {
			req := callbackTestRequest(t, false, format == "form", format == "numeric-json")
			got, err := chengxinfu.CallbackPaymentParse(context.Background(), callbackTestConfig(), req)
			if err != nil {
				t.Fatal(err)
			}
			if got.OrderNo != "merchant-order" || got.TradeNo != "platform-order" || got.Status != p.Status_Success || got.PayAmount.Total != 1 || got.PayAmount.Currency != "CNY" || got.SuccessTime != 1796954400 {
				t.Fatalf("unexpected payment notification: %+v", got)
			}
			b, err := io.ReadAll(req.Body)
			if err != nil || string(b) != got.OriginResponse {
				t.Fatal("original callback body not preserved")
			}
		})
	}
}

// TestCallbackRefundParse 验证退款商户单号与原支付平台单号分别映射，以及原商户支付单号留空。
func TestCallbackRefundParse(t *testing.T) {
	for _, format := range []string{"form", "json", "numeric-json"} {
		t.Run(format, func(t *testing.T) {
			got, err := chengxinfu.CallbackRefundParse(context.Background(), callbackTestConfig(), callbackTestRequest(t, true, format == "form", format == "numeric-json"))
			if err != nil {
				t.Fatal(err)
			}
			if got.RefundNo != "merchant-order" || got.TradeRefundNo != "platform-refund" || got.TradeNo != "platform-order" || got.OrderNo != "" || got.Status != r.Status_Success || got.Amount.Total != 1 || got.Channel != r.RefundChannel_ORIGINAL || got.SuccessTime.Unix() != 1796954400 {
				t.Fatalf("unexpected refund notification: %+v", got)
			}
		})
	}
}

// TestCallbackRejectsInvalidSignature 两种回调都必须拒绝缺失、伪造及篡改后的签名。
func TestCallbackRejectsInvalidSignature(t *testing.T) {
	for _, refund := range []bool{false, true} {
		for _, mode := range []string{"missing", "forged", "tampered"} {
			t.Run(map[bool]string{false: "payment/", true: "refund/"}[refund]+mode, func(t *testing.T) {
				req := callbackTestRequest(t, refund, false, false)
				var payload map[string]interface{}
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				switch mode {
				case "missing":
					delete(payload, "sign")
				case "forged":
					payload["sign"] = "INVALID"
				case "tampered":
					payload["mer_order_id"] = "modified"
				}
				b, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				req.Body = io.NopCloser(strings.NewReader(string(b)))
				if refund {
					_, err = chengxinfu.CallbackRefundParse(context.Background(), callbackTestConfig(), req)
				} else {
					_, err = chengxinfu.CallbackPaymentParse(context.Background(), callbackTestConfig(), req)
				}
				if err == nil || !strings.Contains(err.Error(), "signature") {
					t.Fatalf("invalid signature accepted: %v", err)
				}
			})
		}
	}
}

// callbackReadError 模拟通知请求体读取失败，确保解析器不会使用不完整数据。
type callbackReadError struct{}

func (callbackReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (callbackReadError) Close() error             { return nil }
func TestCallbackBodyReadFailure(t *testing.T) {
	for _, refund := range []bool{false, true} {
		req := httptest.NewRequest("POST", "/callback", nil)
		req.Body = callbackReadError{}
		var err error
		if refund {
			_, err = chengxinfu.CallbackRefundParse(context.Background(), callbackTestConfig(), req)
		} else {
			_, err = chengxinfu.CallbackPaymentParse(context.Background(), callbackTestConfig(), req)
		}
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("body read error lost: %v", err)
		}
	}
}

// TestCallbackDefaultSignKey 验证未配置密钥的回调使用 SDK 默认值，仍拒绝错误签名。
func TestCallbackDefaultSignKey(t *testing.T) {
	c := config.Config{Extra: `{"mer_no":"callback-merchant"}`}
	for _, refund := range []bool{false, true} {
		t.Run(map[bool]string{false: "payment", true: "refund"}[refund], func(t *testing.T) {
			req := callbackTestRequest(t, refund, false, false)
			var payload map[string]interface{}
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			values := map[string]string{}
			for k, v := range payload {
				if s, ok := v.(string); ok {
					values[k] = s
				}
			}
			payload["sign"] = client.CallbackSign(values, ce.DefaultSignKey)
			for _, valid := range []bool{true, false} {
				if !valid {
					payload["sign"] = "INVALID"
				}
				b, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				req.Body = io.NopCloser(strings.NewReader(string(b)))
				if refund {
					_, err = chengxinfu.CallbackRefundParse(context.Background(), c, req)
				} else {
					_, err = chengxinfu.CallbackPaymentParse(context.Background(), c, req)
				}
				if valid && err != nil {
					t.Fatal(err)
				}
				if !valid && err == nil {
					t.Fatal("invalid signature accepted")
				}
			}
		})
	}
}
