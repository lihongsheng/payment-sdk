# Chengxinfu SDK 实施方案与进度

范围：只修改 payment-sdk；smart-cabinet 接入留待后续需求。

1. [x] 分析统一 Pay/Refund 工厂和 lakala、fuiou 分层。
2. [x] 核实官方报文、加解密、支付通道、查询、关单、退款和回调文档。
3. [x] 方案：enum / model / client（sign 与 HTTP 分离）/ prepay / refund；追加渠道编号，不改变旧编号。
4. [x] 完成渠道注册、回调及本地协议测试。
5. [x] 运行测试、检查差异并记录结果。

配置：Config.ApiHost 显式指定环境；Config.Cert.PublicKey 为平台 RSA 公钥；CertPrivateKey 为机构 RSA 私钥，支持 PEM 或 Base64 DER。
Config.Extra JSON 包含 organiz_no、mer_no、mer_code、term_code 和回调专用 sign_key。
官方测试环境：https://stg5-qr.wpgjcs.com；机构 105549；商户 mer_code=K20241200111267、mer_no=99911325651RE1R、term_code=1011215692596。密钥请从官方测试参数页面获取，不在仓库保存私钥。

支持微信和支付宝 JSAPI/LITE。TradeNo 统一表示程心付 order_id；支付宝调起号另放 Action.Parameters.tradeNO。
Complete 无对应接口，明确返回不支持。部分退款状态 6 保持支付成功，退款单状态独立查询。
回调成功后业务方应返回 {"code":"00"}，并自行处理幂等与订单金额核对。

参考：https://wpdocs.chengxinfu.com/node/trade/ （报文格式、加解密说明、支付接口目录、附录）。

灰度测试默认跳过。仅在有权发起真实交易的环境显式设置 CHENGXINFU_LIVE_TEST=1。

## 配置示例

```go
// sdk = github.com/lihongsheng/payment-sdk，opts = sdk/config，config = sdk/config/acquirer
conf := config.Config{
    ApiHost: "https://stg5-qr.wpgjcs.com",
    Cert: config.Cert{
        PublicKey: platformPublicKey,
        CertPrivateKey: organizationPrivateKey,
    },
    Extra: `{"organiz_no":"105549","mer_no":"99911325651RE1R","mer_code":"K20241200111267","term_code":"1011215692596","sign_key":"回调专用密钥"}`,
}
pay, err := sdk.Payment(channel.Channel_Chengxinfu, opts.WithAcquirer(conf), opts.WithPayment(payment.Payment_Wechat), opts.WithPaymentProduct(payment.PaymentProduct_JSAPI))
```

回调签名密钥与 RSA 密钥不同，需单独向平台获取。回调退款只提供原正向平台 order_id，故 DTO.TradeNo 设置为该值，DTO.OrderNo 留空，业务方通过已保存的平台订单号关联原订单。

## 验证记录（2026-12-11）

- `go test ./adapter/chengxinfu/... ./enum/channel -count=1 -timeout=30s`：通过。
- `go vet ./adapter/chengxinfu/...`：通过。
- `go test -vet=off ./... -run '^$'`：全仓编译通过（未运行其他渠道的联网测试）。
- `git diff --check`：通过。
- 默认全仓 `go test ./... -run '^$'` 被已有支付宝 model/refund.go 和富友 user/user.go 的格式化字符串 vet 错误阻断，未修改这些模块。
- 测试使用官方测试商户标识、动态生成的两组 RSA 密钥及本地 HTTP 服务，验证请求解密、响应加密、微信/支付宝调起参数、查询、关单、退款、退款查询、取消、超时、错误响应、金额精度和 protobuf 渠道编号。
- 回调使用官方文档 MD5 固定样例验证，并覆盖篡改拒绝与退款通知。
- 未提交真实支付/退款请求，未完成真实商户联调；上线前需配置有效密钥、openid 和回调地址进行联调。

## 单测补充记录

