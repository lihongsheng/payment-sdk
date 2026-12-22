package chengxinfu_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	sdk "github.com/lihongsheng/payment-sdk"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/client"
	ce "github.com/lihongsheng/payment-sdk/adapter/chengxinfu/enum"
	"github.com/lihongsheng/payment-sdk/adapter/chengxinfu/model"
	opts "github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
	r "github.com/lihongsheng/payment-sdk/enum/refund"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func keypair(t *testing.T) (string, string) {
	t.Helper()
	k, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	pub, e := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if e != nil {
		t.Fatal(e)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})), string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}
func TestSDKRoundTrip(t *testing.T) {
	platformPub, platformPrivate := keypair(t)
	merchantPub, merchantPrivate := keypair(t)
	serverCipher, e := client.NewCipher(merchantPub, platformPrivate)
	if e != nil {
		t.Fatal(e)
	}
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var env model.Envelope
		if e := json.NewDecoder(decodedRequestBody(t, req)).Decode(&env); e != nil {
			t.Error(e)
			http.Error(w, "bad JSON", 400)
			return
		}
		if env.OrganizNo != "105549" || len(env.Timestamp) != 17 || env.Version != "1.0" || len(env.SerialNo) != 32 {
			t.Error("invalid envelope")
		}
		var encrypted string
		json.Unmarshal(env.Data, &encrypted)
		plain, e := serverCipher.Decrypt(encrypted, env.Signature)
		if e != nil {
			t.Error(e)
			http.Error(w, "bad encryption", 400)
			return
		}
		var in map[string]string
		if e = json.Unmarshal(plain, &in); e != nil {
			t.Error(e)
		}
		if in["mer_no"] != "99911325651RE1R" || in["organiz_no"] != "105549" {
			t.Error("missing merchant")
		}
		requests = append(requests, req.URL.Path)
		result := model.Result{OrderID: "platform1"}
		code := ce.ResponseCodeSuccess
		switch req.URL.Path {
		case "/industrial/payment/order":
			if in["mer_code"] != "K20241200111267" || in["term_code"] != "1011215692596" || in["order_amt"] != "0.01" || in["mer_order_id"] != "order1" || in["open_id"] != "openid" {
				t.Error("incorrect payment fields")
			}
			if in["payway_code"] == ce.PaywayWechatJSAPI {
				result.WxJSAPI = `{"appId":"wx123","timeStamp":"123","nonceStr":"abc","package":"prepay_id=123","signType":"RSA","paySign":"signed"}`
			} else if in["payway_code"] == ce.PaywayAlipayJSAPI {
				result.TradeNo = "ali1"
			} else {
				t.Error("wrong payway")
			}
		case "/industrial/query/order":
			result.MerOrderID = "order1"
			result.OrderAmt = "0.01"
			result.OrderStatus = "1"
			result.TradeTime = "2026-12-11 10:00:00"
		case "/industrial/refund/order":
			if in["refund_amt"] != "0.01" || in["r_mer_order_id"] != "refund1" || in["order_id"] != "platform1" {
				t.Error("incorrect refund fields")
			}
			code = ce.ResponseCodeRefundSuccess
			result.RefundID = "refundPlatform1"
			result.MerOrderID = "refund1"
			result.RefundAmt = "0.01"
			result.RefundStatus = "1"
		case "/industrial/refundQuery/order":
			if in["mer_order_id"] != "refund1" {
				t.Error("refund query must use refund number")
			}
			code = ce.ResponseCodeRefundProcessing
			result.RefundID = "refundPlatform1"
			result.MerOrderID = "refund1"
			result.RefundAmt = "0.01"
			result.RefundStatus = "0"
		case "/industrial/close/order":
			if in["order_id"] != "platform1" {
				t.Error("incorrect close identifier")
			}
		default:
			t.Error("unexpected path")
		}
		b, _ := json.Marshal(result)
		data, sig, e := serverCipher.Encrypt(b)
		if e != nil {
			t.Error(e)
		}
		raw, _ := json.Marshal(data)
		json.NewEncoder(w).Encode(model.Envelope{SerialNo: env.SerialNo, Version: env.Version, Data: raw, Signature: sig, Code: code})
	}))
	defer server.Close()
	conf := config.Config{ApiHost: server.URL, Cert: config.Cert{PublicKey: platformPub, CertPrivateKey: merchantPrivate}, Extra: `{"organiz_no":"105549","mer_no":"99911325651RE1R","mer_code":"K20241200111267","term_code":"1011215692596"}`}
	ctx := context.Background()
	rawConfig, marshalErr := json.Marshal(conf)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if err := sdk.ValidateConfig(channel.Channel_Chengxinfu, string(rawConfig)); err != nil {
		t.Fatal(err)
	}
	pay, e := sdk.Payment(channel.Channel_Chengxinfu, opts.WithConfig(string(rawConfig)), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_LITE))
	if e != nil {
		t.Fatal(e)
	}
	order := &dto.PayOrder{Order: dto.Order{OrderNo: "order1", PayAmount: dto.Amount{Total: 1}}, Payer: dto.Payer{OpenID: "openid", AppID: "wx123"}, SceneInfo: &dto.SceneInfo{ClientIp: "192.0.2.1"}, NotifyUrl: "https://example.test/notify"}
	response, e := pay.Pay(ctx, order)
	if e != nil {
		t.Fatal(e)
	}
	if response.TradeNo != "platform1" || response.Status != p.Status_Pending || response.Action.Parameters["package"] != "prepay_id=123" {
		t.Fatalf("unexpected pay response: %+v", response)
	}
	ali, e := sdk.Payment(channel.Channel_Chengxinfu, opts.WithAcquirer(conf), opts.WithPayment(p.Payment_Alipay), opts.WithPaymentProduct(p.PaymentProduct_JSAPI))
	if e != nil {
		t.Fatal(e)
	}
	ar, e := ali.Pay(ctx, order)
	if e != nil || ar.Action.Parameters["tradeNO"] != "ali1" {
		t.Fatalf("Alipay: %+v %v", ar, e)
	}
	detail, e := pay.Query(ctx, dto.Query{OrderNo: "order1"})
	if e != nil || detail.Status != p.Status_Success || detail.PayAmount.Total != 1 || detail.SuccessTime == 0 {
		t.Fatalf("query: %+v %v", detail, e)
	}
	if e = pay.Close(ctx, dto.CloseQuery{TradeNo: "platform1"}); e != nil {
		t.Fatal(e)
	}
	refund, e := sdk.Refund(channel.Channel_Chengxinfu, opts.WithAcquirer(conf), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_JSAPI))
	if e != nil {
		t.Fatal(e)
	}
	rd, e := refund.Refund(ctx, &dto.RefundRequest{RefundNo: "refund1", TradeNo: "platform1", OrderNo: "order1", Amount: dto.Amount{Total: 1}})
	if e != nil || rd.Status != r.Status_Success || rd.TradeRefundNo != "refundPlatform1" {
		t.Fatalf("refund: %+v %v", rd, e)
	}
	rd, e = refund.Query(ctx, dto.RefundQuery{RefundNo: "refund1", OrderNo: "order1"})
	if e != nil || rd.Status != r.Status_Pending {
		t.Fatalf("refund query: %+v %v", rd, e)
	}
	if len(requests) != 6 {
		t.Fatalf("got %d requests", len(requests))
	}
	if _, e = pay.Pay(ctx, nil); e == nil {
		t.Fatal("nil order accepted")
	}
	if _, e = pay.Query(ctx, dto.Query{}); e == nil {
		t.Fatal("empty query accepted")
	}
	if _, e = sdk.Payment(channel.Channel_Chengxinfu, opts.WithAcquirer(conf), opts.WithPayment(p.Payment_Wechat), opts.WithPaymentProduct(p.PaymentProduct_H5)); e == nil {
		t.Fatal("unsupported product accepted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = pay.Query(cancelled, dto.Query{OrderNo: "order1"}); e == nil {
		t.Fatal("cancel ignored")
	}
}
func TestCryptoAndMalformedData(t *testing.T) {
	pub, priv := keypair(t)
	c, e := client.NewCipher(pub, priv)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{`{}`, `{"中文":"支付"}`, strings.Repeat("a", 32)} {
		data, sig, e := c.Encrypt([]byte(s))
		if e != nil {
			t.Fatal(e)
		}
		plain, e := c.Decrypt(data, sig)
		if e != nil || string(plain) != s {
			t.Fatalf("round trip: %s %v", plain, e)
		}
		if _, e = c.Decrypt("AA==", sig); e == nil {
			t.Fatal("invalid block accepted")
		}
		if _, e = c.Decrypt(data, "bad"); e == nil {
			t.Fatal("invalid signature accepted")
		}
	}
	if _, e = client.NewCipher("bad", priv); e == nil {
		t.Fatal("invalid key accepted")
	}
}
func TestOfficialCallbackVector(t *testing.T) {
	values := map[string]string{"mer_order_id": "CBC92E5GTL000083202004121010143", "trade_no": "11420200410120144102483", "mer_no": "2001071119360E5Riu", "order_amt": "0.01", "payway_code": "QR_WECHAT_BARPAY", "order_id": "202004101201444525348059", "order_status": "1", "order_title": "住宿酒店", "mer_code": "W00000000001381", "device_no": "CBC92E5GTL000083", "order_time": "2020-04-10 12:01:44", "trade_time": "2020-04-10 12:01:47", "gateway_mer_order_id": "2020041012014445269", "sign": "A31998F2E0549E0A80B2A4B3A0473784"}
	key := "07714583f82b4db8b675b32cd5e0969743"
	if e := client.VerifyCallback(values, key); e != nil {
		t.Fatal(e)
	}
	c := config.Config{Extra: `{"mer_no":"2001071119360E5Riu","sign_key":"07714583f82b4db8b675b32cd5e0969743"}`}
	b, _ := json.Marshal(values)
	req := httptest.NewRequest("POST", "/notify", strings.NewReader(string(b)))
	detail, e := chengxinfu.CallbackPaymentParse(context.Background(), c, req)
	if e != nil || detail.PayAmount.Total != 1 || detail.Status != p.Status_Success {
		t.Fatalf("callback %+v %v", detail, e)
	}
	values["order_amt"] = "1.00"
	b, _ = json.Marshal(values)
	req = httptest.NewRequest("POST", "/notify", strings.NewReader(string(b)))
	if _, e = chengxinfu.CallbackPaymentParse(context.Background(), c, req); e == nil {
		t.Fatal("tampering accepted")
	}
	values = map[string]string{"mer_no": "2001071119360E5Riu", "mer_order_id": "refund1", "refund_id": "r1", "order_id": "o1", "refund_status": "1", "refund_amt": "0.01", "refund_time": "2026-12-11 10:00:00"}
	values["sign"] = client.CallbackSign(values, key)
	b, _ = json.Marshal(values)
	req = httptest.NewRequest("POST", "/notify", strings.NewReader(string(b)))
	rd, e := chengxinfu.CallbackRefundParse(context.Background(), c, req)
	if e != nil || rd.Status != r.Status_Success || rd.TradeNo != "o1" || rd.OrderNo != "" {
		t.Fatalf("refund callback %+v %v", rd, e)
	}
}
func TestAmountsAndStates(t *testing.T) {
	for _, n := range []int64{1, 10, 100, 12345, 9007199254740993} {
		s := model.Amount(n)
		got, e := model.Cents(s)
		if e != nil || got != n {
			t.Fatalf("%d => %s => %d %v", n, s, got, e)
		}
	}
	for _, s := range []string{"", "-1", "1.001", "1.x", "1.2.3", "92233720368547758.08"} {
		if _, e := model.Cents(s); e == nil {
			t.Fatalf("invalid amount accepted: %s", s)
		}
	}
	if ce.PaymentStatus("6") != p.Status_Success || ce.PaymentStatus("5") != p.Status_Refund {
		t.Fatal("incorrect refund payment mapping")
	}
	var state model.Result
	for _, s := range []string{`{"order_status":1}`, `{"order_status":"1"}`} {
		if e := json.Unmarshal([]byte(s), &state); e != nil || state.OrderStatus != "1" {
			t.Fatal("numeric state failed")
		}
	}
	if channel.Channel_Chengxinfu.String() != "Chengxinfu" || channel.Channel_Chengxinfu.Number() != 7 {
		t.Fatal("protobuf descriptor missing channel")
	}
	tm, e := chengxinfu.ParseTime("2026-12-11 10:00:00")
	if e != nil || tm.UTC().Hour() != 2 {
		t.Fatal("wrong timezone")
	}

}

