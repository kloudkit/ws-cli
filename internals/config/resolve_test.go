package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

var envFixture = filepath.Join("..", "testutil", "testdata", "env.json")

func _installFixture(t *testing.T) {
	t.Helper()
	t.Setenv("WS__INTERNAL_ENV_REFERENCE", envFixture)
}

func _captureWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	original := SetDeprecationWriter(buf)
	t.Cleanup(func() { SetDeprecationWriter(original) })
	ResetWarnedAliases()
	return buf
}

func _writeAt(t *testing.T, path, contents string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NilError(t, os.WriteFile(path, []byte(contents), 0o600))
}

type _env map[string]string

type resolveCase struct {
	name    string
	missing bool
	env     _env
	files   _env
	key     string
	want    string
	source  ResolveSource
	err     string
	warn    string
}

func _dotted(variable string) string {
	return strings.Replace(strings.ToLower(strings.TrimPrefix(variable, "WS_")), "_", ".", 1)
}

func _runResolve(t *testing.T, c resolveCase, fn func(key string) (string, ResolveSource, error)) {
	t.Helper()
	_installFixture(t)
	if c.missing {
		t.Setenv("WS__INTERNAL_ENV_REFERENCE", filepath.Join(t.TempDir(), "missing.json"))
	}
	tmp, root := t.TempDir(), t.TempDir()
	t.Setenv("WS__INTERNAL_SECRETS_ROOT", root)
	t.Setenv("HOME", "/home/kloud")
	warnings := _captureWarnings(t)
	expand := strings.NewReplacer("{tmp}", tmp, "{root}", root).Replace
	for path, contents := range c.files {
		_writeAt(t, expand(path), contents)
	}
	for key, value := range c.env {
		t.Setenv(key, expand(value))
	}

	value, source, err := fn(_dotted(c.key))
	if c.err != "" {
		assert.ErrorContains(t, err, c.err)
		return
	}
	assert.NilError(t, err)
	assert.Equal(t, c.want, value)
	assert.Equal(t, c.source, source)
	assert.Equal(t, c.warn, warnings.String())
}

