package params

import "strings"

func Document(schema *Schema, channel string) *Schema {
	return schema.Document("urn:payment-sdk:config:" + strings.ToLower(channel) + ":v1")
}
