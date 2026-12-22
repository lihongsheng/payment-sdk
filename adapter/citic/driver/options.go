package driver

import (
	ce "github.com/lihongsheng/payment-sdk/adapter/citic/enum"
	"github.com/lihongsheng/payment-sdk/adapter/internal/jsapi"
	"github.com/lihongsheng/payment-sdk/config/params"
)

var schema = &params.Schema{Type: params.SchemaObject, Title: "中信银行配置",
	Required: []string{"mch_id", "extra", "cert"},
	Order:    []string{"mch_id", "app_id", "cert", "extra", "api_host", "version"},
	Properties: map[string]*params.Schema{
		"api_host": jsapi.Gateway(ce.DefaultAPIHost),
		"version":  jsapi.Default("协议版本", ce.DefaultVersion),
		"mch_id":   jsapi.Text("收单商户号", "中信收单平台分配"),
		"app_id":   jsapi.Text("微信 AppID", "下单未传 AppID 时使用"),
		"cert": {Type: params.SchemaObject, Title: "SM2 证书与密钥",
			Required: []string{"sign_cert_no", "private_key", "citic_cert_no", "public_key"},
			Order:    []string{"sign_cert_no", "private_key", "citic_cert_no", "public_key"},
			Properties: map[string]*params.Schema{
				"sign_cert_no":  jsapi.Text("签名证书编号", "商户上传至中信的签名证书编号"),
				"citic_cert_no": jsapi.Text("中信证书编号", "平台加密和验签证书编号"),
				"private_key":   jsapi.PEM("商户签名私钥", "SM2 私钥", true),
				"public_key":    jsapi.PEM("中信平台公钥", "平台 SM2 公钥或证书", false),
			}},
		"extra": {Type: params.SchemaObject, Title: "网关、终端与可选解密证书",
			Required: []string{"merchant_no", "terminal_id", "app_version"},
			Order:    []string{"merchant_no", "terminal_id", "app_version", "terminal_type", "terminal_serial_no", "device_location", "group_no", "sign_agent_no", "private_key_password", "encrypt_cert_no", "encrypt_private_key", "encrypt_private_key_password", "tls_root_ca"},
			Properties: map[string]*params.Schema{
				"merchant_no":                  jsapi.Text("网关商户编号", "由智联网关分配，区别于收单商户号"),
				"terminal_id":                  jsapi.Text("终端编号", "由平台分配"),
				"app_version":                  jsapi.Text("应用版本", "平台登记的终端应用程序版本号"),
				"terminal_type":                jsapi.Default("终端类型", ce.TerminalTypeAPI),
				"terminal_serial_no":           jsapi.Text("终端序列号", "硬件序列号"),
				"device_location":              jsapi.Text("经纬度", "纬度/经度，如 +30.123456/+104.124567"),
				"group_no":                     jsapi.Text("连锁商户号", "代门店交易时填写"),
				"sign_agent_no":                jsapi.Text("服务商编号", "授权交易机构或服务商编号"),
				"private_key_password":         jsapi.Secret("签名私钥密码", "未加密时留空"),
				"encrypt_cert_no":              jsapi.Text("解密证书编号", "留空沿用签名证书"),
				"encrypt_private_key":          jsapi.PEM("独立解密私钥", "解密证书与签名证书不同时必填", true),
				"encrypt_private_key_password": jsapi.Secret("解密私钥密码", "独立解密私钥加密时填写"),
				"tls_root_ca":                  jsapi.PEM("自定义 CA", "留空使用系统信任库", false),
			}},
	}}