func TestSettingsResolve(t *testing.T) {
	cases := []resolveCase{
		{name: "EnvWinsOverDefault", env: _env{"WS_SERVER_ROOT": "/custom"}, key: "WS_SERVER_ROOT", want: "/custom", source: SourceEnv},
		{name: "UnsetReturnsDefault", key: "WS_SERVER_ROOT", want: "/workspace", source: SourceDefault},
		{name: "EmptyEnvReturnsDefault", env: _env{"WS_SERVER_ROOT": ""}, key: "WS_SERVER_ROOT", want: "/workspace", source: SourceDefault},
		{name: "NullDefaultReturnsEmpty", env: _env{"WS_FEATURES_ADDITIONAL": ""}, key: "WS_FEATURES_ADDITIONAL", source: SourceDefault},
		{name: "UnknownKeyReturnsEmpty", env: _env{"WS_NOT_DECLARED": ""}, key: "WS_NOT_DECLARED", source: SourceDefault},
		{name: "DeprecatedAliasWarns", env: _env{"WS_PORT": "8888"}, key: "WS_SERVER_PORT", want: "8888", source: SourceDeprecatedAlias, warn: "Deprecated: [WS_PORT] use [WS_SERVER_PORT] instead\n"},
		{name: "BothSetPrefersPreferred", env: _env{"WS_SERVER_PORT": "9999", "WS_PORT": "8888"}, key: "WS_SERVER_PORT", want: "9999", source: SourceEnv},
		{name: "RejectsBadInt", env: _env{"WS_METRICS_PORT": "80x"}, key: "WS_METRICS_PORT", err: "WS_METRICS_PORT"},
		{name: "AcceptsValidInt", env: _env{"WS_METRICS_PORT": "9090"}, key: "WS_METRICS_PORT", want: "9090", source: SourceEnv},
		{name: "IntDefaultPasses", key: "WS_METRICS_PORT", want: "9100", source: SourceDefault},

		{name: "PathTildeDefault", key: "WS_SECRETS_TOKEN_FILE", want: "/home/kloud/.ws/secrets/token", source: SourceDefault},
		{name: "PathBareTilde", key: "WS_FEATURES_DIR", want: "/home/kloud", source: SourceDefault},
		{name: "PathAbsoluteUnchanged", key: "WS_SERVER_ROOT", want: "/workspace", source: SourceDefault},
		{name: "PathMidStringNotExpanded", key: "WS_PATHS_MIDSTRING", want: "/foo/~/bar", source: SourceDefault},
		{name: "PathNoVarInterpolation", env: _env{"WS_PATHS_DOLLARHOME": "$HOME/.ws"}, key: "WS_PATHS_DOLLARHOME", want: "$HOME/.ws", source: SourceEnv},
		{name: "PathOtherUserTildeUnchanged", env: _env{"WS_PATHS_OTHERUSER": "~root/x"}, key: "WS_PATHS_OTHERUSER", want: "~root/x", source: SourceEnv},
		{name: "PathHomeFallback", env: _env{"HOME": ""}, key: "WS_SECRETS_TOKEN_FILE", want: "/home/kloud/.ws/secrets/token", source: SourceDefault},
		{name: "PathEnvTildeExpands", env: _env{"WS_SECRETS_TOKEN_FILE": "~/custom/token"}, key: "WS_SECRETS_TOKEN_FILE", want: "/home/kloud/custom/token", source: SourceEnv},
		{name: "PathEnvAbsolutePassesThrough", env: _env{"WS_SECRETS_TOKEN_FILE": "/custom/path/secrets.yaml"}, key: "WS_SECRETS_TOKEN_FILE", want: "/custom/path/secrets.yaml", source: SourceEnv},
		{name: "PathEmptyDefaultStaysEmpty", key: "WS_SECRETS_MASTER_KEY_FILE", source: SourceDefault},
		{name: "PathExpandsAfterAlias", env: _env{"WS_TOKEN_FILE": "~/legacy/token"}, key: "WS_SECRETS_TOKEN_FILE", want: "/home/kloud/legacy/token", source: SourceDeprecatedAlias, warn: "Deprecated: [WS_TOKEN_FILE] use [WS_SECRETS_TOKEN_FILE] instead\n"},

		{name: "FilePrefixTrimsOneNewline", files: _env{"{tmp}/pw": "payload\n"}, env: _env{"WS_AUTH_PASSWORD": "file:{tmp}/pw"}, key: "WS_AUTH_PASSWORD", want: "payload", source: SourceEnvFile},
		{name: "FilePrefixKeepsInnerNewline", files: _env{"{tmp}/pw": "secret\n\n"}, env: _env{"WS_AUTH_PASSWORD": "file:{tmp}/pw"}, key: "WS_AUTH_PASSWORD", want: "secret\n", source: SourceEnvFile},
		{name: "FilePrefixMultiline", files: _env{"{tmp}/pw": "multi\nline\nvalue\n"}, env: _env{"WS_AUTH_PASSWORD": "file:{tmp}/pw"}, key: "WS_AUTH_PASSWORD", want: "multi\nline\nvalue", source: SourceEnvFile},
		{name: "FilePrefixMissingFile", env: _env{"WS_AUTH_PASSWORD": "file:/no/such/path"}, key: "WS_AUTH_PASSWORD", err: "/no/such/path"},
		{name: "FilePrefixOnNonSecret", env: _env{"WS_SERVER_ROOT": "file:/tmp/x"}, key: "WS_SERVER_ROOT", err: "file: is not accepted on this key [WS_SERVER_ROOT]"},
		{name: "FilePrefixOnFromFile", files: _env{"{tmp}/merge.json": "{}\n"}, env: _env{"WS_EDITOR_SETTINGS_MERGE": "file:{tmp}/merge.json"}, key: "WS_EDITOR_SETTINGS_MERGE", want: "{}", source: SourceEnvFile},
		{name: "FilePrefixEmptyPath", env: _env{"WS_AUTH_PASSWORD": "file:"}, key: "WS_AUTH_PASSWORD", err: "file: prefix requires a path"},
		{name: "FilePrefixTildeForPath", files: _env{"{tmp}/secrets/server.crt": "PEM-BODY\n"}, env: _env{"HOME": "{tmp}", "WS_SERVER_SSL_CERT": "file:~/secrets/server.crt"}, key: "WS_SERVER_SSL_CERT", want: "PEM-BODY", source: SourceEnvFile},
		{name: "ConventionMountExists", files: _env{"{root}/auth/password": "fromconv\n"}, key: "WS_AUTH_PASSWORD", want: "fromconv", source: SourceSecretFileDefault},
		{name: "ConventionMountMissing", key: "WS_AUTH_PASSWORD", source: SourceDefault},
		{name: "ConventionIgnoredForNonSecret", files: _env{"{root}/server/root": "/from/convention\n"}, key: "WS_SERVER_ROOT", want: "/workspace", source: SourceDefault},
		{name: "NoLegacyMasterKeyFallback", key: "WS_SECRETS_MASTER_KEY", source: SourceDefault},
		{name: "TombstoneHasNoEffect", env: _env{"WS_AUTH_PASSWORD_FILE": "/tmp/pw"}, key: "WS_AUTH_PASSWORD", source: SourceDefault},
		{name: "MissingReferencePassesEnvThrough", missing: true, env: _env{"WS_AUTH_PASSWORD": "file:/tmp/x"}, key: "WS_AUTH_PASSWORD", want: "file:/tmp/x", source: SourceEnv},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_runResolve(t, c, func(key string) (string, ResolveSource, error) { return Load().Resolve(key) })
		})
	}
}

