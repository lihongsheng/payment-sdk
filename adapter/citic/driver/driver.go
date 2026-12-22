package driver

import (
	"github.com/lihongsheng/payment-sdk/adapter/citic/prepay"
	"github.com/lihongsheng/payment-sdk/adapter/citic/refund"
	"github.com/lihongsheng/payment-sdk/adapter/internal/jsapi"
	"github.com/lihongsheng/payment-sdk/enum/channel"
)

func init() {
	jsapi.Register(channel.Channel_Citic, "中信银行", "", schema, prepay.NewPay, refund.NewRefund)
}
