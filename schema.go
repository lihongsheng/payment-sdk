package payment_sdk

import (
	"fmt"
	"sync"

	"github.com/lihongsheng/payment-sdk/enum/channel"
	form "github.com/lihongsheng/payment-sdk/schema-form"
)

var validators sync.Map

func validator(id channel.Channel) (*form.Validator, error) {
	if cached, ok := validators.Load(id); ok {
		return cached.(*form.Validator), nil
	}
	driver, err := GetPaymentDriver(id)
	if err != nil {
		return nil, err
	}
	compiled, err := form.Compile(driver.GetConfigOptions().Schema)
	if err != nil {
		return nil, err
	}
	validators.Store(id, compiled)
	return compiled, nil
}

// ValidateConfig checks the JSON structure without opening a client or sending requests.
func ValidateConfig(id channel.Channel, raw string) error {
	v, err := validator(id)
	if err != nil {
		return err
	}
	if err = v.ValidateJSON([]byte(raw)); err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	return nil
}
