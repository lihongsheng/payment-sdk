// Package prepay 将中信微信、支付宝 JSAPI 和小程序支付适配到统一接口。
package prepay

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/lihongsheng/payment-sdk/adapter/citic"
	ce "github.com/lihongsheng/payment-sdk/adapter/citic/enum"
	"github.com/lihongsheng/payment-sdk/adapter/citic/model"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	driver "github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/action"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
	errors2 "github.com/lihongsheng/payment-sdk/errors"
)

// Pay 为中信支付适配器。
type Pay struct {
	*citic.Api
	// product 为本次支付的 JSAPI 或小程序产品。
	product p.PaymentProduct
	// payment 为微信或支付宝支付方式。
	payment p.Payment
}

var _ driver.Pay = (*Pay)(nil)

// NewPay 拒绝不在本次接入范围内的支付产品。
func NewPay(c config.Config, product p.PaymentProduct, payment p.Payment) (driver.Pay, error) {
	if !ce.Supported(payment, product) {
		return nil, errors2.ErrorNoSupport("citic: unsupported payment/product")
	}
	api, err := citic.NewApi(c)
	if err != nil {
		return nil, err
	}
	return &Pay{api, product, payment}, nil
}

// Pay 创建预支付订单。JSAPI 响应不保证包含平台订单号，后续可按商户订单号查询。
func (a *Pay) Pay(ctx context.Context, req *dto.PayOrder) (*dto.PayResponse, error) {
	if req == nil || req.Order.OrderNo == "" || req.Order.Subject == "" || req.Order.PayAmount.Total <= 0 || req.Payer.OpenID == "" || req.NotifyUrl == "" {
		return nil, fmt.Errorf("citic: order number, subject, positive amount, payer ID and notify URL are required")
	}
	if req.Order.PayAmount.Currency != "" && req.Order.PayAmount.Currency != ce.CurrencyCNY {
		return nil, fmt.Errorf("citic: only CNY supported")
	}
	if req.SceneInfo == nil {
		return nil, fmt.Errorf("citic: SceneInfo is required")
	}
	// 两处终端 IP 使用同一地址，兼容仅传 ClientIp 的调用方。
	clientIP := cmp.Or(req.SceneInfo.RealClientIP, req.SceneInfo.ClientIp)
	if net.ParseIP(clientIP) == nil {
		return nil, fmt.Errorf("citic: invalid SceneInfo.RealClientIP or ClientIp")
	}
	if a.Extra.TerminalID == "" || a.Extra.AppVersion == "" {
		return nil, fmt.Errorf("citic: terminal_id and app_version are required for payment")
	}
	terminal := model.Terminal{Type: a.Extra.TerminalType, ID: a.Extra.TerminalID, AppVersion: a.Extra.AppVersion, SerialNo: a.Extra.TerminalSerialNo, Location: a.Extra.DeviceLocation, IP: clientIP}
	term, err := json.Marshal(terminal)
	if err != nil {
		return nil, err
	}
	in := model.PayRequest{Merchant: a.Merchant(), OutTradeNo: req.Order.OrderNo, Body: req.Order.Subject, TotalFee: req.Order.PayAmount.Total, NotifyURL: req.NotifyUrl, MchCreateIP: clientIP, TerminalInfo: string(term), DeviceInfo: req.SceneInfo.DeviceID, DeviceLocation: a.Extra.DeviceLocation, Attach: req.PassBackParams}
	if req.TimeExpire > 0 {
		created := req.Order.CreateAt
		if created.IsZero() {
			created = time.Now()
		}
		expiry := time.Unix(req.TimeExpire, 0)
		if !expiry.After(created) {
			return nil, fmt.Errorf("citic: expiry must be after order creation")
		}
		in.TimeStart = created.In(citic.Beijing).Format(citic.TimeLayout)
		in.TimeExpire = expiry.In(citic.Beijing).Format(citic.TimeLayout)
	}
	code := ce.TranAlipayJSAPI
	if a.payment == p.Payment_Wechat {
		code = ce.TranWechatJSAPI
		in.IsRaw = ce.FlagYes
		in.SubOpenID = req.Payer.OpenID
		in.SubAppID = req.Payer.AppID
		if in.SubAppID == "" {
			in.SubAppID = a.AppID
		}
		if in.SubAppID == "" {
			return nil, fmt.Errorf("citic: WeChat AppID is required")
		}
		if a.product == p.PaymentProduct_LITE {
			in.IsMinipg = ce.FlagYes
		}
	} else {
		in.BuyerID = req.Payer.OpenID
	}
	out, raw, err := a.Client.Post(ctx, code, in)
	if err != nil {
		return nil, err
	}
	if out.OutTradeNo != "" && out.OutTradeNo != req.Order.OrderNo {
		return nil, fmt.Errorf("citic: payment order mismatch")
	}
	params, err := actionParams(out.PayInfo, a.payment)
	if err != nil {
		return nil, err
	}
	return &dto.PayResponse{OrderNo: req.Order.OrderNo, TradeNo: out.TransactionID, PayAmount: dto.Amount{Total: req.Order.PayAmount.Total, Currency: ce.CurrencyCNY}, Status: p.Status_Pending, PaymentProduct: a.product.String(), Action: dto.Action{Action: action.Action_Prepay.String(), Parameters: params}, OriginResponse: raw}, nil
}

