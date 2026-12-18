// Package model 定义中信银行业务请求和响应，金额均为整数分。
package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// Text 兼容平台以 JSON 字符串或数字返回的协议码。
type Text string

func (s *Text) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = Text(v)
		return nil
	}
	var n json.Number
	if bytes.Equal(b, []byte("null")) {
		return fmt.Errorf("citic: null protocol value")
	}
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*s = Text(n.String())
	return nil
}

// Cents 兼容 JSON 整数和整数字符串，拒绝小数及溢出。
type Cents int64

func (v *Cents) UnmarshalJSON(b []byte) error {
	var s Text
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	n, err := strconv.ParseInt(string(s), 10, 64)
	if err != nil {
		return err
	}
	*v = Cents(n)
	return nil
}

// JSONValue 兼容网关返回的 JSON 对象、数组及内嵌 JSON 字符串。
type JSONValue json.RawMessage

func (v *JSONValue) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		b = []byte(s)
	}
	if !json.Valid(b) {
		return fmt.Errorf("citic: invalid embedded JSON")
	}
	*v = append((*v)[:0], b...)
	return nil
}

// Merchant 为各交易共用的商户身份。
type Merchant struct {
	// MchID 为收单平台分配的业务商户号。
	MchID string `json:"mchId"`
	// GroupNo 为连锁商户代门店交易时的连锁商户编号。
	GroupNo string `json:"groupno,omitempty"`
	// SignAgentNo 为代商户交易的机构或服务商编号。
	SignAgentNo string `json:"signAgentno,omitempty"`
}

// Terminal 为 terminalInfo 内嵌 JSON 字符串的内容。
type Terminal struct {
	// Type 为受理终端设备类型。
	Type string `json:"terminal_type"`
	// ID 为平台分配的终端设备编号。
	ID string `json:"terminal_id"`
	// AppVersion 为终端应用程序版本号。
	AppVersion string `json:"app_version"`
	// SerialNo 为硬件序列号。
	SerialNo string `json:"serial_num,omitempty"`
	// Location 为纬度/经度。
	Location string `json:"location,omitempty"`
	// IP 为无经纬度信息时必送的终端 IP。
	IP string `json:"terminal_ip,omitempty"`
}

// PayRequest 为微信或支付宝 JSAPI 下单报文。
type PayRequest struct {
	Merchant
	// OutTradeNo 为商户支付订单号。
	OutTradeNo string `json:"outTradeNo"`
	// Body 为商品描述。
	Body string `json:"body"`
	// TotalFee 为订单金额，单位分。
	TotalFee int64 `json:"totalFee"`
	// NotifyURL 为外网可达的异步支付通知地址。
	NotifyURL string `json:"notifyUrl"`
	// MchCreateIP 为发起交易终端的出网 IP。
	MchCreateIP string `json:"mchCreateIp"`
	// TerminalInfo 为序列化后的 Terminal JSON 字符串。
	TerminalInfo string `json:"terminalInfo"`
	// DeviceInfo 为业务侧终端设备标识。
	DeviceInfo string `json:"deviceInfo,omitempty"`
	// DeviceLocation 为设备纬度/经度。
	DeviceLocation string `json:"deviceLocation,omitempty"`
	// Attach 为原样透传的商户附加信息。
	Attach string `json:"attach,omitempty"`
	// IsRaw 为微信原生 JS 支付标识。
	IsRaw string `json:"isRaw,omitempty"`
	// IsMinipg 为微信小程序支付标识。
	IsMinipg string `json:"isMinipg,omitempty"`
	// SubAppID 为微信商户公众号或小程序 AppID。
	SubAppID string `json:"subAppid,omitempty"`
	// SubOpenID 为微信用户在对应商户 AppID 下的 OpenID。
	SubOpenID string `json:"subOpenid,omitempty"`
	// BuyerID 为支付宝用户标识。
	BuyerID string `json:"buyerId,omitempty"`
	// TimeStart 为北京时间订单生成时间，需与失效时间成对上传。
	TimeStart string `json:"timeStart,omitempty"`
	// TimeExpire 为北京时间订单失效时间。
	TimeExpire string `json:"timeExpire,omitempty"`
}

// QueryRequest 按商户支付单号或平台支付单号查询或关单。
type QueryRequest struct {
	Merchant
	// OutTradeNo 为商户支付单号。
	OutTradeNo string `json:"outTradeNo,omitempty"`
	// TransactionID 为中信平台支付单号，非第三方微信或支付宝交易号。
	TransactionID string `json:"transactionId,omitempty"`
}

