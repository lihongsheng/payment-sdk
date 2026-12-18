package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/enum"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/internal/testutil"
	"github.com/singer-stack-lab/payment-sdk/adapter/chengxinfu/model"
)

// TestPostErrorWithoutSerialNo 保留平台失败原因，但成功或处理中响应仍须关联原请求。
func TestPostErrorWithoutSerialNo(t *testing.T) {
	conf := testutil.New(t, testutil.Reply{})
	for _, tc := range []struct{ name, code, path, want string }{
		{"signature error", ce.ResponseCodeSignatureVerificationFailed, "/industrial/payment/order", ce.ResponseCodeSignatureVerificationFailed},
		{"merchant error", ce.ResponseCodeMerchantNotFound, "/industrial/payment/order", ce.ResponseCodeMerchantNotFound},
		{"success without serial", ce.ResponseCodeSuccess, "/industrial/payment/order", "serialNo mismatch"},
		{"pending without serial", ce.ResponseCodeRefundProcessing, "/industrial/refund/order", "serialNo mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(model.Envelope{Code: tc.code, Msg: "platform message"})
			}))
			defer server.Close()
			conf.ApiHost = server.URL
			c, err := client.New(conf, "org1")
			if err != nil {
				t.Fatal(err)
			}
			got, _, err := c.Post(context.Background(), tc.path, model.Merchant{})
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("result=%+v error=%v want %s", got, err, tc.want)
			}
		})
	}
}

// TestPostTimestampInBeijing 验证 SDK 部署到 UTC 主机时仍按北京时间生成平台时间戳。
func TestPostTimestampInBeijing(t *testing.T) {
	old := time.Local
	time.Local = time.UTC
	defer func() { time.Local = old }()
	conf := testutil.New(t, testutil.Reply{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			http.Error(w, "read", 500)
			return
		}
		body, err := url.QueryUnescape(string(b))
		if err != nil {
			t.Error(err)
			http.Error(w, "encoding", 500)
			return
		}
		var env model.Envelope
		if err = json.Unmarshal([]byte(body), &env); err != nil {
			t.Error(err)
			http.Error(w, "JSON", 500)
			return
		}
		stamp, err := time.ParseInLocation("20060102150405.000", env.Timestamp[:14]+"."+env.Timestamp[14:], time.FixedZone("CST", 8*3600))
		if err != nil {
			t.Error(err)
		} else if delta := time.Since(stamp); delta < -time.Second || delta > 5*time.Second {
			t.Errorf("timestamp differs from Beijing time: %s", env.Timestamp)
		}
		json.NewEncoder(w).Encode(model.Envelope{SerialNo: env.SerialNo, Code: ce.ResponseCodeOrderNotFound})
	}))
	defer server.Close()
	conf.ApiHost = server.URL
	c, err := client.New(conf, "org1")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = c.Post(context.Background(), "/industrial/query/order", model.Merchant{})
	if err == nil || !strings.Contains(err.Error(), ce.ResponseCodeOrderNotFound) {
		t.Fatalf("unexpected query result: %v", err)
	}
}
