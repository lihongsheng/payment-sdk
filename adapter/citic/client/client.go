// Package client 实现中信智联网关的加密 HTTP 协议。
package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/model"
	"github.com/singer-stack-lab/payment-sdk/config"
)

// Client 负责加密请求、响应解密验签和双层业务状态检查，不自动重试支付请求。
type Client struct {
	// Cipher 为签名和加解密组件，也供通知及应答复用。
	Cipher *Cipher
	// HTTP 为独立的 HTTP 客户端，代理由 中信扩展配置 UseProxy 控制。
	HTTP *http.Client
	// host 为含接口路径的网关地址。
	host string
	// mchID 为收单商户号，用于核对响应归属。
	mchID string
	// version 为网关协议版本。
	version string
	// extra 为网关身份及证书编号配置。
	extra  ce.Extra
	logger config.Logger
}

// New 根据显式配置初始化客户端；默认地址为生产 HTTPS 网关。
func New(c config.Config, extra ce.Extra) (*Client, error) {
	if strings.TrimSpace(c.ApiHost) == "" {
		c.ApiHost = ce.DefaultAPIHost
	}
	u, err := url.Parse(c.ApiHost)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("citic: invalid ApiHost")
	}
	cipher, err := NewCipher(c.Cert.CertPrivateKey, extra.PrivateKeyPassword, extra.EncryptPrivateKey, extra.EncryptPrivateKeyPassword, c.Cert.PublicKey)
	if err != nil {
		return nil, err
	}
	// 直连时跳过代理地址校验，并在创建传输层后关闭环境代理。
	direct := extra.UseProxy != nil && !*extra.UseProxy
	if direct {
		c.Proxy = config.Proxy{}
	} else if extra.UseProxy != nil && strings.TrimSpace(c.Proxy.Host) == "" {
		return nil, fmt.Errorf("citic: Proxy.Host is required when use_proxy is true")
	}
	transport, err := c.NewTransport()
	if err != nil {
		return nil, err
	}
	if direct {
		transport.Proxy = nil
	}
	if extra.TLSRootCA != "" {
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM([]byte(extra.TLSRootCA)) {
			return nil, fmt.Errorf("citic: invalid tls_root_ca PEM")
		}
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}
	}
	version := c.Version
	if version == "" {
		version = ce.DefaultVersion
	}
	return &Client{cipher, &http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, c.ApiHost, c.MchID, version, extra, c.Logger}, nil
}

// gatewayTimestamp 对齐 Java SimpleDateFormat 的 SSSSSS，将毫秒值左补零到六位。
func gatewayTimestamp(now time.Time) string {
	return now.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02-15.04.05") + fmt.Sprintf(".%06d", now.Nanosecond()/1_000_000)
}

// Encode 对原始明文加签加密并生成协议头，通知成功应答也必须使用此方法。
func (c *Client) Encode(tranCode string, plain []byte) (http.Header, string, error) {
	body, key, sig, err := c.Cipher.Seal(plain)
	if err != nil {
		return nil, "", err
	}
	h := make(http.Header)
	for k, v := range map[string]string{
		"Content-Type": "application/json", ce.HeaderMerchantNo: c.extra.MerchantNo, ce.HeaderTranCode: tranCode,
		// Java ThreadLocalRandom.nextInt() 覆盖有符号 32 位整数的完整范围。
		ce.HeaderSerialNo:  strconv.FormatInt(int64(int32(rand.Uint32())), 10),
		ce.HeaderTimestamp: gatewayTimestamp(time.Now()),
		ce.HeaderVersion:   c.version, ce.HeaderSignCertNo: c.extra.SignCertNo, ce.HeaderEncryptCertNo: c.extra.EncryptCertNo,
		ce.HeaderCiticCertNo: c.extra.CiticCertNo, ce.HeaderSignature: sig, ce.HeaderSessionKey: key,
	} {
		h.Set(k, v)
	}
	return h, body, nil
}