// RefundRequest 为原路退款申请。
type RefundRequest struct {
	QueryRequest
	// OutRefundNo 为幂等商户退款单号。
	OutRefundNo string `json:"outRefundNo"`
	// TotalFee 为原订单总金额，单位分。
	TotalFee int64 `json:"totalFee"`
	// RefundFee 为本次退款金额，单位分。
	RefundFee int64 `json:"refundFee"`
	// OpUserID 为操作员账号，默认使用商户号。
	OpUserID string `json:"opUserId"`
	// RefundChannel 为原路退款标识。
	RefundChannel string `json:"refundChannel"`
}

// RefundQuery 为单笔退款查询；支付宝要求上传退款单号。
type RefundQuery struct {
	QueryRequest
	// OutRefundNo 为商户退款单号。
	OutRefundNo string `json:"outRefundNo"`
}

// Envelope 为智联网关解密后的应答。
type Envelope struct {
	// Code 为网关返回码，AAAAAAA 表示网关通信成功。
	Code Text `json:"code"`
	// Message 为网关错误说明。
	Message string `json:"message"`
	// Data 为收单业务响应，兼容对象和 JSON 字符串。
	Data JSONValue `json:"data"`
}

// Result 为各业务响应的共用字段。
type Result struct {
	// Status 为收单平台通信状态，0 表示成功。
	Status Text `json:"status"`
	// ResultCode 为业务处理结果，0 表示成功受理。
	ResultCode Text `json:"resultCode"`
	// Message 为通信异常说明。
	Message string `json:"message"`
	// ErrCode 为具体业务错误码。
	ErrCode string `json:"errCode"`
	// ErrMsg 为具体业务错误说明。
	ErrMsg string `json:"errMsg"`
	// MchID 为响应所属商户号。
	MchID string `json:"mchId"`
	// OutTradeNo 为商户支付订单号。
	OutTradeNo string `json:"outTradeNo"`
	// TransactionID 为中信平台支付订单号。
	TransactionID string `json:"transactionId"`
	// TradeState 为支付订单状态。
	TradeState string `json:"tradeState"`
	// TotalFee 为支付金额，单位分。
	TotalFee Cents `json:"totalFee"`
	// TimeEnd 为北京时间支付完成时间。
	TimeEnd string `json:"timeEnd"`
	// GmtPayment 为支付宝用户支付时间。
	GmtPayment string `json:"gmtPayment"`
	// BankType 为付款银行类型。
	BankType string `json:"bankType"`
	// PayInfo 为微信或支付宝调起参数，兼容内嵌 JSON 字符串。
	PayInfo JSONValue `json:"payInfo"`
	// OutRefundNo 为退款申请响应中的商户退款单号。
	OutRefundNo string `json:"outRefundNo"`
	// RefundID 为中信平台退款单号。
	RefundID string `json:"refundId"`
	// RefundFee 为退款金额，单位分。
	RefundFee Cents `json:"refundFee"`
	// Refunds 为查询返回的退款详情列表，兼容 JSON 字符串。
	Refunds JSONValue `json:"refunds"`
}

// RefundItem 为退款查询结果中的一笔退款。
type RefundItem struct {
	// OutRefundNo 为商户退款单号。
	OutRefundNo string `json:"outRefundNo"`
	// RefundID 为平台退款单号。
	RefundID string `json:"refundId"`
	// RefundFee 为退款金额，单位分。
	RefundFee Cents `json:"refundFee"`
	// RefundStatus 为 SUCCESS、FAIL、PROCESSING 或 CHANGE。
	RefundStatus string `json:"refundStatus"`
	// RefundTime 为北京时间退款成功时间。
	RefundTime string `json:"refundTime"`
}

// Notification 为解密并验签后的支付通知，通知字段使用下划线命名。
type Notification struct {
	// Status 为收单通信状态。
	Status Text `json:"status"`
	// ResultCode 为业务处理结果。
	ResultCode Text `json:"result_code"`
	// PayResult 为支付结果，0 表示支付成功。
	PayResult Text `json:"pay_result"`
	// MchID 为通知所属商户号。
	MchID string `json:"mch_id"`
	// OutTradeNo 为商户支付订单号。
	OutTradeNo string `json:"out_trade_no"`
	// TransactionID 为中信平台支付订单号。
	TransactionID string `json:"transaction_id"`
	// TotalFee 为支付金额，单位分。
	TotalFee Cents `json:"total_fee"`
	// TimeEnd 为北京时间支付完成时间。
	TimeEnd string `json:"time_end"`
	// GmtPayment 为支付宝支付时间。
	GmtPayment string `json:"gmt_payment"`
	// BankType 为付款银行类型。
	BankType string `json:"bank_type"`
}

// CloseRequest 为关单报文，平台要求提供商户订单号。
type CloseRequest struct {
	Merchant
	// OutTradeNo 为待关闭的商户支付订单号。
	OutTradeNo string `json:"outTradeNo"`
}
