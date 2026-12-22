package jsapi

import params "github.com/lihongsheng/payment-sdk/schema-form"

func Text(title, help string) *params.Schema {
	return params.String(title).Describe(help)
}
func Secret(title, help string) *params.Schema {
	s := Text(title, help)
	s.UI.InputType = params.InputPassword
	s.WriteOnly = true
	return s
}
func PEM(title, help string, private bool) *params.Schema {
	s := Text(title, help)
	s.UI.InputType = params.InputTextarea
	s.UI.Rows = 5
	s.WriteOnly = private
	return s
}
func Gateway(host string) *params.Schema {
	s := Text("网关地址", "默认连接生产环境，联调时请改为测试网关")
	s.Format = "uri"
	s.Pattern = "^https?://[^\\s/]+"
	s.Default = host
	return s
}
func Default(title, value string) *params.Schema {
	s := Text(title, "")
	s.Default = value
	return s
}
