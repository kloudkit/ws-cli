package cli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

func JSON(data any, options ...json.Options) string {
	encoded, err := json.Marshal(data, options...)
	if err != nil {
		encoded, _ = json.Marshal(map[string]string{"error": err.Error()})
	}

	return string(encoded) + "\n"
}

var indented = jsontext.WithIndent("  ")
