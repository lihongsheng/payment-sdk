package chengxinfu

import (
	"encoding/json"
	"fmt"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/client"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
	"github.com/singer-stack-lab/payment-sdk/config"
	"time"
)

// Api 汇集渠道配置和协议客户端，供支付和退款适配器复用。
type Api struct {
	// Client 负责加密报文请求与响应解密的协议客户端。
	Client *client.Client
	// Extra 机构、商户、终端及回调验签配置。
	Extra enum.Extra
}

// NewApi 校验商户标识并初始化客户端；回调专用密钥在解析通知时单独校验。
func NewApi(c config.Config) (*Api, error) {
	var extra enum.Extra
	if e := json.Unmarshal([]byte(c.Extra), &extra); e != nil {
		return nil, fmt.Errorf("chengxinfu: invalid Extra: %w", e)
	}
	if extra.OrganizNo == "" || extra.MerNo == "" || extra.MerCode == "" || extra.TermCode == "" {
		return nil, fmt.Errorf("chengxinfu: organiz_no, mer_no, mer_code and term_code are required")
	}
	if extra.SignKey == "" {
		extra.SignKey = enum.DefaultSignKey
	}
	cl, e := client.New(c, extra.OrganizNo)
	if e != nil {
		return nil, e
	}
	return &Api{cl, extra}, nil
}

// Merchant 构造各业务接口共用的机构号及内部商户号。
func (a *Api) Merchant() model.Merchant {
	return model.Merchant{OrganizNo: a.Extra.OrganizNo, MerNo: a.Extra.MerNo}
}

// ParseTime 按北京时间解析平台无时区的交易时间，缺省值保留为零时间。
func ParseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	loc := time.FixedZone("CST", 8*3600)
	return time.ParseInLocation("2006-01-02 15:04:05", s, loc)
}