新增 validation_test.go，覆盖支付/退款参数校验且断言非法请求不会发往服务端；覆盖表单通知、请求体保留、商户不匹配、缺失订单标识、非法金额/时间、退款各状态、畸形 JSON、重复表单字段、错误编码、超大报文和无效回调配置。

验证命令：
- `go test ./adapter/chengxinfu/... -count=1 -timeout=30s -coverpkg=./adapter/chengxinfu/... -coverprofile=<临时目录>/chengxinfu-coverage.out`
- `go vet ./adapter/chengxinfu/...`

测试与 vet 均通过。测试只使用本地模拟服务，不产生真实支付或退款。
覆盖率汇总：90.5%（chengxinfu 全部子包，go tool cover 汇总）。

## 支付适配器 HTTP mock 单测

`prepay/pay_test.go` 独立覆盖微信/支付宝 JSAPI/LITE 请求字段及调起参数、查询各支付状态、关单、缺失/畸形响应、金额和时间解析错误、参数校验及 context 取消。本包语句覆盖率 100.0%。

## 退款适配器 HTTP mock 单测

`refund/refund_test.go` 独立覆盖退款申请、退款查询、请求单号与金额映射、成功/处理中/失败/未知状态、无业务数据的处理中响应、退款号回填、平台错误、参数校验及 context 取消。本包语句覆盖率 100.0%。

共用 `internal/testutil/http.go` 的本地 HTTP 服务，真实执行请求解密与响应加密，无外部网络依赖。

运行：`go test ./adapter/chengxinfu/... -count=1 -timeout=60s -cover`。
全部 mock 测试、`go vet ./adapter/chengxinfu/...` 和 `git diff --check` 通过。

## 官方测试环境真实请求

`sandbox_integration_test.go` 使用 integration 构建标签，与默认离线单测分开。启动时从官方测试参数页读取公开测试密钥，不保存私钥。

运行：`go test -tags integration ./adapter/chengxinfu -run '^TestSandbox' -count=1 -timeout=90s -v`。

2026-12-11 实际验证结果：
- 默认 Go TLS 配置对测试域名握手失败；curl 可正常建立 TLS。
- 仅为本次联调进程设置 `GODEBUG=tlsrsakex=1`，保留证书校验后，两次真实请求均到达测试平台。
- 支付查询 `/industrial/query/order`、退款查询 `/industrial/refundQuery/order` 均返回 1004（验签失败），且响应 serialNo 与请求不匹配，联调测试明确失败。尚未验证成功查询或成功交易；需平台核对当前测试公钥、机构配置及协议。
- 未设置有效用户参数和已支付订单，下单与退款测试明确 Skip。

PowerShell 测试环境兼容运行方式：
```powershell
$env:GODEBUG = 'tlsrsakex=1'
go test -tags integration ./adapter/chengxinfu -run '^TestSandbox' -count=1 -timeout=90s -v
```

下单参数使用环境变量 `CHENGXINFU_OPEN_ID`、`CHENGXINFU_APP_ID`、`CHENGXINFU_NOTIFY_URL`。openid 缺省为占位字符串，检测到占位值时跳过真实下单，不向平台发送虚构用户参数。参数齐全时发起 0.01 元微信预支付。

退款参数使用 `CHENGXINFU_PAID_ORDER_ID`（程心付已支付订单号）与 `CHENGXINFU_REFUND_NO`（固定商户退款单号）。参数齐全时申请 0.01 元退款并查询结果；重复运行应保留同一退款单号。

## 1004 根因复核与修复（2026-12-11）

此前验签失败已定位为 SDK 的 HTTP 请求体编码问题，并非已经证实的平台密钥故障。
官方 Java Demo `PrdTest.java` 将 `encryptRSAString` 返回的整个 JSON 执行 `URLEncoder.encode(request, "UTF-8")` 后发送。
原 SDK 直接发送原始 JSON；现已改为 `url.QueryEscape` 编码整个 JSON，并使用与 Java String 请求一致的 `text/plain;charset=UTF-8`。
RSA/ECB/PKCS1Padding 与 AES/ECB/PKCS5Padding 实现与官方 Demo 一致，本次未变更加解密算法。

