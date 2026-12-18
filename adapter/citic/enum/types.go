// Package enum 定义中信银行新一代收单平台的协议常量与扩展配置。
package enum

import (
	p "github.com/singer-stack-lab/payment-sdk/enum/payment"
	r "github.com/singer-stack-lab/payment-sdk/enum/refund"
)

const (
	// DefaultAPIHost 为互联网生产 HTTPS 网关，包含完整接口路径。
	DefaultAPIHost = "https://laas.citicbank.cn/api/public"
	// SandboxAPIHost 为文档中的测试 HTTPS 网关，需开通出口 IP 白名单。
	SandboxAPIHost = "https://tseb.laastg.test.citicbank.com:38443/api/public/dmzPlubClus"
	// DefaultVersion 与官方 Java Demo 的网关版本保持一致。
	DefaultVersion = "1.0"
	// TranWechatJSAPI 为微信公众号和小程序下单交易码。
	TranWechatJSAPI = "QrLaasApiService:weixinJspay"
	// TranAlipayJSAPI 为支付宝服务窗和小程序下单交易码。
	TranAlipayJSAPI = "QrLaasApiService:alipayJspay"
	// TranQuery 为支付订单查询交易码。
	TranQuery = "QrLaasApiService:tradeQuery"
	// TranClose 为未支付订单关闭交易码。
	TranClose = "QrLaasApiService:tradeClose"
	// TranRefund 为原路退款申请交易码。
	TranRefund = "QrLaasApiService:tradeRefund"
	// TranRefundQuery 为退款结果查询交易码。
	TranRefundQuery = "QrLaasApiService:tradeRefundQuery"
	// GatewaySuccess 表示智联网关通信成功，仍需检查业务结果。
	GatewaySuccess = "AAAAAAA"
	// ResultSuccess 表示收单平台通信或业务处理成功。
	ResultSuccess = "0"
	// FlagYes 为开启原生 JS 支付及小程序标识的协议值。
	FlagYes = "1"
	// TerminalTypeAPI 为 API 接入可使用的条码支付辅助受理终端类型。
	TerminalTypeAPI = "11"
	// CurrencyCNY 为人民币币种。
	CurrencyCNY = "CNY"
	// RefundChannelOriginal 为原路退款渠道。
	RefundChannelOriginal = "ORIGINAL"
	// TradeSuccess 表示支付成功。
	TradeSuccess = "SUCCESS"
	// TradeRefund 表示订单已转入退款。
	TradeRefund = "REFUND"
	// TradeNotPay 表示订单尚未支付。
	TradeNotPay = "NOTPAY"
	// TradeClosed 表示订单已关闭。
	TradeClosed = "CLOSED"
	// TradeRevoked 表示订单已撤销。
	TradeRevoked = "REVOKED"
	// TradeReverse 表示订单已冲正。
	TradeReverse = "REVERSE"
	// RefundSuccess 表示退款成功。
	RefundSuccess = "SUCCESS"
	// RefundFail 表示退款失败。
	RefundFail = "FAIL"
	// RefundProcessing 表示退款仍在处理中。
	RefundProcessing = "PROCESSING"
	// RefundChange 表示原路退款异常，需要人工处理。
	RefundChange = "CHANGE"
	// CallbackSuccess 为官方 Demo 的通知确认明文，需加签加密后返回。
	CallbackSuccess = `{"message":"SUCCESS","code":0}`
)

const (
	// HeaderMerchantNo 为智联网关商户编号请求头。
	HeaderMerchantNo = "merchantNo"
	// HeaderTranCode 为业务交易码请求头。
	HeaderTranCode = "tranCode"
	// HeaderSerialNo 为请求流水号，预下单使用商户订单号，其他请求使用有符号 32 位随机整数。
	HeaderSerialNo = "serialNo"
	// HeaderTimestamp 为北京时间交易时间戳，毫秒左补零至六位。
	HeaderTimestamp = "tranTmpt"
	// HeaderVersion 为网关协议版本请求头。
	HeaderVersion = "Version"
	// HeaderSignCertNo 为商户签名证书编号请求头。
	HeaderSignCertNo = "coSignCertNo"
	// HeaderSignature 为双层 Base64 编码的 SM2 签名请求头。
	HeaderSignature = "Signature"
	// HeaderEncryptCertNo 为商户解密证书编号请求头。
	HeaderEncryptCertNo = "coEncryptCertNo"
	// HeaderSessionKey 为 Base64 编码的 SM2 加密会话密钥请求头。
	HeaderSessionKey = "encryptSessionKey"
	// HeaderCiticCertNo 为中信平台加密及验签证书编号请求头。
	HeaderCiticCertNo = "citicCertNo"
)

