package enum

import p "github.com/lihongsheng/payment-sdk/enum/payment"
import r "github.com/lihongsheng/payment-sdk/enum/refund"

// DefaultPaymentRefundAPIHost 仅供支付、查询、关单及退款使用；转账等其他业务必须独立指定地址。
const DefaultPaymentRefundAPIHost = "https://qr.chengxinfu.com"

// DefaultSignKey 为程心付后台通知默认 MD5 验签密钥，与 RSA 公私钥独立。
const DefaultSignKey = "8434ea54101fb5d58fe511fd24628563se"

// Extra 通过 Config.Extra 的 JSON 配置机构号、内部商户号、商户号、终端号及回调专用 SignKey。
type Extra struct {
	// OrganizNo 合作机构渠道号，既用于外层报文，也用于业务参数。
	OrganizNo string `json:"organiz_no"`
	// MerNo 程心付内部商户号，由进件入网返回。
	MerNo string `json:"mer_no"`
	// MerCode 入网返回的商户号，与内部商户号 MerNo 区分。
	MerCode string `json:"mer_code"`
	// TermCode 入网返回的交易终端号。
	TermCode string `json:"term_code"`
	// SignKey 后台通知的 MD5 验签专用密钥，与 RSA 加解密密钥分别配置。
	SignKey string `json:"sign_key,omitempty"`
}

// 支付方式代码，完整列出平台「附录/支付通道说明」中的扫码和刷卡通道。
// 常量用于描述平台协议；实际支持的支付产品由下方产品映射决定。
const (
	// PaywayAlipayBarpay 为支付宝付款码被扫支付，商户扫描用户付款码。
	PaywayAlipayBarpay = "QR_ALIPAY_BARPAY"
	// PaywayWechatBarpay 为微信付款码被扫支付，商户扫描用户付款码。
	PaywayWechatBarpay = "QR_WECHAT_BARPAY"
	// PaywayUnionpayBarpay 为银联二维码被扫支付，商户扫描用户付款码。
	PaywayUnionpayBarpay = "QR_UNIONPAY_BARPAY"
	// PaywayWechatJSAPI 为微信 JSAPI 支付方式代码，公众号和小程序共用。
	PaywayWechatJSAPI = "WECHAT_JSPAY"
	// PaywayAlipayJSAPI 为支付宝 JSAPI 支付方式代码，生活号和小程序共用。
	PaywayAlipayJSAPI = "ALIPAY_JSPAY"
	// PaywayUnionpayJSAPI 为云闪付 JSAPI 支付方式代码。
	PaywayUnionpayJSAPI = "UNIONPAY_JSPAY"
	// PaywayWechatEntpay 为微信微企付支付方式代码，下单需另传微企付扩展信息。
	PaywayWechatEntpay = "WECHAT_ENTPAY"
	// PaywayPOSConsume 为银行卡刷卡付款交易代码。
	PaywayPOSConsume = "POS_CONSUME"
	// PaywayPOSCancel 为银行卡刷卡交易撤销代码。
	PaywayPOSCancel = "CONSUME_CANCEL_POS"
	// PaywayPOSRollback 为银行卡刷卡交易冲正代码。
	PaywayPOSRollback = "POS_CONSUME_ROLLBACK"
)

// WxPaymentProductMap 将微信公众号和小程序产品映射到微信 JSAPI 通道。
var WxPaymentProductMap = map[p.PaymentProduct]string{p.PaymentProduct_JSAPI: PaywayWechatJSAPI, p.PaymentProduct_LITE: PaywayWechatJSAPI}

// AliPaymentProductMap 将支付宝 JSAPI 和小程序产品映射到支付宝 JSAPI 通道。
var AliPaymentProductMap = map[p.PaymentProduct]string{p.PaymentProduct_JSAPI: PaywayAlipayJSAPI, p.PaymentProduct_LITE: PaywayAlipayJSAPI}

// Payway 返回平台支付方式代码；空字符串表示不支持该支付方式或产品。
func Payway(payment p.Payment, product p.PaymentProduct) string {
	if payment == p.Payment_Wechat {
		return WxPaymentProductMap[product]
	}
	if payment == p.Payment_Alipay {
		return AliPaymentProductMap[product]
	}
	return ""
}

// 程心付原始支付状态码，与 SDK 的统一支付状态区分。
const (
	// PaymentStateInitialized 表示订单已初始化，尚未支付。
	PaymentStateInitialized = "0"
	// PaymentStatePaid 表示支付成功。
	PaymentStatePaid = "1"
	// PaymentStateUnpaid 表示未支付，可继续等待支付结果。
	PaymentStateUnpaid = "2"
	// PaymentStateFailed 表示支付失败。
	PaymentStateFailed = "3"
	// PaymentStateRefunded 表示订单已全额退款。
	PaymentStateRefunded = "5"
	// PaymentStatePartiallyRefunded 表示订单部分退款，原支付仍视为成功。
	PaymentStatePartiallyRefunded = "6"
)

// 程心付原始退款状态码，与支付状态码分别维护。
const (
	// RefundStateProcessing 表示退款处理中，需查询确认终态。
	RefundStateProcessing = "0"
	// RefundStateSucceeded 表示退款成功。
	RefundStateSucceeded = "1"
	// RefundStateFailed 表示退款失败。
	RefundStateFailed = "2"
)

// PaymentStatus 转换支付状态。部分退款仍保留原订单支付成功，退款结果通过退款单独立跟踪。
func PaymentStatus(s string) p.Status {
	switch s {
	case PaymentStateInitialized, PaymentStateUnpaid:
		return p.Status_Pending
	case PaymentStatePaid:
		return p.Status_Success
	case PaymentStateFailed:
		return p.Status_Failed
	case PaymentStateRefunded:
		return p.Status_Refund
	case PaymentStatePartiallyRefunded:
		return p.Status_Success
	}
	return p.Status_Status_UNKNOWN
}

// RefundStatus 转换退款状态：0 处理中、1 成功、2 失败；未识别的状态返回 Unknown。
func RefundStatus(s string) r.Status {
	switch s {
	case RefundStateProcessing:
		return r.Status_Pending
	case RefundStateSucceeded:
		return r.Status_Success
	case RefundStateFailed:
		return r.Status_Failed
	}
	return r.Status_Status_UNKNOWN
}

// CallbackSuccess is the payment and refund notification acknowledgement.
const CallbackSuccess = `{"code":"00"}`
