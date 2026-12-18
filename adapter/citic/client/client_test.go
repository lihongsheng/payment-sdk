package client_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/singer-stack-lab/payment-sdk/adapter/citic"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/model"
)

func TestGatewayErrorsAndSignedResponse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload any
		status  int
		fail    bool
	}{
		{"gateway error", map[string]any{"code": "NLR0302", "message": "请先开通白名单"}, 200, true},
		{"communication failure", map[string]any{"code": ce.GatewaySuccess, "data": map[string]any{"status": "1", "message": "bad request"}}, 200, true},
		{"business failure", map[string]any{"code": ce.GatewaySuccess, "data": map[string]any{"status": "0", "resultCode": "1", "errCode": "BAD_PARAM", "errMsg": "参数错误"}}, 200, true},
		{"missing status", map[string]any{"code": ce.GatewaySuccess, "data": map[string]any{}}, 200, true},
		{"wrong merchant", map[string]any{"code": ce.GatewaySuccess, "data": map[string]any{"status": "0", "resultCode": "0", "mchId": "OTHER"}}, 200, true},
		{"JSON string data", map[string]any{"code": ce.GatewaySuccess, "data": `{"status":0,"resultCode":0,"mchId":"711101000000001"}`}, 200, false},
		{"HTTP failure", nil, 500, true}, {"no redirects", nil, 302, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := testutil.New(t, func(*http.Request, map[string]any) any { return nil })
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 200 {
					w.WriteHeader(tc.status)
					return
				}
				g.Respond(t, w, tc.payload)
			}))
			defer server.Close()
			c := g.Config
			c.ApiHost = server.URL
			api, e := citic.NewApi(c)
			if e != nil {
				t.Fatal(e)
			}
			_, _, e = api.Client.Post(context.Background(), ce.TranQuery, map[string]string{"mchId": c.MchID})
			if (e != nil) != tc.fail {
				t.Fatalf("error=%v want failure=%v", e, tc.fail)
			}
		})
	}
	g := testutil.New(t, func(*http.Request, map[string]any) any { t.Error("canceled request sent"); return nil })
	api, e := citic.NewApi(g.Config)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e = api.Client.Post(ctx, ce.TranQuery, nil); e == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestClientActuallyUsesConfiguredProxy(t *testing.T) {
	g := testutil.New(t, func(*http.Request, map[string]any) any { return map[string]any{"status": 0, "resultCode": 0} })
	var forwarded atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded.Add(1)
		if r.URL.Host != "citic.invalid" {
			t.Errorf("proxy request host %s", r.URL.Host)
		}
		g.Server.Config.Handler.ServeHTTP(w, r)
	}))
	defer proxy.Close()
	enabled := true
	c := g.Config
	var extra ce.Extra
	if err := json.Unmarshal([]byte(c.Extra), &extra); err != nil {
		t.Fatal(err)
	}
	setProxy := func(value *bool) {
		t.Helper()
		extra.UseProxy = value
		b, err := json.Marshal(extra)
		if err != nil {
			t.Fatal(err)
		}
		c.Extra = string(b)
	}
	setProxy(&enabled)
	if _, err := citic.NewApi(c); err == nil || !strings.Contains(err.Error(), "Proxy.Host") {
		t.Fatalf("expected missing proxy host error, got %v", err)
	}
	c.Proxy.Host = proxy.URL
	c.ApiHost = "http://citic.invalid/api/public"
	api, e := citic.NewApi(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = api.Client.Post(context.Background(), ce.TranQuery, map[string]string{"mchId": c.MchID}); e != nil {
		t.Fatal(e)
	}
	if forwarded.Load() != 1 {
		t.Fatal("proxy did not receive request")
	}
	direct := false
	setProxy(nil)
	api, e = citic.NewApi(c)
	if e != nil {
		t.Fatal(e)
	}
	u, err := api.Client.HTTP.Transport.(*http.Transport).Proxy(nil)
	if err != nil || u.String() != proxy.URL {
		t.Fatalf("unset use_proxy lost configured proxy: %v, %v", u, err)
	}
	setProxy(&direct)
	c.Proxy.Host = "malformed%proxy"
	c.ApiHost = g.Server.URL
	api, e = citic.NewApi(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = api.Client.Post(context.Background(), ce.TranQuery, map[string]string{"mchId": c.MchID}); e != nil {
		t.Fatal(e)
	}
	if api.Client.HTTP.Transport.(*http.Transport).Proxy != nil || forwarded.Load() != 1 {
		t.Fatal("direct mode still used proxy")
	}
}

func TestBoundedBodyAndUnsignedResponse(t *testing.T) {
	if _, e := client.ReadBody(strings.NewReader(strings.Repeat("x", client.MaxBodySize+1))); e == nil {
		t.Fatal("oversize body accepted")
	}
	g := testutil.New(t, func(*http.Request, map[string]any) any { return nil })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":"AAAAAAA","data":{"status":0,"resultCode":0}}`)
	}))
	defer server.Close()
	c := g.Config
	c.ApiHost = server.URL
	api, e := citic.NewApi(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = api.Client.Post(context.Background(), ce.TranQuery, nil); e == nil {
		t.Fatal("accepted unsigned response")
	}
}

