package schemaform

import "slices"

func Object(title string) *Schema {
	return &Schema{Type: SchemaObject, Title: title, Properties: map[string]*Schema{}}
}
func String(title string) *Schema {
	return &Schema{Type: SchemaString, Title: title, UI: &UISchema{InputType: InputText}}
}
func Array(title string, item *Schema) *Schema {
	return &Schema{Type: SchemaArray, Title: title, Items: item}
}
func (s *Schema) Describe(text string) *Schema  { s.Description = text; return s }
func (s *Schema) Control(ui UISchema) *Schema   { s.UI = &ui; return s }
func (s *Schema) WithDefault(value any) *Schema { s.Default = value; return s }

// Field adds or replaces a property, preserving its original position.
func (s *Schema) Field(key string, child *Schema, required bool) *Schema {
	if s.Type != SchemaObject || key == "" || child == nil {
		panic("schemaform: invalid object field")
	}
	if s.Properties == nil {
		s.Properties = map[string]*Schema{}
	}
	if !slices.Contains(s.Order, key) {
		s.Order = append(s.Order, key)
	}
	s.Properties[key] = child
	if required && !slices.Contains(s.Required, key) {
		s.Required = append(s.Required, key)
	}
	if !required {
		s.Required = slices.DeleteFunc(s.Required, func(k string) bool { return k == key })
	}
	return s
}
