package refund

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
	r "github.com/singer-stack-lab/payment-sdk/enum/refund"
)

func TestRefundAcceptedIsPending(t *testing.T) {
	for _, payment := range []p.Payment{p.Payment_Wxpay, p.Payment_Alipay} {
		t.Run(payment.String(), func(t *testing.T) {
			gateway := testutil.New(t, func(req *http.Request, in map[string]any) any {
				if req.Header.Get(ce.HeaderTranCode) != ce.TranRefund || in["outRefundNo"] != "REFUND_123" || in["totalFee"] != float64(123) || in["refundFee"] != float64(23) || in["opUserId"] != "711101000000001" || in["refundChannel"] != ce.RefundChannelOriginal {
					t.Errorf("refund request %v", in)
				}
				return map[string]any{"status": 0, "resultCode": 0, "mchId": "711101000000001", "outTradeNo": "ORDER_123", "transactionId": "BANK-123", "outRefundNo": "REFUND_123", "refundId": "BANK-REFUND", "refundFee": 23}
			})
			driver, e := NewRefund(gateway.Config, p.PaymentProduct_JSAPI, payment)
			if e != nil {
				t.Fatal(e)
			}
			out, e := driver.Refund(context.Background(), &dto.RefundRequest{RefundNo: "REFUND_123", OrderNo: "ORDER_123", TradeNo: "BANK-123", Amount: dto.Amount{Total: 23}, OrderAmount: dto.Amount{Total: 123}})
			if e != nil {
				t.Fatal(e)
			}
			if out.Status != r.Status_Pending || out.RefundNo != "REFUND_123" || out.TradeRefundNo != "BANK-REFUND" || out.Amount.Total != 23 || !out.SuccessTime.IsZero() {
				t.Fatalf("%+v", out)
			}
		})
	}
}

func TestRefundQueryMatchesRequestedRecord(t *testing.T) {
	for _, tc := range []struct {
		state string
		want  r.Status
	}{{ce.RefundSuccess, r.Status_Success}, {ce.RefundProcessing, r.Status_Pending}, {ce.RefundFail, r.Status_Failed}, {ce.RefundChange, r.Status_Abnormal}, {"NEW_STATE", r.Status_Status_UNKNOWN}} {
		t.Run(tc.state, func(t *testing.T) {
			gateway := testutil.New(t, func(req *http.Request, in map[string]any) any {
				if req.Header.Get(ce.HeaderTranCode) != ce.TranRefundQuery || in["outRefundNo"] != "REFUND_123" {
					t.Errorf("%v", in)
				}
				items := []map[string]any{{"outRefundNo": "OTHER", "refundId": "OTHER-BANK", "refundFee": 1, "refundStatus": ce.RefundSuccess}, {"outRefundNo": "REFUND_123", "refundId": "BANK-REFUND", "refundFee": "23", "refundStatus": tc.state, "refundTime": "20261214123456"}}
				b, _ := json.Marshal(items)
				return map[string]any{"status": "0", "resultCode": "0", "mchId": "711101000000001", "outTradeNo": "ORDER_123", "transactionId": "BANK-123", "refunds": string(b)}
			})
			driver, e := NewRefund(gateway.Config, p.PaymentProduct_LITE, p.Payment_Alipay)
			if e != nil {
				t.Fatal(e)
			}
			out, e := driver.Query(context.Background(), dto.RefundQuery{RefundNo: "REFUND_123", OrderNo: "ORDER_123"})
			if e != nil {
				t.Fatal(e)
			}
			if out.Status != tc.want || out.RefundNo != "REFUND_123" || out.Amount.Total != 23 || out.TradeRefundNo != "BANK-REFUND" {
				t.Fatalf("%+v", out)
			}
			if out.SuccessTime.IsZero() == (tc.want == r.Status_Success) {
				t.Fatal("wrong success time")
			}
		})
	}
}

func TestRefundValidationAndMissingRecord(t *testing.T) {
	gateway := testutil.New(t, func(*http.Request, map[string]any) any {
		return map[string]any{"status": "0", "resultCode": "0", "refunds": `[{"outRefundNo":"OTHER","refundFee":123}]`}
	})
	driver, e := NewRefund(gateway.Config, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if e != nil {
		t.Fatal(e)
	}
	for _, req := range []*dto.RefundRequest{nil, {}, {RefundNo: "R", OrderNo: "O", Amount: dto.Amount{Total: 124}, OrderAmount: dto.Amount{Total: 123}}, {RefundNo: "R", OrderNo: "O", Amount: dto.Amount{Total: 1, Currency: "USD"}, OrderAmount: dto.Amount{Total: 123}}} {
		if _, e := driver.Refund(context.Background(), req); e == nil {
			t.Fatal("invalid refund accepted")
		}
	}
	if _, e := driver.Query(context.Background(), dto.RefundQuery{RefundNo: "REFUND_123"}); e == nil {
		t.Fatal("matched unrelated refund")
	}
	if _, e := driver.Query(context.Background(), dto.RefundQuery{}); e == nil {
		t.Fatal("missing refund number accepted")
	}
}
