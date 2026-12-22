package schemaform

import (
	"strings"
	"testing"
)

func TestDocument(t *testing.T) {
	secret := String("Token").Control(UISchema{InputType: InputPassword}).WithDefault("hidden")
	s := Object("Form").Field("items", Array("Items", Object("Entry").Field("token", secret, true)), true)
	doc := s.Document("urn:example:settings")
	field := doc.Properties["items"].Items.Properties["token"]
	if !field.WriteOnly || field.Default != nil || field.MinLength != 1 || secret.Default == nil || secret.WriteOnly {
		t.Fatal("bad document isolation")
	}
	v, err := Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.ValidateJSON([]byte(`{"items":[{"token":"valid"}]}`)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"items":[{}]}`, `{"items":[{"token":""}]}`, `{"items":[{"token":["private"]}]}`} {
		if err = v.ValidateJSON([]byte(bad)); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
}
