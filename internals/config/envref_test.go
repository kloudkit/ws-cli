package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
)

func _fixtureReference(t *testing.T) *EnvReference {
	t.Helper()
	data, err := os.ReadFile(envFixture)
	assert.NilError(t, err)
	ref, err := parseEnvReference(data)
	assert.NilError(t, err)
	return ref
}

func TestParseEnvReference(t *testing.T) {
	ref := _fixtureReference(t)
	_default := func(want string) func(t *testing.T, p Property) {
		return func(t *testing.T, p Property) {
			assert.Assert(t, p.Default != nil)
			assert.Equal(t, want, *p.Default)
		}
	}
	cases := []struct {
		name, key string
		check     func(t *testing.T, p Property)
	}{
		{name: "PathNullDefault", key: "WS_SECRETS_MASTER_KEY_FILE", check: func(t *testing.T, p Property) {
			assert.Equal(t, "path", p.Type)
			assert.Assert(t, p.Default == nil)
		}},
		{name: "PathAbsoluteDefault", key: "WS_SERVER_ROOT", check: _default("/workspace")},
		{name: "PathTildeDefault", key: "WS_SECRETS_TOKEN_FILE", check: _default("~/.ws/secrets/token")},
		{name: "IntegerDefaultStringified", key: "WS_METRICS_PORT", check: _default("9100")},
		{name: "BooleanDefaultStringified", key: "WS_AI_MCP_ALLOW_WRITE", check: _default("false")},
		{name: "List", key: "WS_AI_MCP_TOOLS", check: func(t *testing.T, p Property) {
			assert.Equal(t, "list", p.Type)
			assert.Equal(t, " ", p.Delimiter)
		}},
		{name: "SecretTrue", key: "WS_AUTH_PASSWORD", check: func(t *testing.T, p Property) {
			assert.Equal(t, true, p.Secret)
			assert.Equal(t, true, p.FromFile)
		}},
		{name: "SecretDefaultsFalse", key: "WS_SERVER_PORT", check: func(t *testing.T, p Property) {
			assert.Equal(t, false, p.Secret)
			assert.Equal(t, false, p.FromFile)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.check(t, ref.Properties[c.key]) })
	}
}

func TestParseEnvReference_Rejects(t *testing.T) {
	_, err := parseEnvReference([]byte(`{"deprecated": {"WS_A": {"use": "WS_B"}, "WS_B": {"use": "WS_A"}}}`))
	assert.ErrorContains(t, err, "deprecation cycle")

	_, err = parseEnvReference([]byte(`{"envs": {`))
	assert.ErrorContains(t, err, "cannot parse env reference")
}

func TestParseEnvReference_Descriptions(t *testing.T) {
	ref := _fixtureReference(t)
	for key, want := range map[string][2]string{
		"WS_APT_ADDITIONAL_PACKAGES": {"Additional APT packages installed during startup.", "Accepts a **space-delimited** package list.\n"},
		"WS_METRICS_PORT":            {"Port on which the metrics endpoint listens.", "The metrics server exposes a `/` endpoint on this port.\n"},
		"WS_SERVER_ROOT":             {"Root directory for the workspace.", "Accepts a **path** to override the default `/workspace` location.\n"},
		"WS_FEATURES_ADDITIONAL":     {"The features additional setting.", ""},
	} {
		prop := ref.Properties[key]
		assert.DeepEqual(t, want, [2]string{prop.Description, prop.LongDescription})
	}
}

func TestParseEnvReference_Aliases(t *testing.T) {
	ref, err := parseEnvReference([]byte(`{"deprecated": {
		"WS_A": {"use": "WS_B"},
		"WS_B": {"use": "WS_C"},
		"WS_GONE": {"use": "WS_C", "removed": "0.3.0"}
	}}`))
	assert.NilError(t, err)
	assert.DeepEqual(t, []string{"WS_A", "WS_B"}, slices.Sorted(slices.Values(ref.AliasesByPreferred["WS_C"])))
}

