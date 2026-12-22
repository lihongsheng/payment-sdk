# 中信银行新一代收单平台

依据交付的《中信银行新一代收单平台API接入文档 v1.10》和 TestDemo 实现。

支持微信、支付宝的 JSAPI / LITE 支付、支付查询、关单、原路退款、退款查询以及支付通知解密验签。其他产品明确返回不支持；文档未定义独立退款通知，退款以查询结果为准。

```go
// sdk = github.com/lihongsheng/payment-sdk，opts = sdk/config，config = sdk/config/acquirer
conf := config.Config{
    MchID: "收单平台商户号",
    AppID: "微信默认公众号或小程序 AppID",
    // 为空时使用生产 HTTPS 地址；测试环境填写 enum.SandboxAPIHost。
    ApiHost: "",
    Cert: config.Cert{
        CertPrivateKey: "商户 SM2 私钥内容",
        CertificateSerialNumber: "商户签名证书编号",
        PublicKey: "中信 SM2 平台证书或公钥内容",
        PublicKeyID: "中信平台证书编号",
    },
    Extra: `{
        "use_proxy":false,
        "merchant_no":"智联网关商户编号",
        "private_key_password":"私钥密码（明文私钥可省略）",
        "terminal_id":"平台终端编号",
        "app_version":"1.000000"
    }`,
}
pay, err := sdk.Payment(channel.Channel_Citic, opts.WithAcquirer(conf), opts.WithPayment(payment.Payment_Wechat), opts.WithPaymentProduct(payment.PaymentProduct_LITE))
// 按 SDK 原有 Pay/Query/Close 和 sdk.Refund 接口使用。
_, _ = pay, err
```

中信扩展配置 `Extra.use_proxy` 仅对中信生效。`nil` 兼容原行为（优先显式代理，否则沿用环境代理），`false` 强制直连并忽略环境代理，`true` 必须提供 `Proxy.Host`。走代理时，应让中信放行代理服务器实际出口 IP。`Proxy` 的账号和密码也会保留。

生产默认地址：`https://laas.citicbank.cn/api/public`。测试地址：`https://tseb.laastg.test.citicbank.com:38443/api/public/dmzPlubClus`。传入自定义地址时需要包含完整接口路径。使用受限证书链时可通过 `Extra.tls_root_ca` 添加 PEM 根证书链，不跳过 TLS 校验。

`merchant_no` 是网关编号，与 `MchID` 的收单业务商户号不同。终端编号和应用版本仅在下单时要求提供。下单时 `mchCreateIp` 和 `terminal_ip` 优先取 `SceneInfo.RealClientIP`，为空时取 `SceneInfo.ClientIp`，所选地址必须是有效 IP。下单还需传用户 OpenID/支付宝用户 ID、通知地址；微信 AppID 优先使用 `Payer.AppID`。金额单位均为分。关单必须传 `OrderNo`，银行接口不支持仅按平台交易号关闭。退款需传 `OrderAmount.Total`；成功受理仍返回 Pending，之后按退款单号查询终态。JSAPI 接口未承诺返回平台单号，`PayResponse.TradeNo` 可以为空，此时后续传 `OrderNo` 查询。

私钥支持 SM2 PKCS8 / EC PEM、Base64 DER、CFCA 的原始 D|X|Y，以及中信工具的旧版 PBE、较新 SM4 密码加密格式。签名和解密共用私钥时不必重复配置；分开使用时填写 `encrypt_cert_no`、`encrypt_private_key`、`encrypt_private_key_password`。平台证书放入 `Cert.PublicKey`，不要把 HTTPS SSL 证书误作报文证书。

## 支付通知

使用公共 `CallbackPaymentParse` 解密验签，按业务订单核对金额并完成幂等处理后，再调用：

```go
err := citic.WriteCallbackSuccess(conf, writer, request)
```

该方法返回加密且带签名头的确认报文。中信要求此确认，通用的明文 `success` 应答不适用。业务失败时返回非成功 HTTP 状态，不能提前确认。

## 本地验证

```shell
go test ./adapter/citic/... ./config
```

单测使用独立银行/商户临时密钥和本地 HTTP mock，覆盖微信/支付宝 JSAPI 与小程序、查询/关单、退款及退款查询、回调和加密确认、异常报文、代理转发及强制直连。`client/testdata/java-sm2-fixture.json` 由交付 Demo 的 Java 加密库生成，含临时测试密钥，用于独立验证签名、ASN.1 密钥密文、SM4 报文和三种密码私钥格式，非真实商户凭证。

尚需真实商户网关编号、证书和出口 IP 白名单才能完成银行在线联调。离线测试不会向银行创建支付或退款订单。

测试样例可使用交付 Demo 的 `lib` 目录重新生成：

```shell
java --class-path "<TestDemo>/lib/*" adapter/citic/client/testdata/Interop.java adapter/citic/client/testdata/java-sm2-fixture.json
```

本次已另外使用同一套 Java 库反向解密并验签 Go 生成的报文，双向算法互通验证通过。
