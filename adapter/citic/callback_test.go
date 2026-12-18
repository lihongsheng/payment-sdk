package citic_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/singer-stack-lab/payment-sdk"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/config"
	ch "github.com/singer-stack-lab/payment-sdk/enum/channel"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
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
	detail, e := sdk.CallbackPaymentParse(context.Background(), ch.Channel_Citic, g.Config, req)
	if e != nil {
		t.Fatal(e)
	}
	if detail.Status != p.Status_Success || detail.OrderNo != "ORDER_123" || detail.TradeNo != "BANK-123" || detail.PayAmount.Total != 123 || detail.SuccessTime == 0 || detail.BankType != "CFT" {
		t.Fatalf("%+v", detail)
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
	if _, e = sdk.CallbackRefundParse(context.Background(), ch.Channel_Citic, g.Config, req); e == nil {
		t.Fatal("undocumented refund callback accepted")
	}
}

func TestFactoriesAndConfiguration(t *testing.T) {
	g := testutil.New(t, func(*http.Request, map[string]any) any { return nil })
	for _, payment := range []p.Payment{p.Payment_Wxpay, p.Payment_Alipay} {
		for _, product := range []p.PaymentProduct{p.PaymentProduct_JSAPI, p.PaymentProduct_LITE} {
			if _, e := sdk.NewPay(g.Config, ch.Channel_Citic, payment, product); e != nil {
				t.Fatal(e)
			}
			if _, e := sdk.NewRefund(g.Config, ch.Channel_Citic, payment, product); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e := sdk.NewPay(g.Config, ch.Channel_Citic, p.Payment_Wxpay, p.PaymentProduct_H5); e == nil {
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
