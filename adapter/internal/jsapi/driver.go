// Package jsapi registers acquirers offering WeChat and Alipay JSAPI and mini programs.
package jsapi

import (
	"github.com/lihongsheng/payment-sdk/config"
	acquirer "github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/config/params"
	"github.com/lihongsheng/payment-sdk/driver"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
)

type factory[T any] func(acquirer.Config, p.PaymentProduct, p.Payment) (T, error)
type opener[T any] struct {
	newClient factory[T]
	ack       string
}

func (o opener[T]) CallbackResponse() string { return o.ack }
func (o opener[T]) Open(c config.Config) (T, error) {
	cfg, err := c.AcquirerConfig()
	if err != nil {
		var zero T
		return zero, err
	}
	return o.newClient(cfg, c.PaymentProduct, c.Payment)
}

type paymentDriver struct {
	opener[iface.Pay]
	option iface.ChannelOption
}

func Register(id channel.Channel, label, ack string, schema *params.Schema, pay factory[iface.Pay], refund factory[iface.Refund]) {
	driver.PaymentRegister(id, paymentDriver{opener[iface.Pay]{pay, ack}, iface.ChannelOption{Channel: id.String(), Label: label, Schema: schema}})
	driver.RefundRegister(id, opener[iface.Refund]{refund, ack})
}
func (d paymentDriver) GetConfigOptions() *iface.ChannelOption {
	opt := d.option
	opt.Schema = params.Document(opt.Schema, opt.Channel)
	return &opt
}
func (paymentDriver) GetSupportProduct() []iface.PaymentMethod {
	products := func() []iface.PaymentProduct {
		return []iface.PaymentProduct{
			{Product: p.PaymentProduct_JSAPI.String(), Label: "JSAPI 支付"},
			{Product: p.PaymentProduct_LITE.String(), Label: "小程序支付"},
		}
	}
	return []iface.PaymentMethod{
		{Method: p.Payment_Wechat.String(), Label: "微信支付", Product: products()},
		{Method: p.Payment_Alipay.String(), Label: "支付宝支付", Product: products()},
	}
}
func (paymentDriver) IsSupportPayment(product p.PaymentProduct, device enum.Device) bool {
	switch product {
	case p.PaymentProduct_JSAPI:
		return device == enum.Device_Wechat || device == enum.Device_Alipay
	case p.PaymentProduct_LITE:
		return device == enum.Device_Wechat_Lite || device == enum.Device_Alipay_Lite
	}
	return false
}