真实查询对照结果（同一官方测试配置）：
- 原始 JSON：1004，验签失败。
- 整包 URL 编码 + text/plain：1011，内容为空,订单不存在。
- 整包 URL 编码 + application/json：1011，内容为空,订单不存在。

修复后真实支付查询、退款查询的不存在订单测试通过；支付查询仅接受 1011 且消息包含“订单不存在”，退款查询接受 1011 且消息包含“内容为空”（实测文案有时不带“订单不存在”）作为本测试的预期空结果，不代表成功订单查询或成功交易。
已补充本地 mock 整包编码断言，以及真实请求编码对照回归测试；支付及退款本包语句覆盖率仍为 100%。
测试服务器的旧 RSA TLS 密钥交换兼容需求仍存在，联调进程需 `GODEBUG=tlsrsakex=1`；未关闭证书校验。
真实下单和退款仍等待有效 openid、AppID、通知地址及已支付订单参数，当前明确跳过。
Demo 来源：https://wpdocs.chengxinfu.com/node/trade/附录/4.Demo示例.html ，下载包 /pay-demo-v2.0.6.zip。

## 真实创建支付单请求验证（2026-12-11）

按用户要求实际运行 `TestSandboxPay`，请求官方测试环境 `/industrial/payment/order`，金额 0.01 元。
本次未提供有效用户参数，使用明确的测试占位 openid、AppID 及 example.test 通知地址（仅本次进程环境变量，不作为有效商户配置写入代码）。
平台返回 `e004 服务处理异常,请联系服务方`，约 12.7 秒返回；测试失败，未取得平台订单号或微信调起参数，未完成支付。
此结果说明本次返回不再是 1004 验签失败，但不能证明成功下单；需有效测试 openid、对应 AppID、通知地址等信息后继续联调，平台错误具体原因仍需结合有效参数或平台日志确认。

## 灰度环境真实创建支付单验证（2026-12-11）

联调测试支持 `CHENGXINFU_API_HOST=https://qr.chengxinfu.com`，仅允许官方测试或灰度域名，默认仍是测试域名。
本次向灰度 `/industrial/payment/order` 发送 0.01 元请求，沿用官方测试参数页的机构、商户及 RSA 密钥，用户参数使用占位值。
实际返回应答码 1004（验签失败），响应 serialNo 未匹配，未取得订单号或调起参数。
这次请求使用的是测试环境密钥，不能证明该密钥适用于灰度环境；需取得与灰度机构、商户配置相匹配的平台公钥、机构私钥及有效用户参数后继续验证。
没有改用 Demo 中的其他机构或商户信息执行交易。

## Java Demo 密钥对照（2026-12-11）

联调增加 `CHENGXINFU_KEY_SOURCE=java-demo`，从官方 zip 的 `PrdTest.java` 动态提取 `wp_public_key`（平台公钥）与 `merchant_private_key`（机构私钥），不落盘密钥、不更换商户。默认仍为测试参数页密钥。

使用灰度地址、Java Demo 密钥、官方测试参数页商户及占位用户参数，真实创建 0.01 元支付单返回：
`5000 商户不存在,银联商户号:[K20241200111267]`。
相比使用测试参数页密钥时的 1004，当前请求已进入商户校验。测试仍失败，未创建成功订单；灰度需要匹配环境的商户参数。

官方 Demo 单测检查：
- `src/test/java/com/harbor/industry/IndustryApplicationTests.java` 中 SpringBootTest、Test 注解和 contextLoads 方法全部被注释，没有有效自动单测。
- `src/main/java/com/harbor/test/PrdTest.java` 提供 main 入口手动联调方法，包括下单、查询、撤销、退货和退款查询，没有自动断言。
- 本机未发现 java/javac 命令，未运行 Java 程序；本次运行的是使用 Demo 密钥的 Go 联调请求。