// actionParams 仅复制调起所需字段，忽略平台新增的其他类型扩展字段。
func actionParams(info model.JSONValue, payment p.Payment) (map[string]string, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(info, &values); err != nil {
		return nil, fmt.Errorf("citic: invalid payInfo: %w", err)
	}
	params := map[string]string{}
	if payment == p.Payment_Alipay {
		for _, k := range []string{"tradeNO", "tradeNo", "trade_no"} {
			if b := values[k]; len(b) > 0 {
				var s string
				if err := json.Unmarshal(b, &s); err != nil {
					return nil, fmt.Errorf("citic: invalid Alipay trade number")
				}
				if s != "" {
					params["tradeNO"] = s
					return params, nil
				}
			}
		}
		return nil, fmt.Errorf("citic: missing Alipay trade number in payInfo")
	}
	for _, k := range []string{"appId", "timeStamp", "nonceStr", "package", "signType", "paySign"} {
		b := values[k]
		var s string
		if len(b) > 0 && b[0] == '"' {
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, err
			}
		} else if k == "timeStamp" {
			var n json.Number
			if err := json.Unmarshal(b, &n); err != nil {
				return nil, fmt.Errorf("citic: invalid WeChat timeStamp")
			}
			if _, err := n.Int64(); err != nil {
				return nil, fmt.Errorf("citic: invalid WeChat timeStamp")
			}
			s = n.String()
		}
		if s == "" {
			return nil, fmt.Errorf("citic: missing or invalid WeChat parameter %s", k)
		}
		params[k] = s
	}
	pkg, err := url.ParseQuery(params["package"])
	if err != nil || pkg.Get(action.PrepayID) == "" {
		return nil, fmt.Errorf("citic: missing or invalid WeChat prepay_id")
	}
	return params, nil
}

// Query 按平台号或商户号查询支付结果，平台号同时存在时优先。
func (a *Pay) Query(ctx context.Context, req dto.Query) (*dto.PayDetail, error) {
	if req.OrderNo == "" && req.TradeNo == "" {
		return nil, fmt.Errorf("citic: order identifier required")
	}
	out, raw, err := a.Client.Post(ctx, ce.TranQuery, model.QueryRequest{Merchant: a.Merchant(), OutTradeNo: req.OrderNo, TransactionID: req.TradeNo})
	if err != nil {
		return nil, err
	}
	if (req.TradeNo != "" && out.TransactionID != req.TradeNo) || (req.TradeNo == "" && out.OutTradeNo != req.OrderNo) {
		return nil, fmt.Errorf("citic: query order mismatch")
	}
	if out.TotalFee < 0 {
		return nil, fmt.Errorf("citic: negative payment amount")
	}
	status := ce.PaymentStatus(out.TradeState)
	var paid int64
	if status == p.Status_Success {
		stamp := out.TimeEnd
		if stamp == "" {
			stamp = out.GmtPayment
		}
		t, e := citic.ParseTime(stamp)
		if e != nil {
			return nil, e
		}
		if !t.IsZero() {
			paid = t.Unix()
		}
	}
	return &dto.PayDetail{OrderNo: out.OutTradeNo, TradeNo: out.TransactionID, PayAmount: dto.Amount{Total: int64(out.TotalFee), Currency: ce.CurrencyCNY}, Status: status, SuccessTime: paid, PaymentProduct: a.product.String(), BankType: out.BankType, OriginResponse: raw}, nil
}

// Close 按文档使用商户订单号关单；平台关单接口不支持只传平台交易号。
func (a *Pay) Close(ctx context.Context, req dto.CloseQuery) error {
	if req.OrderNo == "" {
		return fmt.Errorf("citic: OrderNo is required for close")
	}
	_, _, err := a.Client.Post(ctx, ce.TranClose, model.CloseRequest{Merchant: a.Merchant(), OutTradeNo: req.OrderNo})
	return err
}

// Complete 不在本次中信收单接入范围内。
func (a *Pay) Complete(context.Context, *dto.PayOrder) (*dto.PayResponse, error) {
	return nil, errors2.ErrorNoSupport("citic: Complete is unsupported")
}

func (a *Pay) Callback(ctx context.Context, req *http.Request) (*dto.CallbackPayDetail, error) {
	d, err := a.ParsePayment(req)
	if err != nil {
		return nil, err
	}
	d.PaymentProduct = a.product.String()
	d.ResponseHeaders, d.Response, err = a.SuccessResponse(req)
	return d, err
}