// MaxBodySize 限制网关和通知报文为 4 MiB，防止无限读取外部响应。
const MaxBodySize = 4 << 20

// ReadBody 读取有界报文，不接收超过协议处理上限的数据。
func ReadBody(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxBodySize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxBodySize {
		return nil, fmt.Errorf("citic: body too large")
	}
	return b, nil
}

// Post 发送 Base64 原文正文，不再包装 JSON 或 URL 编码；返回解密后的原始响应。
func (c *Client) Post(ctx context.Context, tranCode string, in any) (*model.Result, string, error) {
	plain, err := json.Marshal(in)
	if err != nil {
		return nil, "", err
	}
	if c.logger != nil {
		c.logger.Info("中信请求加密前", "tranCode", tranCode, "body", logJSON(plain))
	}
	headers, body, err := c.Encode(tranCode, plain)
	if err != nil {
		return nil, "", err
	}
	// 预下单流水号与商户订单号一致，直接使用原字符串保留长订单号和前导零。
	if order, ok := in.(model.PayRequest); ok && order.OutTradeNo != "" {
		headers.Set(ce.HeaderSerialNo, order.OutTradeNo)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host, strings.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header = headers
	// 预下单流水号覆盖完成后再记录，避免日志回调修改实际发送的请求头。
	if c.logger != nil {
		c.logger.Info("中信网关请求头", "headers", logHeaders(headers))
		c.logger.Info("中信请求加密后", "serialNo", headers.Get(ce.HeaderSerialNo), "body", body)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if c.logger != nil {
			c.logger.Info("中信网关请求失败", "serialNo", headers.Get(ce.HeaderSerialNo), "error", err.Error())
		}
		return nil, "", fmt.Errorf("citic: HTTP request: %w", err)
	}
	defer resp.Body.Close()
	b, err := ReadBody(resp.Body)
	if c.logger != nil {
		c.logger.Info("中信网关原始响应", "serialNo", headers.Get(ce.HeaderSerialNo), "status", resp.StatusCode, "headers", logHeaders(resp.Header), "body", rawResponseLog(b, err))
	}
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("citic: HTTP status %d", resp.StatusCode)
	}
	plain, err = c.Cipher.Open(string(b), resp.Header.Get(ce.HeaderSessionKey), resp.Header.Get(ce.HeaderSignature))
	if err != nil {
		if c.logger != nil {
			c.logger.Info("中信响应解密验签失败", "serialNo", headers.Get(ce.HeaderSerialNo), "error", err.Error())
		}
		return nil, "", err
	}
	if c.logger != nil {
		c.logger.Info("中信响应解密验签成功", "serialNo", headers.Get(ce.HeaderSerialNo), "body", logJSON(plain))
	}
	var envelope model.Envelope
	if err = json.Unmarshal(plain, &envelope); err != nil {
		return nil, string(plain), fmt.Errorf("citic: decode gateway response: %w", err)
	}
	if envelope.Code != model.Text(ce.GatewaySuccess) {
		return nil, string(plain), fmt.Errorf("citic: gateway %s: %s", envelope.Code, envelope.Message)
	}
	var result model.Result
	if err = json.Unmarshal(envelope.Data, &result); err != nil {
		return nil, string(plain), fmt.Errorf("citic: decode business response: %w", err)
	}
	if result.Status != model.Text(ce.ResultSuccess) || result.ResultCode != model.Text(ce.ResultSuccess) {
		return nil, string(plain), fmt.Errorf("citic: business status=%s resultCode=%s errCode=%s: %s %s", result.Status, result.ResultCode, result.ErrCode, result.ErrMsg, result.Message)
	}
	if result.MchID != "" && result.MchID != c.mchID {
		return nil, string(plain), fmt.Errorf("citic: response merchant mismatch")
	}
	return &result, string(plain), nil
}
