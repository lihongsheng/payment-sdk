// Package citic 接入中信银行新一代收单平台的微信和支付宝支付。
package citic

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/singer-stack-lab/payment-sdk/adapter/citic/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/model"
	"github.com/singer-stack-lab/payment-sdk/config"
)

// Api 汇集各业务复用的商户配置及协议客户端。
type Api struct {
	// Client 为已加载密钥的网关客户端。
	Client *client.Client
	// Extra 为中信渠道扩展配置。
	Extra ce.Extra
	// MchID 为收单平台商户号。
	MchID string
	// AppID 为下单时可使用的默认微信 AppID。
	AppID string
}

// NewApi 校验网关和业务商户身份；终端参数仅在下单时校验。
func NewApi(c config.Config) (*Api, error) {
	var extra ce.Extra
	if err := json.Unmarshal([]byte(c.Extra), &extra); err != nil {
		return nil, fmt.Errorf("citic: invalid Extra: %w", err)
	}
	if extra.SignCertNo == "" {
		extra.SignCertNo = c.Cert.CertificateSerialNumber
	}
	if extra.EncryptCertNo == "" {
		extra.EncryptCertNo = extra.SignCertNo
	}
	if extra.CiticCertNo == "" {
		extra.CiticCertNo = c.Cert.PublicKeyID
	}
	if c.MchID == "" || extra.MerchantNo == "" || extra.SignCertNo == "" || extra.CiticCertNo == "" {
		return nil, fmt.Errorf("citic: MchID, merchant_no, signing certificate number and platform certificate number are required")
	}
	if extra.EncryptPrivateKey == "" && extra.EncryptCertNo != extra.SignCertNo {
		return nil, fmt.Errorf("citic: distinct encryption certificate requires encrypt_private_key")
	}
	if extra.TerminalType == "" {
		extra.TerminalType = ce.TerminalTypeAPI
	}
	cl, err := client.New(c, extra)
	if err != nil {
		return nil, err
	}
	return &Api{cl, extra, c.MchID, c.AppID}, nil
}

// Merchant 构造公共业务商户身份字段。
func (a *Api) Merchant() model.Merchant {
	return model.Merchant{MchID: a.MchID, GroupNo: a.Extra.GroupNo, SignAgentNo: a.Extra.SignAgentNo}
}

// TimeLayout 为平台交易时间格式，固定按北京时间解释。
const TimeLayout = "20060102150405"

// Beijing 为平台无时区时间字段所使用的 GMT+8 时区。
var Beijing = time.FixedZone("CST", 8*3600)

// ParseTime 解析北京时间，平台未返回时间时保留零值。
func ParseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation(TimeLayout, s, Beijing)
}
