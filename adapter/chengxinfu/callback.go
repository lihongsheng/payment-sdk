package chengxinfu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/model"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	r "github.com/lihongsheng/payment-sdk/enum/refund"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// callbackValues 兼容 JSON 和表单通知，限制并保留请求体，验签后校验商户归属；业务方仍需核对订单金额及处理幂等。
func callbackValues(extra ce.Extra, req *http.Request) (map[string]string, string, error) {
	if extra.SignKey == "" {
		extra.SignKey = ce.DefaultSignKey
	}
	if extra.MerNo == "" {
		return nil, "", fmt.Errorf("chengxinfu: callback mer_no required")
	}
	if req == nil || req.Body == nil {
		return nil, "", fmt.Errorf("chengxinfu: missing callback body")
	}
	b, e := io.ReadAll(io.LimitReader(req.Body, (1<<20)+1))
	if e != nil {
		return nil, "", e
	}
	req.Body = io.NopCloser(bytes.NewReader(b))
	if len(b) > 1<<20 {
		return nil, "", fmt.Errorf("chengxinfu: callback too large")
	}
	values := map[string]string{}
	media, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if media == "application/x-www-form-urlencoded" {
		v, e := url.ParseQuery(string(b))
		if e != nil {
			return nil, "", e
		}
		for k, a := range v {
			if len(a) != 1 {
				return nil, "", fmt.Errorf("chengxinfu: duplicate callback field")
			}
			values[k] = a[0]
		}
	} else {
		var v map[string]json.RawMessage
		if e = json.Unmarshal(b, &v); e != nil {
			return nil, "", e
		}
		for k, b := range v {
			if string(b) == "null" {
				continue
			}
			var s string
			if len(b) > 0 && b[0] == '"' {
				if e = json.Unmarshal(b, &s); e != nil {
					return nil, "", e
				}
			} else {
				var n json.Number
				if e = json.Unmarshal(b, &n); e != nil {
					return nil, "", e
				}
				s = n.String()
			}
			values[k] = s
		}
	}
	if e = client.VerifyCallback(values, extra.SignKey); e != nil {
		return nil, "", e
	}
	if values["mer_no"] != extra.MerNo {
		return nil, "", fmt.Errorf("chengxinfu: callback merchant mismatch")
	}
	return values, string(b), nil
}

// CallbackPaymentParse 解析支付通知，统一 TradeNo 使用程心付 order_id。
func CallbackPaymentParse(_ context.Context, c config.Config, req *http.Request) (*dto.CallbackPayDetail, error) {
	var api Api
	if err := json.Unmarshal([]byte(c.Extra), &api.Extra); err != nil {
		return nil, err
	}
	return api.ParsePayment(req)
}

func (api *Api) ParsePayment(req *http.Request) (*dto.CallbackPayDetail, error) {
	v, raw, e := callbackValues(api.Extra, req)
	if e != nil {
		return nil, e
	}
	if v["mer_order_id"] == "" || v["order_id"] == "" {
		return nil, fmt.Errorf("chengxinfu: missing callback order")
	}
	amount, e := model.Cents(v["order_amt"])
	if e != nil {
		return nil, e
	}
	t, e := ParseTime(v["trade_time"])
	if e != nil {
		return nil, e
	}
	unix := int64(0)
	if !t.IsZero() {
		unix = t.Unix()
	}
	return &dto.CallbackPayDetail{OrderNo: v["mer_order_id"], TradeNo: v["order_id"], Status: ce.PaymentStatus(v["order_status"]), PayAmount: dto.Amount{Total: amount, Currency: "CNY"}, SuccessTime: unix, PaymentProduct: "JSAPI", OriginResponse: raw}, nil
}

// CallbackRefundParse 将通知中的原支付 order_id 映射到 TradeNo；通知未提供原商户支付订单号，OrderNo 留空，由业务方关联。
func CallbackRefundParse(_ context.Context, c config.Config, req *http.Request) (*dto.CallbackRefundDetail, error) {
	var api Api
	if err := json.Unmarshal([]byte(c.Extra), &api.Extra); err != nil {
		return nil, err
	}
	return api.ParseRefund(req)
}

func (api *Api) ParseRefund(req *http.Request) (*dto.CallbackRefundDetail, error) {
	v, raw, e := callbackValues(api.Extra, req)
	if e != nil {
		return nil, e
	}
	if strings.TrimSpace(v["refund_id"]) == "" || v["mer_order_id"] == "" {
		return nil, fmt.Errorf("chengxinfu: missing callback refund")
	}
	amount, e := model.Cents(v["refund_amt"])
	if e != nil {
		return nil, e
	}
	t, e := ParseTime(v["refund_time"])
	if e != nil {
		return nil, e
	}
	// 退款时间可能出现在处理中或失败结果中，只有成功状态才写入统一成功时间。
	if v["refund_status"] != ce.RefundStateSucceeded {
		t = time.Time{}
	}
	return &dto.CallbackRefundDetail{RefundNo: v["mer_order_id"], TradeRefundNo: v["refund_id"], TradeNo: v["order_id"], Status: ce.RefundStatus(v["refund_status"]), Channel: r.RefundChannel_ORIGINAL, Amount: dto.Amount{Total: amount, Currency: "CNY"}, SuccessTime: t, OriginResponse: raw}, nil
}
