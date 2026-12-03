package jsonld

import (
	"encoding/json"
	"fmt"
)

// ContextURL is the stable identifier for the checked-in context document
// (schemas/fleetloom-context.jsonld). Serve that file at this URL when the site is ready.
const ContextURL = "https://fleetloom.theemate.com/schemas/fleetloom-context.jsonld"

// WrapObject adds "@context" to a JSON object payload without renaming fields.
// Non-object roots (arrays/literals) are wrapped as {"@context":…,"@graph": value}.
func WrapObject(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	switch body := decoded.(type) {
	case map[string]any:
		if _, exists := body["@context"]; !exists {
			body["@context"] = ContextURL
		}
		return body, nil
	default:
		return map[string]any{
			"@context": ContextURL,
			"@graph":   body,
		}, nil
	}
}

// EncodeIndent marshals v as JSON-LD-wrapped indented JSON.
func EncodeIndent(v any) ([]byte, error) {
	wrapped, err := WrapObject(v)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(wrapped, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// MustContextURL is a tiny helper for tests/docs.
func MustContextURL() string {
	if ContextURL == "" {
		panic(fmt.Sprintf("empty context url"))
	}
	return ContextURL
}
