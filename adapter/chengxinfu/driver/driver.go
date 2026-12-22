package driver

import (
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/prepay"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/refund"
	"github.com/lihongsheng/payment-sdk/adapter/internal/jsapi"
	"github.com/lihongsheng/payment-sdk/enum/channel"
)

func init() {
	jsapi.Register(channel.Channel_Chengxinfu, "程心付", ce.CallbackSuccess, schema, prepay.NewPay, refund.NewRefund)
}
