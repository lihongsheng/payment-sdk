package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/singer-stack-lab/payment-sdk/adapter/citic"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/citic/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/citic/model"
)

type logCapture map[string]map[string]any

func (l logCapture) Info(msg string, fields ...any) {
	entry := make(map[string]any)
	for i := 0; i < len(fields); i += 2 {
		entry[fields[i].(string)] = fields[i+1]
	}
	l[msg] = entry
}

func TestGatewayTraceLogs(t *testing.T) {
	logs := logCapture{}
	g := testutil.New(t, func(_ *http.Request, in map[string]any) any {
		if in["subOpenid"] != "private-payer" {
			t.Error("logging altered the request")
		}
		return map[string]any{"status": "0", "resultCode": "0", "payInfo": `{"appId":"wx-demo","paySign":"private-sign"}`}
	})
	g.Config.Logger = logs
	api, err := citic.NewApi(g.Config)
	if err != nil {
		t.Fatal(err)
	}
	_, raw, err := api.Client.Post(context.Background(), ce.TranWechatJSAPI, model.PayRequest{Merchant: api.Merchant(), OutTradeNo: "000123", SubOpenID: "private-payer"})
	if err != nil || !strings.Contains(raw, "private-sign") {
		t.Fatal("response altered", err)
	}
	for _, name := range []string{"中信请求加密前", "中信请求加密后", "中信网关原始响应", "中信响应解密验签成功"} {
		if logs[name]["body"] == nil {
			t.Errorf("missing %s", name)
		}
	}
	if logs["中信网关原始响应"]["status"] != 200 || logs["中信请求加密后"]["serialNo"] != "000123" {
		t.Fatal("missing trace fields")
	}
	encoded, _ := json.Marshal(logs)
	if strings.Contains(string(encoded), "private-") || !strings.Contains(string(encoded), "wx-demo") {
		t.Fatal("incorrect redaction")
	}
}

func TestUnverifiedResponseLog(t *testing.T) {
	logs := logCapture{}
	g := testutil.New(t, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "private-cookie")
		_, _ = w.Write([]byte(`{"code":"OLR0152","message":"NLR0306","data":"{\"buyerId\":\"private-buyer\"}"}`))
	}))
	defer server.Close()
	g.Config.ApiHost = server.URL
	g.Config.Logger = logs
	api, err := citic.NewApi(g.Config)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = api.Client.Post(context.Background(), ce.TranQuery, api.Merchant())
	if err == nil || logs["中信响应解密验签成功"] != nil || logs["中信响应解密验签失败"] == nil {
		t.Fatal("unexpected verification result")
	}
	encoded, _ := json.Marshal(logs)
	if strings.Contains(string(encoded), "private-") || !strings.Contains(string(encoded), "NLR0306") {
		t.Fatal("unexpected gateway diagnostics")
	}
}
