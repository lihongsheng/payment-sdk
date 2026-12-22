package driver

import (
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/adapter/internal/jsapi"
	"github.com/lihongsheng/payment-sdk/config/params"
)

var schema = &params.Schema{Type: params.SchemaObject, Title: "程心付配置",
	Required: []string{"extra", "cert"},
	Order:    []string{"extra", "cert", "api_host", "version"},
	Properties: map[string]*params.Schema{
		"api_host": jsapi.Gateway(ce.DefaultPaymentRefundAPIHost),
		"version":  jsapi.Default("协议版本", "1.0"),
		"extra": {Type: params.SchemaObject, Title: "商户与终端",
			Required: []string{"organiz_no", "mer_no", "mer_code", "term_code"},
			Order:    []string{"organiz_no", "mer_no", "mer_code", "term_code", "sign_key"},
			Properties: map[string]*params.Schema{
				"organiz_no": jsapi.Text("合作机构号", "机构渠道编号"),
				"mer_no":     jsapi.Text("内部商户号", "程心付内部商户编号"),
				"mer_code":   jsapi.Text("入网商户号", "进件返回的商户号"),
				"term_code":  jsapi.Text("终端号", "交易终端编号"),
				"sign_key":   jsapi.Secret("通知验签密钥", "留空使用渠道默认值"),
			}},
		"cert": {Type: params.SchemaObject, Title: "RSA 密钥",
			Required: []string{"private_key", "public_key"}, Order: []string{"private_key", "public_key"},
			Properties: map[string]*params.Schema{
				"private_key": jsapi.PEM("商户私钥", "RSA 私钥", true),
				"public_key":  jsapi.PEM("平台公钥", "程心付 RSA 公钥", false),
			}},
	}}
