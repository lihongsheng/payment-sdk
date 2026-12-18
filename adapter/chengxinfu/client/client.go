package client

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
	"github.com/singer-stack-lab/payment-sdk/config"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client 负责加密报文的 HTTP 交互，业务 DTO 转换由支付和退款适配器处理。
type Client struct {
	// Cipher 请求加密与响应解密组件。
	Cipher *Cipher
	// HTTP HTTP 客户端，支持请求超时及代理。
	HTTP *http.Client
	// host, organizNo, version 请求地址、机构渠道号及协议版本。
	host, organizNo, version string
}

// New 根据渠道配置初始化协议客户端，复用代理配置并设置 30 秒请求超时。
func New(c config.Config, organizNo string) (*Client, error) {
	u, e := url.Parse(c.ApiHost)
	if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("chengxinfu: invalid ApiHost")
	}
	cipher, e := NewCipher(c.Cert.PublicKey, c.Cert.CertPrivateKey)
	if e != nil {
		return nil, e
	}
	transport, e := c.NewTransport()
	if e != nil {
		return nil, e
	}
	version := c.Version
	if version == "" {
		version = "1.0"
	}
	return &Client{cipher, &http.Client{Transport: transport, Timeout: 30 * time.Second}, strings.TrimRight(c.ApiHost, "/"), organizNo, version}, nil
}

// Post 加密参数、发送请求并核对响应序列号和响应码，再解密结果；第二个返回值保留原始响应供 OriginResponse 使用。
func (c *Client) Post(ctx context.Context, path string, in interface{}) (*model.Result, string, error) {
	plain, e := json.Marshal(in)
	if e != nil {
		return nil, "", e
	}
	data, sig, e := c.Cipher.Encrypt(plain)
	if e != nil {
		return nil, "", e
	}
	id := make([]byte, 16)
	if _, e = rand.Read(id); e != nil {
		return nil, "", e
	}
	encoded, _ := json.Marshal(data)
	env := model.Envelope{SerialNo: strings.ToUpper(hex.EncodeToString(id)), Version: c.version, Timestamp: time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102150405.000"), Data: encoded, Signature: sig, OrganizNo: c.organizNo}
	env.Timestamp = strings.ReplaceAll(env.Timestamp, ".", "")
	body, e := json.Marshal(env)
	if e != nil {
		return nil, "", e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.host+path, strings.NewReader(url.QueryEscape(string(body))))
	if e != nil {
		return nil, "", e
	}
	// 官方 Java Demo 使用 URLEncoder.encode 对整份加密 JSON 编码；必须编码 Base64 中的 +、/、=，避免平台解码时改变密文。
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	resp, e := c.HTTP.Do(req)
	if e != nil {
		return nil, "", e
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e != nil {
		return nil, "", e
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("chengxinfu: HTTP %d", resp.StatusCode)
	}
	var result model.Envelope
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, "", e
	}

	// 0000 为调用成功；退款另接受 0101（成功）和 0102（处理中），业务状态读取 refund_status。
	if result.Code != ce.ResponseCodeSuccess && !(strings.Contains(path, "refund") && (result.Code == ce.ResponseCodeRefundSuccess || result.Code == ce.ResponseCodeRefundProcessing)) {
		return nil, "", fmt.Errorf("chengxinfu: %s %s", result.Code, result.Msg)
	}
	// 平台失败响应可能没有原序列号，先返回平台错误；仅处理成功/处理中结果时强制关联本次请求。
	if result.SerialNo != env.SerialNo {
		return nil, "", fmt.Errorf("chengxinfu: response serialNo mismatch")
	}
	if result.Code == ce.ResponseCodeRefundProcessing && (len(result.Data) == 0 || string(result.Data) == "null") {
		return &model.Result{RefundStatus: model.Text(ce.RefundStateProcessing)}, string(raw), nil
	}
	var encrypted string
	if e = json.Unmarshal(result.Data, &encrypted); e != nil {
		return nil, "", fmt.Errorf("chengxinfu: expected encrypted response data")
	}
	decoded, e := c.Cipher.Decrypt(encrypted, result.Signature)
	if e != nil {
		return nil, "", e
	}
	var out model.Result
	if e = json.Unmarshal(decoded, &out); e != nil {
		return nil, "", e
	}
	return &out, string(raw), nil
}