## Java Demo 对照复核与修正（2026-12-11）

核对 PrdTest、AbstractDatagram、RequestIndustrialDatagram、AesRsaUtil 及官方 FAQ：
- 一致项：AES 16 位随机密钥、ECB 及按 AES 块长填充、Base64；RSA PKCS#1 v1.5 公钥加密与机构私钥解密；整份 JSON 的 URL 编码；接口路径及支付/退款商户单号映射。未发现这些核心算法仍有差异。未运行 Java 程序，不声明 Java/Go 运行时交叉测试已经完成。
- 修正平台错误被序列号校验覆盖：与 Demo 先判断 code 的处理顺序一致；失败响应直接保留平台 code/msg，成功和处理中结果仍严格匹配 serialNo。新增 client/client_test.go 回归覆盖。
- 修正时间戳依赖主机时区：固定按北京时间生成，避免 UTC 部署时触发 e005；新增 UTC 主机回归测试。
- 修正定位信息漏传：FAQ 要求 order_ip 或 longlatitude，而当前统一 DTO 未提供经纬度字段，现要求有效 SceneInfo.ClientIp，不使用伪造 IP 代替；新增缺失/非法 IP 回归测试。真实下单需设置 CHENGXINFU_ORDER_IP。
- 修正退款成功时间：处理中/失败/未知状态即使带 refund_time，也不填 DTO.SuccessTime；退款查询和通知均保持一致，补充各状态回归断言。
- 待联调：灰度商户参数尚不匹配，有效 openid 等参数尚未提供；不能据此声明成功下单、退款和真实响应解密验证已完成。测试服务旧 RSA TLS 密钥交换需求仍需按已记录的联调进程配置处理。

## pay_test.go / refund_test.go 内的灰度真实请求函数

现在两个适配器测试文件各自提供实际 HTTP 请求函数，每个函数内直接声明 `const grayURL = "https://qr.chengxinfu.com"`：
- `prepay/pay_test.go`：`TestPayGrayCreateOrder`（0.01 元微信预支付）、`TestPayGrayQuery`（支付查询）。
- `refund/refund_test.go`：`TestRefundGrayCreate`（0.01 元退款申请）、`TestRefundGrayQuery`（退款查询）。

与 HTTP mock 函数分开。灰度下单函数没有开关，会直接访问灰度地址；允许明确的商户/参数错误作为已进入业务校验的结果，验签失败、网络错误、协议错误仍使测试失败。查询和实际退款缺少对应订单号时跳过。

可用有效灰度商户覆盖默认测试商户：`CHENGXINFU_ORGANIZ_NO`、`CHENGXINFU_MER_NO`、`CHENGXINFU_MER_CODE`、`CHENGXINFU_TERM_CODE`，必须对应灰度环境。
密钥默认从 internal/testutil/demo_keys.go 的明文示例常量读取；可同时设置 `CHENGXINFU_PUBLIC_KEY`、`CHENGXINFU_PRIVATE_KEY` 使用自己的密钥。
`prepay/pay_test.go` 中的灰度下单改为直接使用文件内 `grayOpenID`、`grayAppID`、`grayNotifyURL`、`grayOrderIP` 常量，不再读取这四项环境变量；占位值需替换为有效测试参数。
支付查询另需：`CHENGXINFU_ORDER_ID`（程心付平台支付订单号）。
退款申请另需：`CHENGXINFU_PAID_ORDER_ID`、`CHENGXINFU_REFUND_NO`；退款查询只额外需要 `CHENGXINFU_REFUND_NO`。重复退款测试保持同一退款单号。

完成参数设置后分开运行：
```powershell

$env:GODEBUG = 'tlsrsakex=1'
go test ./adapter/chengxinfu/prepay -run '^TestPayGrayCreateOrder$' -count=1 -timeout=60s -v
go test ./adapter/chengxinfu/prepay -run '^TestPayGrayQuery$' -count=1 -timeout=60s -v
go test ./adapter/chengxinfu/refund -run '^TestRefundGrayCreate$' -count=1 -timeout=60s -v
go test ./adapter/chengxinfu/refund -run '^TestRefundGrayQuery$' -count=1 -timeout=60s -v
```

