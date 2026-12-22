package schemaform

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

type Validator struct{ schema *jsonschema.Schema }

// Compile prepares a reusable validator for a trusted form definition.
func Compile(s *Schema) (*Validator, error) {
	if s == nil {
		return nil, fmt.Errorf("missing schema")
	}
	id := s.ID
	if id == "" {
		id = "urn:schema-form:anonymous"
	}
	raw, err := json.Marshal(s.Document(id))
	if err != nil {
		return nil, err
	}
	var doc any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err = c.AddResource(id, doc); err != nil {
		return nil, err
	}
	compiled, err := c.Compile(id)
	if err != nil {
		return nil, err
	}
	return &Validator{compiled}, nil
}

// ValidateJSON reports field paths and rules without including submitted values.
func (v *Validator) ValidateJSON(raw []byte) error {
	var data any
	if json.Unmarshal(raw, &data) != nil {
		return fmt.Errorf("配置不是有效 JSON")
	}
	err := v.schema.Validate(data)
	if err == nil {
		return nil
	}
	if e, ok := err.(*jsonschema.ValidationError); ok {
		for len(e.Causes) > 0 {
			e = e.Causes[0]
		}
		if required, ok := e.ErrorKind.(*kind.Required); ok {
			return fmt.Errorf("%s 缺少必填项 %s", strings.Join(e.InstanceLocation, "."), strings.Join(required.Missing, ", "))
		}
		return fmt.Errorf("%s 配置格式不正确 (%s)", strings.Join(e.InstanceLocation, "."), strings.Join(e.ErrorKind.KeywordPath(), "."))
	}
	return fmt.Errorf("配置校验失败")
}
