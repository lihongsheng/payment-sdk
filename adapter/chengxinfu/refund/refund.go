package refund

import (
	"context"
	"fmt"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu"
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/model"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	driver "github.com/lihongsheng/payment-sdk/driver/iface"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
	r "github.com/lihongsheng/payment-sdk/enum/refund"
	"net/http"
	"strings"
	"time"
)

// Refund 将退款申请及退款查询适配到统一 driver.Refund 接口。
type Refund struct{ *chengxinfu.Api }

var _ driver.Refund = (*Refund)(nil)

// NewRefund 校验支持的支付产品，并复用渠道配置与协议客户端。
func NewRefund(c config.Config, product p.PaymentProduct, payment p.Payment) (driver.Refund, error) {
	if ce.Payway(payment, product) == "" {
		return nil, fmt.Errorf("chengxinfu: unsupported payment/product")
	}
	// 仅在支付/退款入口补默认地址，公共客户端及将来的转账入口不继承该默认值。
	if strings.TrimSpace(c.ApiHost) == "" {
		c.ApiHost = ce.DefaultPaymentRefundAPIHost
	}
	api, e := chengxinfu.NewApi(c)
	if e != nil {
		return nil, e
	}
	return &Refund{api}, nil
}

// detail 转换退款结果；原商户支付订单号由调用方保留。处理中未返回金额时，零值仅作为占位。
func detail(out *model.Result, raw, orderNo string) (*dto.RefundDetail, error) {
	amountText := out.RefundAmt
	if amountText == "" && out.RefundStatus == model.Text(ce.RefundStateProcessing) {
		amountText = "0.00"
	}
	amount, e := model.Cents(amountText)
	if e != nil {
		return nil, e
	}
	t, e := chengxinfu.ParseTime(out.RefundTime)
	if e != nil {
		return nil, e
	}
	// 退款时间可能出现在处理中或失败结果中，只有成功状态才写入统一成功时间。
	if out.RefundStatus != model.Text(ce.RefundStateSucceeded) {
		t = time.Time{}
	}
	return &dto.RefundDetail{RefundNo: out.MerOrderID, TradeRefundNo: out.RefundID, OrderNo: orderNo, TradeNo: out.OrderID, Channel: r.RefundChannel_ORIGINAL, Status: ce.RefundStatus(string(out.RefundStatus)), Amount: dto.Amount{Total: amount, Currency: "CNY"}, SuccessTime: t, OriginResponse: raw}, nil
}

// Refund 按独立商户退款单号发起退款，将 SDK 的分金额转换为平台的元金额。
func (a *Refund) Refund(ctx context.Context, req *dto.RefundRequest) (*dto.RefundDetail, error) {
	if req == nil || req.RefundNo == "" || req.Amount.Total <= 0 || (req.OrderNo == "" && req.TradeNo == "") {
		return nil, fmt.Errorf("chengxinfu: refund identifier, order identifier and positive amount required")
	}
	if req.Amount.Currency != "" && req.Amount.Currency != "CNY" {
		return nil, fmt.Errorf("chengxinfu: only CNY supported")
	}
	out, raw, e := a.Client.Post(ctx, "/industrial/refund/order", model.RefundRequest{QueryRequest: model.QueryRequest{Merchant: a.Merchant(), OrderID: req.TradeNo, MerOrderID: req.OrderNo}, RefundNo: req.RefundNo, Amount: model.Amount(req.Amount.Total), NotifyURL: req.NotifyUrl})
	if e != nil {
		return nil, e
	}
	if out.MerOrderID == "" {
		out.MerOrderID = req.RefundNo
	}
	return detail(out, raw, req.OrderNo)
}

// Query 使用商户退款单号查询终态，避免与原支付订单号混淆。
func (a *Refund) Query(ctx context.Context, req dto.RefundQuery) (*dto.RefundDetail, error) {
	if req.RefundNo == "" {
		return nil, fmt.Errorf("chengxinfu: refund number required")
	}
	out, raw, e := a.Client.Post(ctx, "/industrial/refundQuery/order", model.RefundQuery{Merchant: a.Merchant(), MerOrderID: req.RefundNo})
	if e != nil {
		return nil, e
	}
	if out.MerOrderID == "" {
		out.MerOrderID = req.RefundNo
	}
	return detail(out, raw, req.OrderNo)
}

func (a *Refund) IsSupportCallback() bool { return true }
func (a *Refund) Callback(ctx context.Context, req *http.Request) (*dto.CallbackRefundDetail, error) {
	d, err := a.ParseRefund(req)
	if err == nil {
		d.Response = ce.CallbackSuccess
	}
	return d, err
}
