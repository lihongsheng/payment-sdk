// Package refund 适配中信原路退款申请及退款查询。
package refund

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/lihongsheng/payment-sdk/adapter/citic"
	ce "github.com/lihongsheng/payment-sdk/adapter/citic/enum"
	"github.com/lihongsheng/payment-sdk/adapter/citic/model"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	driver "github.com/lihongsheng/payment-sdk/driver/iface"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
	r "github.com/lihongsheng/payment-sdk/enum/refund"
	errors2 "github.com/lihongsheng/payment-sdk/errors"
)

// Refund 为中信原路退款适配器，最终状态必须通过退款查询确认。
type Refund struct{ *citic.Api }

var _ driver.Refund = (*Refund)(nil)

// NewRefund 支持微信和支付宝 JSAPI 及小程序的原路退款。
func NewRefund(c config.Config, product p.PaymentProduct, payment p.Payment) (driver.Refund, error) {
	if !ce.Supported(payment, product) {
		return nil, errors2.ErrorNoSupport("citic: unsupported payment/product")
	}
	api, err := citic.NewApi(c)
	if err != nil {
		return nil, err
	}
	return &Refund{api}, nil
}

// Refund 仅表示平台成功受理退款，不把 resultCode=0 直接当作退款到账。
func (a *Refund) Refund(ctx context.Context, req *dto.RefundRequest) (*dto.RefundDetail, error) {
	if req == nil || req.RefundNo == "" || (req.OrderNo == "" && req.TradeNo == "") || req.Amount.Total <= 0 || req.OrderAmount.Total < req.Amount.Total {
		return nil, fmt.Errorf("citic: refund number, order identifier and valid original/refund amounts required")
	}
	if (req.Amount.Currency != "" && req.Amount.Currency != ce.CurrencyCNY) || (req.OrderAmount.Currency != "" && req.OrderAmount.Currency != ce.CurrencyCNY) {
		return nil, fmt.Errorf("citic: only CNY supported")
	}
	in := model.RefundRequest{QueryRequest: model.QueryRequest{Merchant: a.Merchant(), OutTradeNo: req.OrderNo, TransactionID: req.TradeNo}, OutRefundNo: req.RefundNo, TotalFee: req.OrderAmount.Total, RefundFee: req.Amount.Total, OpUserID: a.MchID, RefundChannel: ce.RefundChannelOriginal}
	out, raw, err := a.Client.Post(ctx, ce.TranRefund, in)
	if err != nil {
		return nil, err
	}
	if out.OutRefundNo != "" && out.OutRefundNo != req.RefundNo {
		return nil, fmt.Errorf("citic: refund number mismatch")
	}
	if (req.TradeNo != "" && out.TransactionID != "" && out.TransactionID != req.TradeNo) || (req.TradeNo == "" && out.OutTradeNo != "" && out.OutTradeNo != req.OrderNo) {
		return nil, fmt.Errorf("citic: refund payment order mismatch")
	}
	order := out.OutTradeNo
	if order == "" {
		order = req.OrderNo
	}
	trade := out.TransactionID
	if trade == "" {
		trade = req.TradeNo
	}
	return &dto.RefundDetail{RefundNo: req.RefundNo, TradeRefundNo: out.RefundID, OrderNo: order, TradeNo: trade, Channel: r.RefundChannel_ORIGINAL, Status: r.Status_Pending, Amount: dto.Amount{Total: req.Amount.Total, Currency: ce.CurrencyCNY}, OriginResponse: raw}, nil
}

// Query 按独立退款单号查找对应记录，不误取同一支付单的其他部分退款。
func (a *Refund) Query(ctx context.Context, req dto.RefundQuery) (*dto.RefundDetail, error) {
	if req.RefundNo == "" {
		return nil, fmt.Errorf("citic: refund number required")
	}
	out, raw, err := a.Client.Post(ctx, ce.TranRefundQuery, model.RefundQuery{QueryRequest: model.QueryRequest{Merchant: a.Merchant(), OutTradeNo: req.OrderNo, TransactionID: req.TradeNo}, OutRefundNo: req.RefundNo})
	if err != nil {
		return nil, err
	}
	if (req.TradeNo != "" && out.TransactionID != req.TradeNo) || (req.TradeNo == "" && req.OrderNo != "" && out.OutTradeNo != req.OrderNo) {
		return nil, fmt.Errorf("citic: refund query payment order mismatch")
	}
	var items []model.RefundItem
	if err = json.Unmarshal(out.Refunds, &items); err != nil {
		return nil, fmt.Errorf("citic: invalid refunds: %w", err)
	}
	var found *model.RefundItem
	for i := range items {
		if items[i].OutRefundNo == req.RefundNo {
			if found != nil {
				return nil, fmt.Errorf("citic: duplicate refund record")
			}
			found = &items[i]
		}
	}
	if found == nil {
		return nil, fmt.Errorf("citic: requested refund not found")
	}
	if found.RefundFee < 0 {
		return nil, fmt.Errorf("citic: negative refund amount")
	}
	status := ce.RefundStatus(found.RefundStatus)
	var paid time.Time
	if status == r.Status_Success {
		paid, err = citic.ParseTime(found.RefundTime)
		if err != nil {
			return nil, err
		}
	}
	return &dto.RefundDetail{RefundNo: found.OutRefundNo, TradeRefundNo: found.RefundID, OrderNo: out.OutTradeNo, TradeNo: out.TransactionID, Channel: r.RefundChannel_ORIGINAL, Status: status, SuccessTime: paid, Amount: dto.Amount{Total: int64(found.RefundFee), Currency: ce.CurrencyCNY}, OriginResponse: raw}, nil
}

func (a *Refund) IsSupportCallback() bool { return false }
func (a *Refund) Callback(ctx context.Context, req *http.Request) (*dto.CallbackRefundDetail, error) {
	return nil, fmt.Errorf("citic: refund callback unsupported; query refund status")
}
