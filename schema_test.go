package payment_sdk

import (
	"github.com/lihongsheng/payment-sdk/config/params"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"slices"
	"strings"
	"testing"
)

func TestChannelSchemas(t *testing.T) {
	var names []string
	for _, opt := range ChannelOptions() {
		names = append(names, opt.Channel)
		id := channel.Channel(channel.Channel_value[opt.Channel])
		if _, err := validator(id); err != nil {
			t.Fatalf("%s: %v", opt.Channel, err)
		}
		checkFields(t, opt.Schema)
		opt.Schema.Title = "changed"
	}
	for _, opt := range ChannelOptions() {
		if opt.Schema.Title == "changed" {
			t.Fatal("shared schema")
		}
	}
	if !slices.Equal(names, []string{"Alipay", "Wechat", "Fuiou", "Lakala", "Chengxinfu", "Citic"}) {
		t.Fatal(names)
	}
}

func checkFields(t *testing.T, s *params.Schema) {
	t.Helper()
	if s.WriteOnly && (s.Default != nil || len(s.Examples) > 0) {
		t.Fatal(s.Title)
	}
	for _, key := range s.Required {
		if s.Properties[key] == nil {
			t.Fatalf("%s missing required %s", s.Title, key)
		}
	}
	for k, child := range s.Properties {
		if !slices.Contains(s.Order, k) {
			t.Fatalf("%s missing order %s", s.Title, k)
		}
		checkFields(t, child)
	}
}

func TestValidateConfig(t *testing.T) {
	for id, raw := range map[channel.Channel]string{
		channel.Channel_Chengxinfu: `{"cert":{"private_key":"private","public_key":"public"},"extra":{"organiz_no":"1","mer_no":"2","mer_code":"3","term_code":"4"}}`,
		channel.Channel_Citic:      `{"mch_id":"1","cert":{"private_key":"private","public_key":"public","sign_cert_no":"a","citic_cert_no":"b"},"extra":{"merchant_no":"2","terminal_id":"3","app_version":"1"}}`,
	} {
		if err := ValidateConfig(id, raw); err != nil {
			t.Fatal(err)
		}
		for _, invalid := range []string{"{", "{}", strings.Replace(raw, `"private"`, `""`, 1), strings.Replace(raw, `"private"`, `["sensitive-value"]`, 1)} {
			if err := ValidateConfig(id, invalid); err == nil || strings.Contains(err.Error(), "sensitive-value") {
				t.Fatalf("invalid config: %v", err)
			}
		}
	}
}
