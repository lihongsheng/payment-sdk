package model

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Envelope 为公共报文；传输时 Data 是 Base64 密文字符串，Signature 是 RSA 加密的随机 AES 密钥。
type Envelope struct {
	// SerialNo 报文序列号，响应须与本次请求一致。
	SerialNo string `json:"serialNo"`
	// Version 协议版本，默认 1.0。
	Version string `json:"version"`
	// Timestamp 报文时间戳，格式为 yyyyMMddHHmmssSSS。
	Timestamp string `json:"timestamp"`
	// Data 业务数据节点，传输时为 Base64 编码的 AES 密文字符串。
	Data json.RawMessage `json:"data"`
	// Signature 经 RSA 加密并 Base64 编码的随机 AES 密钥。
	Signature string `json:"signature"`
	// Extras 公共报文附加参数，由平台原样返回。
	Extras interface{} `json:"extras"`
	// OrganizNo 合作机构渠道号。
	OrganizNo string `json:"organizNo,omitempty"`
	// Code 平台调用响应码，与业务订单状态分别判断。
	Code string `json:"code,omitempty"`
	// Msg 调用响应码对应的说明。
	Msg string `json:"msg,omitempty"`
}

// Merchant 为业务数据内的机构和内部商户标识，与外层 organizNo 同时上送。
type Merchant struct {
	// OrganizNo 合作机构渠道号。
	OrganizNo string `json:"organiz_no"`
	// MerNo 程心付内部商户号。
	MerNo string `json:"mer_no"`
}

// PaymentRequest 为 JSAPI 下单明文，金额采用元单位的两位小数字符串。
type PaymentRequest struct {
	Merchant
	// MerCode 入网返回的商户号。
	MerCode string `json:"mer_code"`
	// TermCode 入网返回的终端号。
	TermCode string `json:"term_code"`
	// PaywayCode 支付方式代码，由支付方式和产品映射得到。
	PaywayCode string `json:"payway_code"`
	// OpenID 微信 openid 或支付宝用户标识。
	OpenID string `json:"open_id"`
	// MerOrderID 商户订单号；退款请求和退款结果中表示商户退款单号，支付场景中表示商户支付订单号。
	MerOrderID string `json:"mer_order_id"`
	// OrderAmt 订单金额，单位元，采用十进制字符串。
	OrderAmt string `json:"order_amt"`
	// OrderTitle 订单标题，可选。
	OrderTitle string `json:"order_title,omitempty"`
	// NotifyURL 结果异步通知地址。
	NotifyURL string `json:"notifyurl"`
	// SubAppID 微信支付子应用 AppID。
	SubAppID string `json:"sub_appid,omitempty"`
	// OrderIP 下单客户端 IP，可选。
	OrderIP string `json:"order_ip,omitempty"`
}

// QueryRequest 用于原支付订单定位：OrderID 为程心付订单号，MerOrderID 为商户支付订单号；同时传入时平台优先使用 OrderID。
type QueryRequest struct {
	Merchant
	// OrderID 程心付原支付订单号，对应统一 DTO 的 TradeNo。
	OrderID string `json:"order_id,omitempty"`
	// MerOrderID 商户订单号；退款请求和退款结果中表示商户退款单号，支付场景中表示商户支付订单号。
	MerOrderID string `json:"mer_order_id,omitempty"`
}

// RefundRequest 中 RefundNo 是独立的商户退款单号，用于区分同一支付订单的多次部分退款。
type RefundRequest struct {
	QueryRequest
	// RefundNo 商户生成的唯一退款单号，对应请求字段 r_mer_order_id。
	RefundNo string `json:"r_mer_order_id"`
	// Amount 本次退款金额，单位元，采用两位小数字符串。
	Amount string `json:"refund_amt"`
	// NotifyURL 结果异步通知地址。
	NotifyURL string `json:"refund_notifyurl,omitempty"`
}

// RefundQuery.MerOrderID 必须是商户退款单号，不能传原支付订单号。
type RefundQuery struct {
	Merchant
	// MerOrderID 商户订单号；退款请求和退款结果中表示商户退款单号，支付场景中表示商户支付订单号。
	MerOrderID string `json:"mer_order_id"`
}

// Text 兼容平台以数字或字符串返回的状态。
type Text string

// UnmarshalJSON 将平台以数字或字符串返回的状态统一保存为文本。
func (t *Text) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*t = Text(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*t = Text(n.String())
	return nil
}

// Result 汇总解密后的支付与退款响应；TradeNo 是支付宝调起号，平台订单号始终使用 OrderID。
type Result struct {
	// OrderID 程心付原支付订单号，对应统一 DTO 的 TradeNo。
	OrderID string `json:"order_id"`
	// MerOrderID 商户订单号；退款请求和退款结果中表示商户退款单号，支付场景中表示商户支付订单号。
	MerOrderID string `json:"mer_order_id"`
	// TradeNo 支付宝下单返回的前端调起交易号，对应 tradeNo，区别于平台 order_id。
	TradeNo string `json:"tradeNo"`
	// WxJSAPI 微信前端调起参数的 JSON 字符串。
	WxJSAPI string `json:"wxjsapistr"`
	// OrderAmt 订单金额，单位元，采用十进制字符串。
	OrderAmt string `json:"order_amt"`
	// OrderStatus 平台原始支付状态，兼容数字和字符串。
	OrderStatus Text `json:"order_status"`
	// TradeTime 支付时间，按北京时间解析。
	TradeTime string `json:"trade_time"`
	// ResultCode 交易结果码，可用于识别关单或超时等结果。
	ResultCode string `json:"result_code"`
	// RefundID 程心付退款订单号，同一支付订单可对应多个退款单。
	RefundID string `json:"refund_id"`
	// RefundAmt 本次退款金额，单位元，采用十进制字符串。
	RefundAmt string `json:"refund_amt"`
	// RefundStatus 平台原始退款状态，兼容数字和字符串。
	RefundStatus Text `json:"refund_status"`
	// RefundTime 退款时间，按北京时间解析。
	RefundTime string `json:"refund_time"`
}

// Amount 将已校验的非负分金额转换为元，使用整数运算避免浮点精度损失。
func Amount(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// Cents 将非负元金额解析为分，拒绝超过两位的小数及 int64 溢出。
func Cents(s string) (int64, error) {
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid amount")
	}
	for _, c := range parts[0] {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("invalid amount")
		}
	}
	fraction := "00"
	if len(parts) == 2 {
		if len(parts[1]) < 1 || len(parts[1]) > 2 {
			return 0, fmt.Errorf("invalid amount precision")
		}
		fraction = parts[1]
		if len(fraction) == 1 {
			fraction += "0"
		}
	}
	return strconv.ParseInt(parts[0]+fraction, 10, 64)
}
