package config

import (
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestHoldsRejectsAMalformedTerm(t *testing.T) {
	for _, term := range []string{"", "features", "features.", ".stores", "Features.stores", "features.stores.x", "!", "!!features.stores", "features stores", " features.stores", "WS_FEATURES_STORES"} {
		_, err := Holds([]string{term})
		assert.ErrorContains(t, err, "malformed term", "%q", term)
	}
}

func TestHolds(t *testing.T) {
	cases := map[string]struct {
		env   map[string]string
		terms []string
		want  bool
	}{
		"StringUnset":             {nil, []string{"features.stores"}, false},
		"StringUnsetNegated":      {nil, []string{"!features.stores"}, true},
		"StringSet":               {map[string]string{"WS_FEATURES_STORES": "oci://store/kloudkit"}, []string{"features.stores"}, true},
		"StringSetNegated":        {map[string]string{"WS_FEATURES_STORES": "oci://store/kloudkit"}, []string{"!features.stores"}, false},
		"BooleanDefaultFalse":     {nil, []string{"features.offline"}, false},
		"BooleanDefaultNegated":   {nil, []string{"!features.offline"}, true},
		"BooleanTrue":             {map[string]string{"WS_FEATURES_OFFLINE": "TRUE"}, []string{"features.offline"}, true},
		"BooleanFalseIsNotEmpty":  {map[string]string{"WS_FEATURES_OFFLINE": "false"}, []string{"features.offline"}, false},
		"BooleanUnparsable":       {map[string]string{"WS_FEATURES_OFFLINE": "maybe"}, []string{"features.offline"}, false},
		"BooleanUnparsableNegate": {map[string]string{"WS_FEATURES_OFFLINE": "maybe"}, []string{"!features.offline"}, false},
		"Undeclared":              {map[string]string{"WS_FEATURES_GHOST": "1"}, []string{"features.ghost"}, false},
		"UndeclaredNegated":       {nil, []string{"!features.ghost"}, false},
		"SecretSet":               {map[string]string{"WS_FEATURES_TOKEN": "hunter2"}, []string{"features.token"}, true},
		"AllMustHold":             {map[string]string{"WS_FEATURES_STORES": "oci://store/kloudkit"}, []string{"features.stores", "features.offline"}, false},
		"AllHold":                 {map[string]string{"WS_FEATURES_STORES": "oci://store/kloudkit"}, []string{"features.stores", "!features.offline"}, true},
		"NoConditions":            {nil, nil, true},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_installFixture(t)

			for _, key := range []string{"WS_FEATURES_STORES", "WS_FEATURES_OFFLINE", "WS_FEATURES_TOKEN"} {
				t.Setenv(key, "")
			}

			for key, value := range tc.env {
				t.Setenv(key, value)
			}

			holds, err := Holds(tc.terms)
			assert.NilError(t, err)
			assert.Equal(t, holds, tc.want)
		})
	}

	t.Run("UnreadableReference", func(t *testing.T) {
		t.Setenv("WS__INTERNAL_ENV_REFERENCE", filepath.Join(t.TempDir(), "missing.json"))

		_, err := Holds([]string{"features.stores"})
		assert.ErrorContains(t, err, "cannot read")
	})
}
