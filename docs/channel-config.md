# 独立渠道配置

SDK 可独立运行。表单、配置检查和支付客户端均不需要网关数据库或后台账号。

## 导出配置定义

在 SDK 根目录执行以下命令。省略渠道时输出所有已注册渠道的数组，单个渠道输出 JSON Schema 2020-12 文档。

```sh
go run ./cmd/payment-schema
go run ./cmd/payment-schema -channel Chengxinfu > chengxinfu.schema.json
go run ./cmd/payment-schema -channel Citic > citic.schema.json
```

Go 服务可用 `sdk.ChannelOptions()` 获取相同的目录。用 `sdk.GetPaymentDriver(id)` 返回的驱动调用 `GetSupportProduct()` 获取实际支付方式与产品。每份 Schema 拥有独立的 `$id`。标准校验器可以忽略 `x-order` 和 `x-ui` 扩展。使用严格模式的校验器应先注册这两个注解关键字。

## 传入配置

```go
import (
    sdk "github.com/lihongsheng/payment-sdk"
    "github.com/lihongsheng/payment-sdk/config"
    "github.com/lihongsheng/payment-sdk/driver/iface"
    "github.com/lihongsheng/payment-sdk/enum/channel"
    "github.com/lihongsheng/payment-sdk/enum/payment"
)

func open(id channel.Channel, raw string) (iface.Pay, error) {
    if err := sdk.ValidateConfig(id, raw); err != nil {
        return nil, err
    }
    return sdk.Payment(id, config.WithConfig(raw),
        config.WithPayment(payment.Payment_Wechat),
        config.WithPaymentProduct(payment.PaymentProduct_JSAPI))
}
```

`ValidateConfig` 检查结构和字段规则，不联网。客户端初始化时再解析密钥并检查证书关系。退款使用 `sdk.Refund`，传入相同配置和原单的支付方式、产品。可通过 `config.WithProxy` 单独传入代理。

以下示例用于说明字段结构。密钥是占位符，无法用于交易。**省略网关地址时两个渠道均默认访问生产环境**。联调应显式填写经渠道确认的测试地址。

### 程心付 Chengxinfu（7）

```json
{
  "api_host": "https://stg5-qr.wpgjcs.com",
  "extra": {"organiz_no":"机构号","mer_no":"内部商户号","mer_code":"入网商户号","term_code":"终端号"},
  "cert": {"private_key":"机构 RSA 私钥","public_key":"平台 RSA 公钥"}
}
```

`extra.sign_key` 可覆盖默认回调密钥。支付和退款通知都要验签、核对订单金额并幂等落库后再返回 `{"code":"00"}`。

### 中信银行 Citic（8）

```json
{
  "api_host": "https://tseb.laastg.test.citicbank.com:38443/api/public/dmzPlubClus",
  "mch_id":"收单商户号",
  "app_id":"微信 AppID",
  "cert": {"sign_cert_no":"签名证书编号","private_key":"商户 SM2 私钥","citic_cert_no":"中信证书编号","public_key":"中信公钥或证书"},
  "extra": {"merchant_no":"网关商户编号","terminal_id":"终端号","app_version":"1.000000"}
}
```

独立解密证书需提供 `extra.encrypt_cert_no` 和 `extra.encrypt_private_key`。支付通知用 `pay.Callback(ctx, req)` 验签，业务处理成功后将 `detail.ResponseHeaders` 写入 HTTP 响应头，再原样写入 `detail.Response`。退款最终结果通过查询获取。

两个渠道都支持微信、支付宝的 JSAPI 和 LITE。下单传入真实的 `SceneInfo.ClientIp`、`Payer.OpenID` 和回调地址，微信支付还应提供相应 AppID。金额以人民币分为单位。

## 表单组件

[Schema Form 接入示例](../schema-form/README.md) 包含 TypeScript 核心、Vue 和 React 的安装与使用方式。保存时将表单对象序列化为 JSON。切换渠道时重新初始化该渠道的配置，避免跨渠道复用凭据。