// Extra 为中信渠道专用配置，业务商户号使用 Config.MchID。
type Extra struct {
	// UseProxy 未设置时沿用已有代理配置，false 强制直连，true 要求配置代理地址。
	UseProxy *bool `json:"use_proxy,omitempty"`
	// MerchantNo 为智联网关分配的商户编号，与收单商户号 MchID 不同。
	MerchantNo string `json:"merchant_no"`
	// SignCertNo 为上传至中信的商户签名证书编号，缺省使用 Cert.CertificateSerialNumber。
	SignCertNo string `json:"sign_cert_no"`
	// EncryptCertNo 为商户解密证书编号，缺省与签名证书编号相同。
	EncryptCertNo string `json:"encrypt_cert_no"`
	// CiticCertNo 为中信平台证书编号，缺省使用 Cert.PublicKeyID。
	CiticCertNo string `json:"citic_cert_no"`
	// PrivateKeyPassword 为证书工具导出的加密私钥密码，明文 PEM 私钥无需填写。
	PrivateKeyPassword string `json:"private_key_password"`
	// EncryptPrivateKey 为独立解密私钥，留空时使用 Cert.CertPrivateKey。
	EncryptPrivateKey string `json:"encrypt_private_key"`
	// EncryptPrivateKeyPassword 为独立解密私钥密码，未配置独立私钥时沿用签名私钥密码。
	EncryptPrivateKeyPassword string `json:"encrypt_private_key_password"`
	// GroupNo 为连锁商户编号，连锁商户代门店交易时填写。
	GroupNo string `json:"group_no"`
	// SignAgentNo 为授权交易机构或服务商编号。
	SignAgentNo string `json:"sign_agent_no"`
	// TerminalID 为平台分配的终端编号，下单必填。
	TerminalID string `json:"terminal_id"`
	// TerminalType 为受理终端类型，缺省使用 API 对接类型 11。
	TerminalType string `json:"terminal_type"`
	// AppVersion 为已登记的终端应用程序版本号，下单必填。
	AppVersion string `json:"app_version"`
	// TerminalSerialNo 为终端硬件序列号。
	TerminalSerialNo string `json:"terminal_serial_no"`
	// DeviceLocation 为设备纬度/经度，例如 +30.123456/+104.124567。
	DeviceLocation string `json:"device_location"`
	// TLSRootCA 为测试环境等自定义 HTTPS 信任链 PEM，留空使用系统信任库。
	TLSRootCA string `json:"tls_root_ca"`
}

// Supported 限定本次接入为微信、支付宝的 JSAPI 和小程序支付。
func Supported(payment p.Payment, product p.PaymentProduct) bool {
	return (payment == p.Payment_Wxpay || payment == p.Payment_Alipay) && (product == p.PaymentProduct_JSAPI || product == p.PaymentProduct_LITE)
}

// PaymentStatus 将平台支付状态转换为统一状态，未知值不推断成功。
func PaymentStatus(s string) p.Status {
	switch s {
	case TradeSuccess:
		return p.Status_Success
	case TradeRefund:
		return p.Status_Refund
	case TradeNotPay:
		return p.Status_Pending
	case TradeClosed:
		return p.Status_Close
	case TradeRevoked, TradeReverse:
		return p.Status_Cancel
	default:
		return p.Status_Status_UNKNOWN
	}
}

// RefundStatus 将平台退款状态转换为统一状态。
func RefundStatus(s string) r.Status {
	switch s {
	case RefundSuccess:
		return r.Status_Success
	case RefundFail:
		return r.Status_Failed
	case RefundProcessing:
		return r.Status_Pending
	case RefundChange:
		return r.Status_Abnormal
	default:
		return r.Status_Status_UNKNOWN
	}
}