func _fixtureWithout(t *testing.T, group string) string {
	t.Helper()
	data, err := os.ReadFile(envFixture)
	assert.NilError(t, err)
	var reference map[string]map[string]any
	assert.NilError(t, json.Unmarshal(data, &reference))
	delete(reference["envs"], group)
	data, err = json.Marshal(reference)
	assert.NilError(t, err)
	path := filepath.Join(t.TempDir(), "env.json")
	assert.NilError(t, os.WriteFile(path, data, 0o644))
	return path
}

func TestLoadEnvReference(t *testing.T) {
	t.Setenv("WS__INTERNAL_ENV_REFERENCE", filepath.Join(t.TempDir(), "missing.json"))
	_, err := LoadEnvReference()
	assert.ErrorContains(t, err, "cannot read")

	_installFixture(t)
	ref, err := LoadEnvReference()
	assert.NilError(t, err)
	_, ok := ref.Properties["WS_AI_MCP_TOOLS"]
	assert.Assert(t, ok)

	t.Setenv("WS__INTERNAL_ENV_REFERENCE", _fixtureWithout(t, "ai"))
	ref, err = LoadEnvReference()
	assert.NilError(t, err)
	_, ok = ref.Properties["WS_AI_MCP_TOOLS"]
	assert.Assert(t, !ok, "load must re-read the re-pointed reference")
}

func TestPropertyValidate(t *testing.T) {
	const (
		plugins = `[a-zA-Z0-9_-]+`
		repos   = `[a-zA-Z0-9 ./:_=~+[\]-]+`
		proxy   = `[a-zA-Z0-9.{}*_-]+`
		domains = `[a-zA-Z0-9.:/_~?#=&%+-]+`
	)
	str := func(pattern, delim string) Property {
		return Property{Type: "string", Pattern: pattern, Delimiter: delim, Group: "x", Name: "y"}
	}
	cases := []struct {
		name  string
		prop  Property
		value string
		ok    bool
	}{
		{"int accept", Property{Type: "integer"}, "8080", true},
		{"int reject", Property{Type: "integer"}, "80x", false},
		{"bool accept", Property{Type: "boolean"}, "true", true},
		{"bool reject", Property{Type: "boolean"}, "maybe", false},
		{"bool reject yes", Property{Type: "boolean"}, "yes", false},
		{"path absolute", Property{Type: "path"}, "/a/b", true},
		{"path relative", Property{Type: "path"}, "rel/path", true},
		{"path newline", Property{Type: "path"}, "/a\nb", false},
		{"path nul", Property{Type: "path"}, "/a\x00b", false},
		{"pattern accept", str("[a-z]+", ""), "abc", true},
		{"pattern reject", str("[a-z]+", ""), "ab1", false},
		{"pattern whole value", str("password|oidc", ""), " oidc", false},
		{"pattern no split", str("password|oidc", ""), "password oidc", false},
		{"empty bypasses gates", Property{Type: "integer", Pattern: "[a-z]+"}, "", true},
		{"string unconstrained", Property{Type: "string"}, "anything$(x)", true},
		{"secret skipped", Property{Type: "integer", Pattern: "[a-z]+", Secret: true}, "s3cr3t-$(rm)", true},
		{"invalid declared pattern", str("[unclosed", ""), "x", false},
		{"list one bad token", str("[a-z]+", " "), "ok bad1", false},
		{"list all good", str("[a-z]+", " "), "ok fine", true},

		{"plugins accept", str(plugins, " "), "git docker kubectl zsh-autosuggestions", true},
		{"plugins command-sub", str(plugins, " "), "git $(touch /tmp/pwn)", false},
		{"plugins backtick", str(plugins, " "), "git `id`", false},
		{"plugins ifs-sub", str(plugins, " "), "x$(touch${IFS}/tmp/pwn)", false},
		{"plugins semicolon", str(plugins, " "), "git;rm", false},
		{"repos accept", str(repos, ";"), "deb http://a.test trixie main; deb https://b.test trixie main", true},
		{"repos command-sub", str(repos, ";"), "deb http://a.test trixie main$(touch /tmp/pwn)", false},
		{"repos backtick", str(repos, ";"), "deb `id`", false},
		{"repos pipe", str(repos, ";"), "deb http://a.test | sh", false},
		{"proxy plain", str(proxy, " "), "ws.dev local.ws.dev", true},
		{"proxy template", str(proxy, " "), "{{port}}-project.ws.dev {{port}}.local.ws.dev", true},
		{"proxy command-sub", str(proxy, " "), "ok.dev evil$(touch /tmp/pwn)", false},
		{"proxy slash", str(proxy, " "), "ok.dev evil/../x", false},
		{"domains accept", str(domains, ","), "https://github.com,https://stackoverflow.com", true},
		{"domains command-sub", str(domains, ","), "https://ok.com,evil$(id)", false},
		{"domains space-injection", str(domains, ","), "https://ok.com rm -rf", false},
		{"domains backtick", str(domains, ","), "https://ok.com,`id`", false},
	}
	for _, c := range cases {
		err := c.prop.Validate(c.value)
		if c.ok {
			assert.NilError(t, err, c.name)
		} else {
			assert.Assert(t, err != nil, c.name)
		}
	}
}

