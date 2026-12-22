package citic_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/lihongsheng/payment-sdk"
	"github.com/lihongsheng/payment-sdk/adapter/citic"
	ce "github.com/lihongsheng/payment-sdk/adapter/citic/enum"
	"github.com/lihongsheng/payment-sdk/adapter/citic/internal/testutil"
	opts "github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	ch "github.com/lihongsheng/payment-sdk/enum/channel"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
)

func TestCallbackAndEncryptedAcknowledgement(t *testing.T) {
	g := testutil.New(t, func(*http.Request, map[string]any) any { t.Error("callback must not request gateway"); return nil })
	payload := map[string]any{"status": 0, "result_code": "0", "pay_result": 0, "mch_id": g.Config.MchID, "out_trade_no": "ORDER_123", "transaction_id": "BANK-123", "total_fee": "123", "time_end": "20261214123456", "bank_type": "CFT"}
	makeRequest := func(v map[string]any) *http.Request {
		b, _ := json.Marshal(v)
		body, key, sig, e := g.Bank.Seal(b)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(body))
		req.Header.Set(ce.HeaderSessionKey, key)
		req.Header.Set(ce.HeaderSignature, sig)
		req.Header.Set(ce.HeaderTranCode, "notify")
		req.Header.Set(ce.HeaderVersion, ce.DefaultVersion)
		return req
	}
	req := makeRequest(payload)
	rawConfig, marshalErr := json.Marshal(g.Config)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if err := sdk.ValidateConfig(ch.Channel_Citic, string(rawConfig)); err != nil {
		t.Fatal(err)
	}
	pay, e := sdk.Payment(ch.Channel_Citic, opts.WithConfig(string(rawConfig)))
	if e != nil {
		t.Fatal(e)
	}
	detail, e := pay.Callback(context.Background(), req)
	if e != nil {
		t.Fatal(e)
	}
	if detail.Status != p.Status_Success || detail.OrderNo != "ORDER_123" || detail.TradeNo != "BANK-123" || detail.PayAmount.Total != 123 || detail.SuccessTime == 0 || detail.BankType != "CFT" {
		t.Fatalf("%+v", detail)
	}
	ack, err := g.Bank.Open(detail.Response, detail.ResponseHeaders.Get(ce.HeaderSessionKey), detail.ResponseHeaders.Get(ce.HeaderSignature))
	if err != nil || string(ack) != ce.CallbackSuccess {
		t.Fatalf("invalid SDK response: %v", err)
	}
	writer := httptest.NewRecorder()
	if e = citic.WriteCallbackSuccess(g.Config, writer, req); e != nil {
		t.Fatal(e)
	}
	plain, e := g.Bank.Open(writer.Body.String(), writer.Header().Get(ce.HeaderSessionKey), writer.Header().Get(ce.HeaderSignature))
	if e != nil {
		t.Fatal(e)
	}
	if string(plain) != ce.CallbackSuccess || writer.Code != 200 || writer.Header().Get(ce.HeaderMerchantNo) != "123456" || writer.Header().Get(ce.HeaderTranCode) != "notify" {
		t.Fatalf("ack %s headers %v", plain, writer.Header())
	}
	for _, tc := range []struct {
		name, key string
		value     any
	}{{"wrong merchant", "mch_id", "OTHER"}, {"failed payment", "pay_result", 1}, {"bad status", "status", 1}, {"bad result", "result_code", 1}, {"missing order", "out_trade_no", ""}, {"bad amount", "total_fee", -1}, {"bad time", "time_end", "invalid"}} {
		t.Run(tc.name, func(t *testing.T) {
			v := map[string]any{}
			for k, x := range payload {
				v[k] = x
			}
			v[tc.key] = tc.value
			if _, e := citic.CallbackPaymentParse(context.Background(), g.Config, makeRequest(v)); e == nil {
				t.Fatal("invalid callback accepted")
			}
		})
	}
	invalid := makeRequest(payload)
	invalid.Header.Set(ce.HeaderSignature, "bad")
	if _, e = citic.CallbackPaymentParse(context.Background(), g.Config, invalid); e == nil {
		t.Fatal("unverified callback accepted")
	}
	if _, e = citic.CallbackPaymentParse(context.Background(), g.Config, nil); e == nil {
		t.Fatal("nil callback accepted")
	}
	// 文档未定义退款回调，保持公共入口明确返回不支持，由退款查询确认最终状态。
	ref, e := sdk.Refund(ch.Channel_Citic, opts.WithAcquirer(g.Config))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ref.Callback(context.Background(), req); e == nil {
		t.Fatal("undocumented refund callback accepted")
	}
}

func TestFactoriesAndConfiguration(t *testing.T) {
	g := testutil.New(t, func(*http.Request, map[string]any) any { return nil })
	for _, payment := range []p.Payment{p.Payment_Wechat, p.Payment_Alipay} {
		for _, product := range []p.PaymentProduct{p.PaymentProduct_JSAPI, p.PaymentProduct_LITE} {
			if _, e := sdk.Payment(ch.Channel_Citic, opts.WithAcquirer(g.Config), opts.WithPayment(payment), opts.WithPaymentProduct(product)); e != nil {
				t.Fatal(e)
			}
			if _, e := sdk.Refund(ch.Channel_Citic, opts.WithAcquirer(g.Config), opts.WithPayment(payment), opts.WithPaymentProduct(product)); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e := sdk.Payment(ch.Channel_Citic, opts.WithAcquirer(g.Config), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_H5)); e == nil {
		t.Fatal("unsupported product accepted")
	}
	for _, c := range []config.Config{{}, {MchID: "m", Extra: "{"}, {MchID: "m", Extra: `{"merchant_no":"gateway"}`}} {
		if _, e := citic.NewApi(c); e == nil {
			t.Fatal("invalid config accepted")
		}
	}
	if ch.Channel_value["Citic"] != 8 || ch.Channel_Citic.String() != "Citic" {
		t.Fatal("channel enum mapping broken")
	}
}
