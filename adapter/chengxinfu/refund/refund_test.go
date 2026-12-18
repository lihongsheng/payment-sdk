package refund

import (
	"context"
	"errors"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
	"github.com/singer-stack-lab/payment-sdk/config"
	"github.com/singer-stack-lab/payment-sdk/driver/dto"
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
	r "github.com/singer-stack-lab/payment-sdk/enum/refund"

	"strings"
	"testing"
	"time"
)

// 灰度退款联调占位参数，替换为有效支付订单后可验证成功退款；退款号保持固定，便于重复查询。
const (
	// grayPaidOrderID 虚构的原支付平台订单号，用于验证协议和订单不存在的业务应答。
	grayPaidOrderID = "SDKMISSINGPAY202612110001"
	// grayRefundNo 商户退款单号，退款申请与查询共用，重复运行不随机生成新值。
	grayRefundNo = "SDKREFUND202612110001"
)

func request() *dto.RefundRequest {
	return &dto.RefundRequest{RefundNo: "r1", OrderNo: "m1", TradeNo: "p1", Amount: dto.Amount{Total: 123, Currency: "CNY"}, NotifyUrl: "https://example.test/refund"}
}

// TestRefundHTTPMock 同时验证退款申请和查询，保证商户退款单号不会被误用为原支付单号。
func TestRefundHTTPMock(t *testing.T) {
	for _, query := range []bool{false, true} {
		for _, state := range []string{ce.RefundStateProcessing, ce.RefundStateSucceeded, ce.RefundStateFailed, "unknown"} {
			t.Run(map[bool]string{false: "apply", true: "query"}[query]+"/"+state, func(t *testing.T) {
				code := ce.ResponseCodeSuccess
				if state == ce.RefundStateSucceeded {
					code = ce.ResponseCodeRefundSuccess
				}
				if state == ce.RefundStateProcessing {
					code = ce.ResponseCodeRefundProcessing
				}
				conf := testutil.New(t, testutil.Reply{Code: code, Result: model.Result{OrderID: "p1", MerOrderID: "r1", RefundID: "rp1", RefundAmt: "1.23", RefundStatus: model.Text(state), RefundTime: "2026-12-11 10:00:00"}, Request: func(path string, v map[string]string) {
					if query {
						if path != "/industrial/refundQuery/order" || v["mer_order_id"] != "r1" || v["order_id"] != "" {
							t.Errorf("incorrect refund query: %s %v", path, v)
						}
					} else {
						want := map[string]string{"order_id": "p1", "mer_order_id": "m1", "r_mer_order_id": "r1", "refund_amt": "1.23", "refund_notifyurl": "https://example.test/refund"}
						if path != "/industrial/refund/order" {
							t.Errorf("path=%s", path)
						}
						for k, s := range want {
							if v[k] != s {
								t.Errorf("%s=%q want %q", k, v[k], s)
							}
						}
					}
				}})
				adapter, err := NewRefund(conf, p.PaymentProduct_JSAPI, p.Payment_Wxpay)
				if err != nil {
					t.Fatal(err)
				}
				var got *dto.RefundDetail
				if query {
					got, err = adapter.Query(context.Background(), dto.RefundQuery{RefundNo: "r1", OrderNo: "m1"})
				} else {
					got, err = adapter.Refund(context.Background(), request())
				}
				if err != nil {
					t.Fatal(err)
				}
				wantState := map[string]r.Status{ce.RefundStateProcessing: r.Status_Pending, ce.RefundStateSucceeded: r.Status_Success, ce.RefundStateFailed: r.Status_Failed, "unknown": r.Status_Status_UNKNOWN}[state]
				if got.Status != wantState || got.Amount.Total != 123 || got.Amount.Currency != "CNY" || got.RefundNo != "r1" || got.OrderNo != "m1" || got.TradeNo != "p1" || got.TradeRefundNo != "rp1" || got.Channel != r.RefundChannel_ORIGINAL || got.OriginResponse == "" {
					t.Fatalf("unexpected refund: %+v", got)
				}
				if (state == ce.RefundStateSucceeded && got.SuccessTime.Unix() != 1796954400) || (state != ce.RefundStateSucceeded && !got.SuccessTime.IsZero()) {
					t.Fatal("incorrect Beijing time conversion")
				}
			})
		}
	}
}
func TestRefundPendingWithoutData(t *testing.T) {
	for _, query := range []bool{false, true} {
		t.Run(map[bool]string{false: "apply", true: "query"}[query], func(t *testing.T) {
			adapter, err := NewRefund(testutil.New(t, testutil.Reply{Code: ce.ResponseCodeRefundProcessing, EmptyData: true}), p.PaymentProduct_LITE, p.Payment_Alipay)
			if err != nil {
				t.Fatal(err)
			}
			var got *dto.RefundDetail
			if query {
				got, err = adapter.Query(context.Background(), dto.RefundQuery{RefundNo: "r1", OrderNo: "m1"})
			} else {
				got, err = adapter.Refund(context.Background(), request())
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != r.Status_Pending || got.RefundNo != "r1" || got.OrderNo != "m1" || got.Amount.Total != 0 || !got.SuccessTime.IsZero() {
				t.Fatalf("pending result lost: %+v", got)
			}
		})
	}
}
func TestRefundResponseErrors(t *testing.T) {
	cases := []struct{ name, amount, date, code, want string }{
		{"invalid amount", "bad", "", ce.ResponseCodeSuccess, "invalid"},
		{"invalid date", "1.23", "bad", ce.ResponseCodeSuccess, "parsing time"},
		{"business failure", "", "", ce.ResponseCodeRefundFailed, ce.ResponseCodeRefundFailed},
	}
	for _, tc := range cases {
		for _, query := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "/apply", true: "/query"}[query], func(t *testing.T) {
				adapter, err := NewRefund(testutil.New(t, testutil.Reply{Code: tc.code, Result: model.Result{RefundAmt: tc.amount, RefundTime: tc.date}}), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
				if err != nil {
					t.Fatal(err)
				}
				if query {
					_, err = adapter.Query(context.Background(), dto.RefundQuery{RefundNo: "r1"})
				} else {
					_, err = adapter.Refund(context.Background(), request())
				}
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("error=%v want %s", err, tc.want)
				}
			})
		}
	}
}
func TestRefundValidation(t *testing.T) {
	adapter := &Refund{}
	for _, field := range []string{"nil", "refund", "order", "amount", "currency"} {
		t.Run(field, func(t *testing.T) {
			req := request()
			switch field {
			case "nil":
				req = nil
			case "refund":
				req.RefundNo = ""
			case "order":
				req.OrderNo = ""
				req.TradeNo = ""
			case "amount":
				req.Amount.Total = -1
			case "currency":
				req.Amount.Currency = "USD"
			}
			if _, err := adapter.Refund(context.Background(), req); err == nil {
				t.Fatal("invalid refund accepted")
			}
		})
	}
	if _, err := adapter.Query(context.Background(), dto.RefundQuery{}); err == nil {
		t.Fatal("empty query accepted")
	}
	if _, err := NewRefund(config.Config{}, p.PaymentProduct_H5, p.Payment_Wxpay); err == nil {
		t.Fatal("unsupported product accepted")
	}
	if _, err := NewRefund(config.Config{}, p.PaymentProduct_JSAPI, p.Payment_Wxpay); err == nil {
		t.Fatal("invalid configuration accepted")
	}
}
func TestRefundCancelledRequests(t *testing.T) {
	adapter, err := NewRefund(testutil.New(t, testutil.Reply{}), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = adapter.Refund(ctx, request()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Refund error=%v", err)
	}
	if _, err = adapter.Query(ctx, dto.RefundQuery{RefundNo: "r1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Query error=%v", err)
	}
}

// TestRefundGrayCreate 使用 Java Demo 灰度域名对指定已支付订单真实申请 0.01 元退款。
// 参数直接使用本文件常量；虚构订单返回明确业务错误也可用于协议校验。
func TestRefundGrayCreate(t *testing.T) {
	const grayURL = "https://qr.chengxinfu.com"

	paidOrderID := grayPaidOrderID
	refundNo := grayRefundNo
	adapter, err := NewRefund(testutil.GrayConfig(t, grayURL), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	got, err := adapter.Refund(ctx, &dto.RefundRequest{TradeNo: paidOrderID, RefundNo: refundNo, Amount: dto.Amount{Total: 1, Currency: "CNY"}})
	if err != nil {
		testutil.CheckGrayBusinessResult(t, err, "退款申请")
		return
	}
	if got.RefundNo != refundNo || got.Status == r.Status_Status_UNKNOWN || got.Status == r.Status_Failed {
		t.Fatalf("gray refund was not accepted: %+v", got)
	}
	if got.Amount.Total != 1 && got.Status != r.Status_Pending {
		t.Fatalf("unexpected refunded amount: %d", got.Amount.Total)
	}
	t.Logf("gray URL=%s refund=%s platform refund=%s state=%s", grayURL, got.RefundNo, got.TradeRefundNo, got.Status)
}

// TestRefundGrayQuery 根据商户退款单号真实查询灰度退款结果，不再次申请退款。
func TestRefundGrayQuery(t *testing.T) {
	const grayURL = "https://qr.chengxinfu.com"

	refundNo := grayRefundNo
	adapter, err := NewRefund(testutil.GrayConfig(t, grayURL), p.PaymentProduct_JSAPI, p.Payment_Wxpay)
	if err != nil {
		testutil.CheckGrayBusinessResult(t, err, "退款查询")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	got, err := adapter.Query(ctx, dto.RefundQuery{RefundNo: refundNo})
	if err != nil {
		testutil.CheckGrayBusinessResult(t, err, "退款查询")
		return
	}
	if got.RefundNo != refundNo || got.Status == r.Status_Status_UNKNOWN {
		t.Fatalf("invalid gray refund query: %+v", got)
	}
	t.Logf("gray URL=%s refund=%s state=%s", grayURL, got.RefundNo, got.Status)
}
