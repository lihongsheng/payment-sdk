// Package config adapts the structured gateway credentials used by Chengxinfu and Citic.
package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lihongsheng/payment-sdk/config/proxy"
)

type Proxy = proxy.Proxy
type Logger interface{ Info(string, ...any) }
type Cert struct {
	PublicKey               string `json:"public_key"`
	CertPrivateKey          string `json:"private_key"`
	CertificateSerialNumber string `json:"sign_cert_no,omitempty"`
	PublicKeyID             string `json:"citic_cert_no,omitempty"`
}

type Config struct {
	ApiHost string `json:"api_host,omitempty"`
	Version string `json:"version,omitempty"`
	MchID   string `json:"mch_id,omitempty"`
	AppID   string `json:"app_id,omitempty"`
	Cert    Cert   `json:"cert"`
	Extra   string `json:"-"`
	Proxy   Proxy  `json:"-"`
	Logger  Logger `json:"-"`
}

// The wire format always carries extra as a nested object, not an escaped JSON string.
type fields Config
type document struct {
	fields
	Extra json.RawMessage `json:"extra"`
}

func (c Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(document{fields(c), json.RawMessage(c.Extra)})
}

func (c *Config) UnmarshalJSON(raw []byte) error {
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("invalid channel config: %w", err)
	}
	*c = Config(doc.fields)
	c.Extra = string(doc.Extra)
	return nil
}
func (c Config) NewTransport() (*http.Transport, error) {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("unsupported default transport")
	}
	t := base.Clone()
	h := strings.TrimSpace(c.Proxy.Host)
	if h == "" {
		return t, nil
	}
	if !strings.Contains(h, "://") {
		h = "http://" + h
	}
	u, err := url.Parse(h)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5") {
		return nil, fmt.Errorf("invalid proxy address")
	}
	if c.Proxy.Port > 0 {
		u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(c.Proxy.Port))
	}
	if c.Proxy.UserName != "" {
		u.User = url.UserPassword(c.Proxy.UserName, c.Proxy.Password)
	}
	t.Proxy = http.ProxyURL(u)
	return t, nil
}