func TestProtocolFailures(t *testing.T) {
	pub, priv := keypair(t)
	cipher, e := client.NewCipher(pub, priv)
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"http", "json", "serial", "business", "plaintext", "badcipher", "pending", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if mode == "timeout" {
					select {
					case <-req.Context().Done():
					case <-time.After(250 * time.Millisecond):
					}
					return
				}
				if mode == "http" {
					http.Error(w, "unavailable", 503)
					return
				}
				if mode == "json" {
					w.Write([]byte("bad JSON"))
					return
				}
				var in model.Envelope
				json.NewDecoder(decodedRequestBody(t, req)).Decode(&in)
				out := model.Envelope{SerialNo: in.SerialNo, Code: ce.ResponseCodeSuccess, Data: json.RawMessage(`{}`)}
				switch mode {
				case "serial":
					out.SerialNo = "wrong"
				case "business":
					out.Code = ce.ResponseCodeSignatureVerificationFailed
					out.Msg = "invalid signature"
				case "badcipher":
					out.Data = json.RawMessage(`"AA=="`)
					out.Signature = "bad"
				case "pending":
					out.Code = ce.ResponseCodeRefundProcessing
					out.Data = nil
				}
				json.NewEncoder(w).Encode(out)
			}))
			defer server.Close()
			c, e := client.New(config.Config{ApiHost: server.URL, Cert: config.Cert{PublicKey: pub, CertPrivateKey: priv}}, "105549")
			if e != nil {
				t.Fatal(e)
			}
			c.Cipher = cipher
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			out, _, e := c.Post(ctx, "/industrial/refund/order", model.Merchant{OrganizNo: "105549"})
			if mode == "pending" {
				if e != nil || out.RefundStatus != "0" {
					t.Fatalf("pending response lost: %+v %v", out, e)
				}
			} else if e == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

// decodedRequestBody 还原平台要求的整包 URL 编码，保留报文中 Base64 的特殊字符。
func decodedRequestBody(t *testing.T, req *http.Request) io.Reader {
	t.Helper()
	b, err := io.ReadAll(req.Body)
	if err != nil {
		t.Error(err)
		return strings.NewReader("")
	}
	plain, err := url.QueryUnescape(string(b))
	if err != nil {
		t.Error(err)
		return strings.NewReader("")
	}
	return strings.NewReader(plain)
}
