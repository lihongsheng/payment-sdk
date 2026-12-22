package testutil

import (
	"os"
	"strings"
	"testing"

	"encoding/json"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
)

// RequiredEnv 读取联调必需参数；启用真实请求后缺失参数应明确失败，避免占位值伪装成成功测试。
func RequiredEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("real gray request requires %s", name)
	}
	return value
}

// GrayConfig 读取匹配灰度环境的商户配置；默认使用文件内的官方 Java Demo 公开示例密钥，也可用环境变量成对覆盖。
func GrayConfig(t *testing.T, host string) config.Config {
	if os.Getenv("CHENGXINFU_LIVE_TEST") != "1" {
		t.Skip("live gateway disabled")
	}
	t.Helper()

	if host != "https://qr.chengxinfu.com" {
		t.Fatal("gray request must use the official gray URL")
	}
	extra := ce.Extra{OrganizNo: grayEnv("CHENGXINFU_ORGANIZ_NO", "105549"), MerNo: grayEnv("CHENGXINFU_MER_NO", "99911325651RE1R"), MerCode: grayEnv("CHENGXINFU_MER_CODE", "K20241200111267"), TermCode: grayEnv("CHENGXINFU_TERM_CODE", "1011215692596")}
	public, private := os.Getenv("CHENGXINFU_PUBLIC_KEY"), os.Getenv("CHENGXINFU_PRIVATE_KEY")
	if public == "" && private == "" {
		public, private = JavaDemoPublicKey, JavaDemoPrivateKey
	} else if public == "" || private == "" {
		t.Fatal("CHENGXINFU_PUBLIC_KEY and CHENGXINFU_PRIVATE_KEY must be configured together")
	}
	if _, err := client.NewCipher(public, private); err != nil {
		t.Fatalf("gray RSA configuration: %v", err)
	}
	b, err := json.Marshal(extra)
	if err != nil {
		t.Fatal(err)
	}
	return config.Config{ApiHost: host, Cert: config.Cert{PublicKey: public, CertPrivateKey: private}, Extra: string(b)}
}

// grayEnv 未提供灰度商户配置时使用官方测试商户，用于确认请求已进入商户校验，不声明能创建成功订单。
func grayEnv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// CheckGrayBusinessResult 仅允许明确的商户/参数校验错误作为协议验证结果；验签、网络、解密及未知错误仍失败。
func CheckGrayBusinessResult(t *testing.T, err error, operation string) bool {
	t.Helper()
	if err == nil {
		return true
	}
	// 灰度退款查询的机构不存在也用通用 1000 返回，只接受实测的明确业务描述，不放宽所有调用失败。
	if strings.HasPrefix(err.Error(), "chengxinfu: "+ce.ResponseCodeRequestFailed+" ") && strings.Contains(err.Error(), "未找到编号[") && strings.Contains(err.Error(), "]的合作机构") {
		t.Logf("灰度%s真实请求已进入机构校验（非交易成功）：%v", operation, err)
		return false
	}
	codes := []string{ce.ResponseCodeOrderNotFound, ce.ResponseCodeRefundOrderNotFound, ce.ResponseCodeMerchantNotFound, ce.ResponseCodeInvalidParameter, ce.ResponseCodeEmptyParameter, ce.ResponseCodeMissingParameter, ce.ResponseCodeInvalidMerchantConfig, ce.ResponseCodeInvalidChannelConfig, ce.ResponseCodePaywayMismatch, ce.ResponseCodeMerchantDeviceMismatch, ce.ResponseCodeOrderMerchantMismatch, ce.ResponseCodeChannelMerchantMismatch, ce.ResponseCodeChannelTerminalMismatch}
	for _, code := range codes {
		if strings.HasPrefix(err.Error(), "chengxinfu: "+code+" ") {
			t.Logf("灰度%s真实请求已进入业务校验（非交易成功）：%v", operation, err)
			return false
		}
	}
	t.Fatalf("灰度请求未通过协议验证：%v", err)
	return false
}
