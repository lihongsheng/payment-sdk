package schemaform

import (
	"maps"
	"slices"
)

// Document returns an independent JSON Schema document for the caller to customize.
func (s *Schema) Document(id string) *Schema {
	doc := *s
	doc.Dialect = "https://json-schema.org/draft/2020-12/schema"
	doc.ID = id
	doc.prepare(false)
	return &doc
}

func (s *Schema) prepare(required bool) {
	if s.UI != nil {
		ui := *s.UI
		s.UI = &ui
	}
	s.Required = slices.Clone(s.Required)
	s.Order = slices.Clone(s.Order)
	s.Examples = slices.Clone(s.Examples)
	s.OneOf = slices.Clone(s.OneOf)
	s.Enum = slices.Clone(s.Enum)
	if s.Format == "url" {
		s.Format = "uri"
	}
	if required && s.Type == SchemaString && s.MinLength == 0 {
		s.MinLength = 1
	}
	if ui := s.UI; ui != nil && (ui.InputType == InputPassword || ui.ValidateType == ValidateRsaPrivate) {
		s.WriteOnly = true
	}
	if s.WriteOnly {
		s.Default = nil
		s.Examples = nil
	}
	s.Properties = maps.Clone(s.Properties)
	for k, original := range s.Properties {
		child := *original
		s.Properties[k] = &child
		child.prepare(slices.Contains(s.Required, k))
	}
	if s.Items != nil {
		item := *s.Items
		item.prepare(false)
		s.Items = &item
	}
}
