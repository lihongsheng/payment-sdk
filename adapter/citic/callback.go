package citic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/lihongsheng/payment-sdk/adapter/citic/client"
	ce "github.com/lihongsheng/payment-sdk/adapter/citic/enum"
	"github.com/lihongsheng/payment-sdk/adapter/citic/model"
	"github.com/lihongsheng/payment-sdk/config/acquirer"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	p "github.com/lihongsheng/payment-sdk/enum/payment"
)

// CallbackPaymentParse 解密并验签支付通知，校验商户与必要业务字段。
// 业务方须核对订单金额、幂等处理，成功后调用 WriteCallbackSuccess 返回加密应答。
func CallbackPaymentParse(_ context.Context, c config.Config, req *http.Request) (*dto.CallbackPayDetail, error) {

	api, err := NewApi(c)
	if err != nil {
		return nil, err
	}
	return api.ParsePayment(req)
}

func (api *Api) ParsePayment(req *http.Request) (*dto.CallbackPayDetail, error) {
	if req == nil || req.Body == nil {
		return nil, fmt.Errorf("citic: callback body required")
	}
	body, err := client.ReadBody(req.Body)
	if err != nil {
		return nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	plain, err := api.Client.Cipher.Open(string(body), req.Header.Get(ce.HeaderSessionKey), req.Header.Get(ce.HeaderSignature))
	if err != nil {
		return nil, err
	}
	var in model.Notification
	if err = json.Unmarshal(plain, &in); err != nil {
		return nil, fmt.Errorf("citic: invalid notification: %w", err)
	}
	if in.MchID != api.MchID {
		return nil, fmt.Errorf("citic: callback merchant mismatch")
	}
	if in.Status != model.Text(ce.ResultSuccess) || in.ResultCode != model.Text(ce.ResultSuccess) || in.PayResult != model.Text(ce.ResultSuccess) {
		return nil, fmt.Errorf("citic: callback is not a successful payment")
	}
	if in.OutTradeNo == "" || in.TransactionID == "" || in.TotalFee <= 0 {
		return nil, fmt.Errorf("citic: missing callback order or positive amount")
	}
	stamp := in.TimeEnd
	if stamp == "" {
		stamp = in.GmtPayment
	}
	paid, err := ParseTime(stamp)
	if err != nil {
		return nil, err
	}
	var unix int64
	if !paid.IsZero() {
		unix = paid.Unix()
	}
	// 通知未区分公众号和小程序，沿用 SDK 通用的 JSAPI 产品标识。
	return &dto.CallbackPayDetail{OrderNo: in.OutTradeNo, TradeNo: in.TransactionID, PayAmount: dto.Amount{Total: int64(in.TotalFee), Currency: ce.CurrencyCNY}, Status: p.Status_Success, SuccessTime: unix, PaymentProduct: p.PaymentProduct_JSAPI.String(), BankType: in.BankType, OriginResponse: string(plain)}, nil
}

// WriteCallbackSuccess 在业务处理成功后写出官方 Demo 规定的加密、加签通知确认。
// req 为已成功验签的原始通知；不能使用通用的明文 success 应答代替。
func WriteCallbackSuccess(c config.Config, w http.ResponseWriter, req *http.Request) error {
	api, err := NewApi(c)
	if err != nil {
		return err
	}
	headers, body, err := api.SuccessResponse(req)
	if err != nil {
		return err
	}
	for k, values := range headers {
		w.Header()[k] = values
	}
	w.WriteHeader(http.StatusOK)
	_, err = io.WriteString(w, body)
	return err
}

// SuccessResponse prepares the acknowledgement for a verified notification.
func (api *Api) SuccessResponse(req *http.Request) (http.Header, string, error) {
	if req == nil || req.Header.Get(ce.HeaderTranCode) == "" {
		return nil, "", fmt.Errorf("citic: callback tranCode required")
	}
	headers, body, err := api.Client.Encode(req.Header.Get(ce.HeaderTranCode), []byte(ce.CallbackSuccess))
	if err != nil {
		return nil, "", err
	}
	if version := req.Header.Get(ce.HeaderVersion); version != "" {
		headers.Set(ce.HeaderVersion, version)
	}
	return headers, body, nil
}