本次验证：默认新渠道全部单测通过；四个灰度函数被发现并按未启用开关明确 Skip。未声称缺失有效灰度参数情况下真实创建或退款已经成功。

## 无开关的灰度验签验证

按用户要求移除 `CHENGXINFU_RUN_GRAY`，`TestPayGrayCreateOrder` 直接发送真实请求。默认使用文件内占位用户参数、官方测试商户参数和官方 Java Demo 密钥。
验签错误、网络错误、响应解密错误及未知异常仍导致失败；明确的商户或参数校验错误会记录实际应答，表示请求进入业务校验，不表示支付单已创建。
本次实际返回 `5000 商户不存在,银联商户号:[K20241200111267]`，该协议验证测试通过；未创建成功支付单，未执行付款。
退款申请需已支付订单及固定退款单号，缺失时仅跳过该操作，不再使用真实请求开关。

## 明文联调配置与独立 Callback 测试

- Java Demo 公共示例密钥已直接写入 `internal/testutil/demo_keys.go`，分别为 `JavaDemoPublicKey` 和 `JavaDemoPrivateKey`，均有注释。已删除 JavaDemoKeys/javaDemoKeys 函数、运行时 zip 下载及 Java 源码解析代码。
- `refund/refund_test.go` 改用明文 `grayPaidOrderID=SDKMISSINGPAY202612110001`、`grayRefundNo=SDKREFUND202612110001`，是固定虚构值，可直接编辑替换，不再读取这两项环境变量或跳过请求。
- 新增 `callback_test.go`：支付/退款通知的表单与 JSON、数字/字符串状态、null 可选字段、金额/单号/时间映射、请求体保留、缺失/伪造/篡改签名、请求体读取失败。全部离线执行。
- 本次灰度退款真实应答：申请为商户不存在；查询为 `1000 调用失败,未找到编号[105549]的合作机构`。后者仅按精确业务描述识别为进入机构校验，其他通用 1000 不放行；不代表退款成功。

## RSA 公私钥格式兼容与单测

支持带完整 BEGIN/END 标记的 PEM：
- `-----BEGIN PUBLIC KEY-----`：PKIX 公钥。
- `-----BEGIN RSA PUBLIC KEY-----`：PKCS#1 公钥。
- `-----BEGIN PRIVATE KEY-----`：未加密 PKCS#8 私钥。
- `-----BEGIN RSA PRIVATE KEY-----`：未加密 PKCS#1 私钥。

继续支持纯 Base64 DER。配置首尾空白、CRLF 换行、UTF-8 BOM 可自动处理；空密钥、损坏 PEM、非 RSA 密钥和加密私钥明确拒绝。
新增 `client/sign_test.go`，覆盖 16 种公私钥格式/编码组合，每种均验证解析与真实 RSA/AES 加解密，并覆盖 9 类异常配置。
验证：`go test ./adapter/chengxinfu/client -run '^TestNewCipher' -count=1 -v` 通过。

## 支付退款默认地址

从 v0.3.45 起，prepay.NewPay / refund.NewRefund 在 ApiHost 为空或仅含空白时，使用 enum.DefaultPaymentRefundAPIHost（https://qr.chengxinfu.com）。显式指定的测试地址仍保留。
默认值只放在支付及退款构造入口，公共 NewApi/client.New 仍要求传入地址，后续转账不会自动继承交易域名。
新增 default_host_test.go，使用 mock transport 验证下单、查询、关单、退款、退款查询均正确选址，测试不发送外网请求。
默认回调验签密钥统一由 enum.DefaultSignKey 维护，Extra.SignKey 省略时 API 与回调均自动补默认值。业务项目不需要保存或传入 SignKey。保留显式配置兼容性；省略时 JSON 不包含 sign_key。默认值及正确/错误通知签名已补单测。
