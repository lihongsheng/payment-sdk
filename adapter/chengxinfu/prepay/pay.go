package prepay

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu"
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/model"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	driver "github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/action"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
	errors2 "github.com/lihongsheng/payment-sdk/errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Pay 将程心付 JSAPI 支付能力适配到统一 driver.Pay 接口。
type Pay struct {
	*chengxinfu.Api
	// product 统一支付产品，例如 JSAPI 或 LITE。
	product p.PaymentProduct
	// payment 统一支付方式，例如微信或支付宝。
	payment p.Payment
}

var _ driver.Pay = (*Pay)(nil)

// NewPay 先校验产品映射，避免将未支持的支付产品发送到平台。
func NewPay(c config.Config, product p.PaymentProduct, payment p.Payment) (driver.Pay, error) {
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
	return &Pay{api, product, payment}, nil
}

// Pay 返回前端调起参数；下单成功仍为 Pending，最终支付状态由查询或回调确认。
func (a *Pay) Pay(ctx context.Context, req *dto.PayOrder) (*dto.PayResponse, error) {
	if req == nil || req.Order.OrderNo == "" || req.Order.PayAmount.Total <= 0 || req.Payer.OpenID == "" || req.NotifyUrl == "" {
		return nil, fmt.Errorf("chengxinfu: order, positive amount, open_id and notifyurl are required")
	}
	if req.Order.PayAmount.Currency != "" && req.Order.PayAmount.Currency != "CNY" {
		return nil, fmt.Errorf("chengxinfu: only CNY supported")
	}
	// 官方常见问题要求传入 order_ip 或经纬度；当前统一 DTO 仅提供客户端 IP，禁止静默漏传或伪造。
	if req.SceneInfo == nil || net.ParseIP(req.SceneInfo.ClientIp) == nil {
		return nil, fmt.Errorf("chengxinfu: valid SceneInfo.ClientIp is required for order_ip")
	}
	in := model.PaymentRequest{Merchant: a.Merchant(), MerCode: a.Extra.MerCode, TermCode: a.Extra.TermCode, PaywayCode: ce.Payway(a.payment, a.product), OpenID: req.Payer.OpenID, MerOrderID: req.Order.OrderNo, OrderAmt: model.Amount(req.Order.PayAmount.Total), OrderTitle: req.Order.Subject, NotifyURL: req.NotifyUrl, SubAppID: req.Payer.AppID}
	if req.SceneInfo != nil {
		in.OrderIP = req.SceneInfo.ClientIp
	}
	out, raw, e := a.Client.Post(ctx, "/industrial/payment/order", in)
	if e != nil {
		return nil, e
	}
	if out.OrderID == "" {
		return nil, fmt.Errorf("chengxinfu: missing order_id")
	}
	actionParams := map[string]string{}
	if a.payment == p.Payment_Wechat {
		params := map[string]any{}
		if e = json.Unmarshal([]byte(out.WxJSAPI), &params); e != nil {
			return nil, fmt.Errorf("chengxinfu: invalid wxjsapistr: %w", e)
		}
		for _, k := range []string{"appId", "timeStamp", "nonceStr", "package", "signType", "paySign"} {
			// 忽略无关扩展字段，只复制微信调起所需参数；时间戳兼容平台返回 JSON 数字。
			switch value := params[k].(type) {
			case string:
				actionParams[k] = value
			case float64:
				if k != "timeStamp" {
					return nil, fmt.Errorf("chengxinfu: invalid WeChat parameter %s", k)
				}
				actionParams[k] = strconv.FormatFloat(value, 'f', -1, 64)
			case nil:
			default:
				return nil, fmt.Errorf("chengxinfu: invalid WeChat parameter %s", k)
			}
			if actionParams[k] == "" {
				return nil, fmt.Errorf("chengxinfu: missing WeChat parameter %s", k)
			}
		}
		// package 必须包含有效预支付标识，避免返回无法调起的微信支付参数。
		packageParams, err := url.ParseQuery(actionParams["package"])
		if err != nil {
			return nil, errors2.ErrorSystemError("parse SdkPackage error").WithCause(err)
		}
		prepayID := packageParams[action.PrepayID]
		if len(prepayID) == 0 || prepayID[0] == "" {
			return nil, errors2.ErrorSystemError("chengxinfu not return prepayID")
		}
	} else {
		if out.TradeNo == "" {
			return nil, fmt.Errorf("chengxinfu: missing Alipay tradeNo")
		}
		actionParams["tradeNO"] = out.TradeNo
	}
	return &dto.PayResponse{OrderNo: req.Order.OrderNo, TradeNo: out.OrderID, PayAmount: dto.Amount{Total: req.Order.PayAmount.Total, Currency: "CNY"}, Status: p.Status_Pending, PaymentProduct: a.product.String(), OriginResponse: raw, Action: dto.Action{Action: action.Action_Prepay.String(), Parameters: actionParams}}, nil
}

// Query 使用商户或平台订单号查询；DTO.TradeNo 始终映射为平台 order_id，e92/e99 结果码映射为关单。
func (a *Pay) Query(ctx context.Context, req dto.Query) (*dto.PayDetail, error) {
	if req.OrderNo == "" && req.TradeNo == "" {
		return nil, fmt.Errorf("chengxinfu: order identifier required")
	}
	out, raw, e := a.Client.Post(ctx, "/industrial/query/order", model.QueryRequest{Merchant: a.Merchant(), OrderID: req.TradeNo, MerOrderID: req.OrderNo})
	if e != nil {
		return nil, e
	}
	amount, e := model.Cents(out.OrderAmt)
	if e != nil {
		return nil, e
	}
	t, e := chengxinfu.ParseTime(out.TradeTime)
	if e != nil {
		return nil, e
	}
	unix := int64(0)
	if !t.IsZero() {
		unix = t.Unix()
	}
	status := ce.PaymentStatus(string(out.OrderStatus))
	if out.ResultCode == "e92" || out.ResultCode == "e99" {
		status = p.Status_Close
	}
	return &dto.PayDetail{OrderNo: out.MerOrderID, TradeNo: out.OrderID, PayAmount: dto.Amount{Total: amount, Currency: "CNY"}, Status: status, SuccessTime: unix, PaymentProduct: a.product.String(), OriginResponse: raw}, nil
}

// Close 关闭未完成的 JSAPI 订单，使用专用关单接口。
func (a *Pay) Close(ctx context.Context, req dto.CloseQuery) error {
	if req.OrderNo == "" && req.TradeNo == "" {
		return fmt.Errorf("chengxinfu: order identifier required")
	}
	_, _, e := a.Client.Post(ctx, "/industrial/close/order", model.QueryRequest{Merchant: a.Merchant(), OrderID: req.TradeNo, MerOrderID: req.OrderNo})
	return e
}

// Complete 无对应的平台能力，明确返回不支持。
func (a *Pay) Complete(context.Context, *dto.PayOrder) (*dto.PayResponse, error) {
	return nil, errors2.ErrorNoSupport("chengxinfu: Complete is unsupported")
}

func (a *Pay) Callback(ctx context.Context, req *http.Request) (*dto.CallbackPayDetail, error) {
	d, err := a.ParsePayment(req)
	if err != nil {
		return nil, err
	}
	d.PaymentProduct = a.product.String()
	d.Response = ce.CallbackSuccess
	return d, err
}
