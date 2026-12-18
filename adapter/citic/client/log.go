package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
)

// logHeaders 只保留网关相关头，避免记录 Cookie 等认证信息。
func logHeaders(h http.Header) map[string]string {
	fields := make(map[string]string)
	for _, k := range []string{"Content-Type", "Date", "X-Request-Id", ce.HeaderMerchantNo, ce.HeaderTranCode, ce.HeaderSerialNo, ce.HeaderTimestamp, ce.HeaderVersion, ce.HeaderSignCertNo, ce.HeaderEncryptCertNo, ce.HeaderCiticCertNo, ce.HeaderSignature, ce.HeaderSessionKey} {
		if v := h.Get(k); v != "" {
			fields[k] = v
		}
	}
	return fields
}

// rawResponseLog 网关拒绝请求时可能直接返回未签名的 JSON，不能当作已验签的业务结果。
func rawResponseLog(b []byte, err error) any {
	if err != nil {
		return err.Error()
	}
	if len(b) == 0 {
		return ""
	}
	if json.Valid(b) {
		return logJSON(b)
	}
	if _, err := base64.StdEncoding.DecodeString(string(b)); err == nil {
		return string(b)
	}
	return fmt.Sprintf("[非 JSON 或 Base64 响应，%d 字节]", len(b))
}

// logJSON 使用独立副本，保留长订单号精度，不改变加密、验签或业务解码的原始字节。
func logJSON(b []byte) any {
	var value any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if dec.Decode(&value) != nil {
		return "[无效 JSON]"
	}
	return filterLogValue(value, 0)
}

func filterLogValue(value any, depth int) any {
	if depth > 8 {
		return "[已省略]"
	}
	switch v := value.(type) {
	case map[string]any:
		for k, item := range v {
			switch k {
			case "data", "terminalInfo", "payInfo", "refunds":
				if s, ok := item.(string); ok {
					dec := json.NewDecoder(bytes.NewBufferString(s))
					dec.UseNumber()
					if dec.Decode(&item) != nil {
						v[k] = "***"
						continue
					}
				}
				v[k] = filterLogValue(item, depth+1)
			case "mchId", "groupno", "signAgentno", "terminal_type", "terminal_id", "app_version", "serial_num", "terminal_ip",
				"outTradeNo", "body", "totalFee", "notifyUrl", "mchCreateIp", "deviceInfo", "isRaw", "isMinipg", "subAppid", "timeStart", "timeExpire",
				"transactionId", "outRefundNo", "refundFee", "refundChannel", "code", "message", "status", "resultCode", "errCode", "errMsg", "tradeState",
				"timeEnd", "gmtPayment", "bankType", "refundId", "refundStatus", "refundTime", "appId", "timeStamp", "signType":
				switch item.(type) {
				case string, json.Number, bool, nil:
				default:
					v[k] = "***"
				}
			default:
				v[k] = "***"
			}
		}
		return v
	case []any:
		for i, item := range v {
			v[i] = filterLogValue(item, depth+1)
		}
		return v
	default:
		return "***"
	}
}