func TestSettingsList(t *testing.T) {
	cases := []struct {
		resolveCase
		delim string
		items []string
	}{
		{resolveCase{name: "ReferenceDelimiter", env: _env{"WS_APT_ADDITIONAL_REPOS": "deb a; deb b"}, key: "WS_APT_ADDITIONAL_REPOS"}, "", []string{"deb a", "deb b"}},
		{resolveCase{name: "OverrideWinsOverReferenceDelimiter", env: _env{"WS_APT_ADDITIONAL_REPOS": "deb a, deb b"}, key: "WS_APT_ADDITIONAL_REPOS"}, ",", []string{"deb a", "deb b"}},
		{resolveCase{name: "AcceptsGoodTokens", env: _env{"WS_ZSH_PLUGINS": "git docker"}, key: "WS_ZSH_PLUGINS"}, "", []string{"git", "docker"}},
		{resolveCase{name: "RejectsBadToken", env: _env{"WS_ZSH_PLUGINS": "git $(touch)"}, key: "WS_ZSH_PLUGINS", err: "WS_ZSH_PLUGINS"}, "", nil},
		{resolveCase{name: "SecretFilePrefix", files: _env{"{tmp}/list": "a,b,c\n"}, env: _env{"WS_FEATURES_LIST": "file:{tmp}/list"}, key: "WS_FEATURES_LIST"}, "", []string{"a", "b", "c"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_runResolve(t, c.resolveCase, func(key string) (string, ResolveSource, error) {
				items, err := Load().List(key, c.delim)
				if err == nil {
					assert.DeepEqual(t, c.items, items)
				}
				return "", 0, err
			})
		})
	}
}

func TestSettingsWarnOncePerAlias(t *testing.T) {
	_installFixture(t)
	buf := _captureWarnings(t)
	t.Setenv("WS_PORT", "8888")
	for range 3 {
		v, err := Load().String("server.port")
		assert.NilError(t, err)
		assert.Equal(t, "8888", v)
	}
	assert.Equal(t, 1, bytes.Count(buf.Bytes(), []byte("Deprecated:")))
}

func TestSettingsIntFallsBackToTheDefault(t *testing.T) {
	_installFixture(t)
	got, err := Load().Int("metrics.port")
	assert.NilError(t, err)
	assert.Equal(t, 9100, got)
}

func TestSettingsProperty(t *testing.T) {
	_installFixture(t)
	for key, want := range map[string]bool{"server.root": true, "not.declared": false, "server": false, "server.root.x": false} {
		prop, ok, err := Load().Property(key)
		assert.NilError(t, err)
		assert.Equal(t, want, ok, key)
		if want {
			assert.Equal(t, "path", prop.Type)
		}
	}
}

func TestResolveSourceLabel(t *testing.T) {
	assert.DeepEqual(t,
		[]string{"process", "alias", "declared", "file", "mount", ""},
		[]string{SourceEnv.Label(), SourceDeprecatedAlias.Label(), SourceDefault.Label(), SourceEnvFile.Label(), SourceSecretFileDefault.Label(), ResolveSource(99).Label()},
	)
}

func TestSecretConventionPath(t *testing.T) {
	_installFixture(t)
	t.Setenv("WS__INTERNAL_SECRETS_ROOT", defaultSecretConventionRoot)
	ref, err := LoadEnvReference()
	assert.NilError(t, err)
	for _, key := range []string{"WS_AUTH_PASSWORD", "WS_AUTH_GITHUB_TOKEN", "WS_SECRETS_MASTER_KEY", "WS_SERVER_SSL_CERT", "WS_SERVER_SSL_KEY"} {
		prop := ref.Properties[key]
		want := "/run/secrets/workspace/" + strings.ToLower(strings.Replace(strings.TrimPrefix(key, "WS_"), "_", "/", 1))
		assert.Equal(t, want, SecretConventionPath(prop.Group, prop.Name), key)
	}
}

func TestCheck(t *testing.T) {
	cases := []struct {
		name, alias, setPref, setAlias string
		want                           CheckState
	}{
		{"PreferredOnly", "WS_OLD", "v", "", CheckPreferredSet},
		{"DeprecatedOnly", "WS_OLD", "", "v", CheckDeprecatedOnly},
		{"BothSet", "WS_OLD", "a", "b", CheckBothSet},
		{"Unset", "WS_OLD", "", "", CheckUnset},
		{"PreferredOnlyNoDeprecated", "", "v", "", CheckPreferredSet},
		{"UnsetNoDeprecated", "", "", "", CheckUnset},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("WS_NEW", c.setPref)
			t.Setenv("WS_OLD", c.setAlias)
			assert.Equal(t, c.want, Check("WS_NEW", c.alias))
		})
	}
}

func TestWarningLines(t *testing.T) {
	assert.Equal(t, "Deprecated: [WS_OLD] use [WS_NEW] instead", DeprecationLine("WS_OLD", "WS_NEW"))
	assert.Equal(t, "Both [WS_OLD] (deprecated) and [WS_NEW] are set. Aborting", BothSetLine("WS_OLD", "WS_NEW"))
}