func TestParseBool(t *testing.T) {
	var spellings struct {
		Boolean struct {
			True  []string `json:"true"`
			False []string `json:"false"`
		} `json:"boolean"`
	}
	data, err := os.ReadFile(envFixture)
	assert.NilError(t, err)
	assert.NilError(t, json.Unmarshal(data, &spellings))

	trueSpellings := []string{"1", "true"}
	falseSpellings := []string{"0", "false"}
	assert.DeepEqual(t, spellings.Boolean.True, trueSpellings)
	assert.DeepEqual(t, spellings.Boolean.False, falseSpellings)

	for _, in := range append(trueSpellings, "TRUE", "True", " true", "true ", " 1 ") {
		got, err := ParseBool(in)
		assert.NilError(t, err, in)
		assert.Assert(t, got, in)
	}
	for _, in := range append(falseSpellings, "FALSE", "False", " false", "0\n") {
		got, err := ParseBool(in)
		assert.NilError(t, err, in)
		assert.Assert(t, !got, in)
	}
	for _, in := range []string{"", "  ", "2", "truthy", "ture", "y", "n", "yes", "YES", "no", "on", "On", "off", "*", "tru e"} {
		_, err := ParseBool(in)
		assert.ErrorContains(t, err, "not a boolean", in)
		assert.ErrorContains(t, err, "accepted: 1/true or 0/false", in)
	}
}

func TestParseInt(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "-1": -1, "42": 42, "007": 7, "9223372036854775807": 9223372036854775807} {
		got, err := ParseInt(in)
		assert.NilError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "abc", "1.0", "  42", "42 ", "9223372036854775808", "0x10"} {
		_, err := ParseInt(in)
		assert.ErrorContains(t, err, "not an integer", in)
	}
}

func TestParseList(t *testing.T) {
	cases := []struct {
		in, delim string
		want      []string
	}{
		{"a,b,c", ",", []string{"a", "b", "c"}},
		{"a b c", "", []string{"a", "b", "c"}},
		{"a\n  b\tc\n", " ", []string{"a", "b", "c"}},
		{"deb a; deb b", ";", []string{"deb a", "deb b"}},
		{"a b, c d", ",", []string{"a b", "c d"}},
		{"a,b,", ",", []string{"a", "b"}},
		{"a,,b", ",", []string{"a", "b"}},
		{"  a  ,  b  ", ",", []string{"a", "b"}},
		{"α,β", ",", []string{"α", "β"}},
		{"", ",", nil},
	}
	for _, c := range cases {
		assert.DeepEqual(t, c.want, ParseList(c.in, c.delim))
	}
}
