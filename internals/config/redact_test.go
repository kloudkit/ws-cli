package config

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestMaskCredentials(t *testing.T) {
	for value, want := range map[string]string{
		"https://u:tok@h/r":                    "https://***@h/r",
		"https://token@h/r":                    "https://***@h/r",
		"https://u:p@ss@h/r":                   "https://***@h/r",
		"https://u:pa/ss@h/r":                  "https://***@h/r",
		"https://h/r":                          "https://h/r",
		"https://h:8080/pkg@v1":                "https://h:8080/pkg@v1",
		"https://a:b@h,https://c:d@i":          "https://***@h,https://***@i",
		"deb https://a:b@h x; deb http://c@i/": "deb https://***@h x; deb http://***@i/",
		"git@github.com:o/r":                   "git@github.com:o/r",
		"":                                     "",
	} {
		assert.Equal(t, MaskCredentials(value), want, value)
	}
}

func TestDisplayRedactsSecretsAndTheirAliases(t *testing.T) {
	_installFixture(t)

	reference, err := LoadEnvReference()
	assert.NilError(t, err)

	for key, want := range map[string]string{
		"WS_AUTH_PASSWORD":        Redacted,
		"WS_AUTH_PASSWORD_FILE":   Redacted,
		"WS_AUTH_PASSWORD_HASHED": Redacted,
		"WS_PORT":                 "x",
		"WS_SERVER_PORT":          "x",
		"WS_MADE_UP":              "(undeclared)",
	} {
		assert.Equal(t, reference.Display(key, "x"), want, key)
	}
}
