package chengxinfu_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	sdk "github.com/lihongsheng/payment-sdk"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/client"
	opts "github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
	r "github.com/lihongsheng/payment-sdk/enum/refund"
)

const callbackKey = "unit-test-key"

func callbackConfig() config.Config {
	return config.Config{Extra: `{"mer_no":"merchant1","sign_key":"unit-test-key"}`}
}
func signedRequest(t *testing.T, values map[string]string, form bool) *http.Request {
	t.Helper()
	values["sign"] = client.CallbackSign(values, callbackKey)
	if form {
		v := url.Values{}
		for k, s := range values {
			v.Set(k, s)
		}
		req := httptest.NewRequest("POST", "/notify", strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		return req
	}
	b, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewRequest("POST", "/notify", strings.NewReader(string(b)))
}
func TestPaymentCallbackValidation(t *testing.T) {
	cases := []struct {
		name, field, value string
		wantErr            bool
	}{
		{name: "valid"},
		{"wrong merchant", "mer_no", "another", true},
		{"missing merchant order", "mer_order_id", "", true},
		{"missing platform order", "order_id", "", true},
		{"invalid amount", "order_amt", "0.001", true},
		{"invalid date", "trade_time", "not-a-date", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"mer_no": "merchant1", "mer_order_id": "m1", "order_id": "p1", "order_amt": "12.34", "order_status": "1", "trade_time": "2026-12-11 10:00:00"}
			if tc.field != "" {
				values[tc.field] = tc.value
			}
			req := signedRequest(t, values, true)
			got, err := chengxinfu.CallbackPaymentParse(context.Background(), callbackConfig(), req)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected rejection")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.OrderNo != "m1" || got.TradeNo != "p1" || got.PayAmount.Total != 1234 || got.Status != p.Status_Success || got.SuccessTime != 1796954400 {
				t.Fatalf("unexpected result: %+v", got)
			}
			restored, err := io.ReadAll(req.Body)
			if err != nil || string(restored) != got.OriginResponse {
				t.Fatal("request body was not preserved")
			}
		})
	}
}
func TestRefundCallbackValidation(t *testing.T) {
	cases := []struct {
		name, field, value string
		wantErr            bool
		wantStatus         r.Status
	}{
		{name: "success", wantStatus: r.Status_Success},
		{name: "pending", field: "refund_status", value: "0", wantStatus: r.Status_Pending},
		{name: "failed", field: "refund_status", value: "2", wantStatus: r.Status_Failed},
		{name: "missing refund ID", field: "refund_id", value: "", wantErr: true},
		{name: "missing refund number", field: "mer_order_id", value: "", wantErr: true},
		{name: "invalid amount", field: "refund_amt", value: "x", wantErr: true},
		{name: "invalid time", field: "refund_time", value: "x", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"mer_no": "merchant1", "mer_order_id": "r1", "refund_id": "rp1", "order_id": "p1", "refund_amt": "1.23", "refund_status": "1", "refund_time": "2026-12-11 10:00:00"}
			if tc.field != "" {
				values[tc.field] = tc.value
			}
			got, err := chengxinfu.CallbackRefundParse(context.Background(), callbackConfig(), signedRequest(t, values, false))
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected rejection")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantStatus != r.Status_Success && !got.SuccessTime.IsZero() {
				t.Fatal("unfinished refund must not have success time")
			}
			if got.Status != tc.wantStatus || got.Amount.Total != 123 || got.RefundNo != "r1" || got.TradeRefundNo != "rp1" || got.TradeNo != "p1" || got.Channel != r.RefundChannel_ORIGINAL {
				t.Fatalf("unexpected refund: %+v", got)
			}
		})
	}
}
func TestMalformedCallbacks(t *testing.T) {
	for _, body := range []string{`{`, `{"sign":{}}`, `{"order_status":true}`, strings.Repeat("a", (1<<20)+1)} {
		t.Run("invalid body", func(t *testing.T) {
			req := httptest.NewRequest("POST", "/notify", strings.NewReader(body))
			if _, err := chengxinfu.CallbackPaymentParse(context.Background(), callbackConfig(), req); err == nil {
				t.Fatal("malformed callback accepted")
			}
		})
	}
	for _, body := range []string{"sign=abc&sign=def", "x=%zz"} {
		t.Run("invalid form", func(t *testing.T) {
			req := httptest.NewRequest("POST", "/notify", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if _, err := chengxinfu.CallbackPaymentParse(context.Background(), callbackConfig(), req); err == nil {
				t.Fatal("invalid form accepted")
			}
		})
	}
	if _, err := chengxinfu.CallbackPaymentParse(context.Background(), callbackConfig(), nil); err == nil {
		t.Fatal("nil request accepted")
	}
	for _, extra := range []string{`{`, `{}`, `{"mer_no":"merchant1"}`} {
		req := httptest.NewRequest("POST", "/notify", strings.NewReader(`{}`))
		if _, err := chengxinfu.CallbackPaymentParse(context.Background(), config.Config{Extra: extra}, req); err == nil {
			t.Fatal("invalid callback configuration accepted")
		}
	}
}
func TestInputValidationDoesNotSendRequests(t *testing.T) {
	pub, priv := keypair(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		t.Error("invalid input sent to payment server")
		http.Error(w, "unexpected request", 500)
	}))
	defer server.Close()
	c := config.Config{ApiHost: server.URL, Cert: config.Cert{PublicKey: pub, CertPrivateKey: priv}, Extra: `{"organiz_no":"org1","mer_no":"merchant1","mer_code":"code1","term_code":"term1"}`}
	pay, err := sdk.Payment(channel.Channel_Chengxinfu, opts.WithAcquirer(c), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_JSAPI))
	if err != nil {
		t.Fatal(err)
	}
	refund, err := sdk.Refund(channel.Channel_Chengxinfu, opts.WithAcquirer(c), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_JSAPI))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"order", "amount", "payer", "notify", "currency"} {
		t.Run("payment/"+field, func(t *testing.T) {
			req := &dto.PayOrder{Order: dto.Order{OrderNo: "o1", PayAmount: dto.Amount{Total: 100, Currency: "CNY"}}, Payer: dto.Payer{OpenID: "openid"}, NotifyUrl: "https://example.test"}
			switch field {
			case "order":
				req.Order.OrderNo = ""
			case "amount":
				req.Order.PayAmount.Total = 0
			case "payer":
				req.Payer.OpenID = ""
			case "notify":
				req.NotifyUrl = ""
			case "currency":
				req.Order.PayAmount.Currency = "USD"
			}
			if _, err := pay.Pay(context.Background(), req); err == nil {
				t.Fatal("invalid payment accepted")
			}
		})
	}
	for _, field := range []string{"nil", "refund", "order", "amount", "currency"} {
		t.Run("refund/"+field, func(t *testing.T) {
			req := &dto.RefundRequest{RefundNo: "r1", OrderNo: "o1", Amount: dto.Amount{Total: 100, Currency: "CNY"}}
			switch field {
			case "nil":
				req = nil
			case "refund":
				req.RefundNo = ""
			case "order":
				req.OrderNo = ""
			case "amount":
				req.Amount.Total = -1
			case "currency":
				req.Amount.Currency = "USD"
			}
			if _, err := refund.Refund(context.Background(), req); err == nil {
				t.Fatal("invalid refund accepted")
			}
		})
	}
	if err := pay.Close(context.Background(), dto.CloseQuery{}); err == nil {
		t.Fatal("empty close accepted")
	}
	if _, err := refund.Query(context.Background(), dto.RefundQuery{}); err == nil {
		t.Fatal("empty refund query accepted")
	}
	if _, err := pay.Complete(context.Background(), nil); err == nil {
		t.Fatal("unsupported Complete accepted")
	}
	if _, err := sdk.Refund(channel.Channel_Chengxinfu, opts.WithAcquirer(c), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_H5)); err == nil {
		t.Fatal("unsupported refund product accepted")
	}
}