func TestCustomTLSRootCA(t *testing.T) {
	gateway := testutil.New(t, func(*http.Request, map[string]any) any { return map[string]any{"status": 0, "resultCode": 0} })
	server := httptest.NewTLSServer(gateway.Server.Config.Handler)
	defer server.Close()
	c := gateway.Config
	c.ApiHost = server.URL
	var extra map[string]any
	if e := json.Unmarshal([]byte(c.Extra), &extra); e != nil {
		t.Fatal(e)
	}
	extra["tls_root_ca"] = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	b, _ := json.Marshal(extra)
	c.Extra = string(b)
	api, e := citic.NewApi(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = api.Client.Post(context.Background(), ce.TranQuery, map[string]string{"mchId": c.MchID}); e != nil {
		t.Fatal(e)
	}
	extra["tls_root_ca"] = "invalid"
	b, _ = json.Marshal(extra)
	c.Extra = string(b)
	if _, e = citic.NewApi(c); e == nil {
		t.Fatal("invalid TLS root accepted")
	}
}

type headerLogger struct {
	headers http.Header
}

func (l *headerLogger) Info(msg string, fields ...any) {
	if msg != "中信网关请求头" || len(fields) != 2 || fields[0] != "headers" {
		return
	}
	headers := fields[1].(map[string]string)
	l.headers = make(http.Header)
	for k, v := range headers {
		l.headers.Set(k, v)
	}
	delete(headers, ce.HeaderSignature)
}
func TestRequestHeaderLogger(t *testing.T) {
	received := make(chan http.Header, 1)
	g := testutil.New(t, func(r *http.Request, _ map[string]any) any {
		received <- r.Header.Clone()
		return map[string]string{"status": "0", "resultCode": "0"}
	})
	logger := new(headerLogger)
	g.Config.Logger = logger
	api, err := citic.NewApi(g.Config)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = api.Client.Post(context.Background(), ce.TranWechatJSAPI, model.PayRequest{Merchant: api.Merchant(), OutTradeNo: "0012345"})
	if err != nil {
		t.Fatal(err)
	}
	actual := <-received
	if logger.headers.Get(ce.HeaderSerialNo) != "0012345" {
		t.Fatal("missing final serial number")
	}
	for _, k := range []string{ce.HeaderMerchantNo, ce.HeaderTranCode, ce.HeaderTimestamp, ce.HeaderSerialNo, ce.HeaderSignature, ce.HeaderSessionKey, ce.HeaderSignCertNo, ce.HeaderEncryptCertNo, ce.HeaderCiticCertNo} {
		if actual.Get(k) == "" || actual.Get(k) != logger.headers.Get(k) {
			t.Errorf("header mismatch: %s", k)
		}
	}
}
