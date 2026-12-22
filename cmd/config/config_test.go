package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/cmd/clitest"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

const (
	deprecatedLine = "Deprecated: [WS_PORT] use [WS_SERVER_PORT] instead\n"
	bothSetLine    = "Both [WS_PORT] (deprecated) and [WS_SERVER_PORT] are set. Aborting\n"
	charsetPackage = `[a-zA-Z0-9][a-zA-Z0-9._+-]*`
	charsetDomain  = `[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?`
	charsetIdent   = `[a-zA-Z0-9_-]+`
)

func installEnvFixture(t *testing.T) {
	t.Helper()
	testutil.UseEnvFixture(t)
}

func runConfig(t *testing.T, args ...string) (stdout, stderr string, exit int) {
	t.Helper()
	config.ResetWarnedAliases()
	t.Cleanup(func() { config.SetDeprecationWriter(os.Stderr) })

	stdout, stderr, err := clitest.Split(Group, "", args...)
	if exit = cli.ExitCode(err); err != nil && !errors.As(err, new(cli.ExitError)) {
		stderr += err.Error()
	}

	return stdout, stderr, exit
}

func skip(key string) string {
	return "Skipped: env [" + key + "] not set"
}

func ptr(s string) *string { return &s }

type testCase struct {
	name     string
	env      []string
	setup    func(t *testing.T) []string
	args     []string
	exit     int
	failed   bool
	out      *string
	stderr   *string
	has      []string
	lacks    []string
	errHas   []string
	errLacks []string
}

func (c testCase) run(t *testing.T) {
	installEnvFixture(t)

	env := c.env
	if c.setup != nil {
		env = append(env, c.setup(t)...)
	}

	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		t.Setenv(key, value)
	}

	stdout, stderr, exit := runConfig(t, c.args...)

	if c.failed {
		assert.Assert(t, exit != 0, "want failure, stderr=%q", stderr)
	} else {
		assert.Equal(t, exit, c.exit, "stderr=%q", stderr)
	}

	if c.out != nil {
		assert.Equal(t, strings.TrimSpace(stdout), *c.out)
	}

	if c.stderr != nil {
		assert.Equal(t, stderr, *c.stderr)
	}

	for _, want := range c.has {
		assert.Assert(t, strings.Contains(stdout, want), "want %q in %q", want, stdout)
	}

	for _, want := range c.lacks {
		assert.Assert(t, !strings.Contains(stdout, want), "want no %q in %q", want, stdout)
	}

	for _, want := range c.errHas {
		assert.Assert(t, strings.Contains(stderr, want), "want %q in stderr %q", want, stderr)
	}

	for _, want := range c.errLacks {
		assert.Assert(t, !strings.Contains(stderr, want), "want no %q in stderr %q", want, stderr)
	}
}

func passwordFile(t *testing.T) []string {
	file := filepath.Join(t.TempDir(), "pw")
	assert.NilError(t, os.WriteFile(file, []byte("super-secret\n"), 0o600))

	return []string{"WS_AUTH_PASSWORD=file:" + file}
}

func conventionSecret(t *testing.T) []string {
	root := t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(root, "auth"), 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(root, "auth", "password"), []byte("conv-secret\n"), 0o600))

	return []string{"WS__INTERNAL_SECRETS_ROOT=" + root, "WS_AUTH_PASSWORD="}
}

func TestConfig(t *testing.T) {
	const feats = "features.additional"

	cases := []testCase{
		{name: "ValueDefault", env: []string{"WS_SERVER_ROOT="}, args: []string{"get", "server.root"}, out: ptr("/workspace")},
		{name: "ValueEnv", env: []string{"WS_SERVER_ROOT=/custom"}, args: []string{"get", "server.root"}, out: ptr("/custom")},
		{name: "ValueMultiSegment", env: []string{"WS_AUTH_GITHUB_TOKEN_FILE=/run/secrets/gh"}, args: []string{"get", "auth.github_token_file"}, out: ptr("/run/secrets/gh")},
		{name: "ValueEmptyNoSkip", env: []string{"WS_FEATURES_ADDITIONAL="}, args: []string{"get", feats}, out: ptr(""), stderr: ptr("")},
		{name: "ValuePathExpanded", env: []string{"HOME=/home/kloud", "WS_SECRETS_TOKEN_FILE="}, args: []string{"get", "secrets.token_file"}, out: ptr("/home/kloud/.ws/secrets/token")},
		{name: "ValueSecretFile", setup: passwordFile, args: []string{"get", "auth.password"}, out: ptr("super-secret")},
		{name: "ValueNonSecretFilePrefix", env: []string{"WS_SERVER_ROOT=file:/tmp/x"}, args: []string{"get", "server.root"}, failed: true, errHas: []string{"file: is not accepted on this key [WS_SERVER_ROOT]"}},

		{name: "AsBoolTrue", env: []string{"WS_SERVER_ROOT=true"}, args: []string{"get", "server.root", "--as", "bool"}},
		{name: "AsBoolFalse", env: []string{"WS_SERVER_ROOT=false"}, args: []string{"get", "server.root", "--as", "bool"}, exit: 1},
		{name: "AsBoolInvalidDeclared", env: []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE=yes"}, args: []string{"get", "editor.file_downloads_disable", "--as", "bool"}, exit: 2, out: ptr(""), errHas: []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE", "not a boolean"}},
		{name: "AsBoolPaddedNoSkip", env: []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE= TRUE "}, args: []string{"get", "editor.file_downloads_disable", "--as", "bool"}, stderr: ptr("")},
		{name: "AsBoolBlankIsDefault", env: []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE=   "}, args: []string{"get", "editor.file_downloads_disable", "--as", "bool"}, exit: 1, stderr: ptr("")},
		{name: "AsBoolUnreadableReference", env: []string{"WS__INTERNAL_ENV_REFERENCE=/nonexistent/env.json", "WS_AUTH_SUDO_DISABLE=0"}, args: []string{"get", "auth.sudo_disable", "--as", "bool"}, exit: 2, errHas: []string{"cannot read"}},
		{name: "AsBoolUnsetNoSkip", env: []string{"WS_FEATURES_ADDITIONAL="}, args: []string{"get", feats, "--as", "bool"}, failed: true},
		{name: "AsInt", env: []string{"WS_METRICS_PORT="}, args: []string{"get", "metrics.port", "--as", "int"}, out: ptr("9100")},
		{name: "AsList", env: []string{"WS_FEATURES_ADDITIONAL=tshark gh helm-extras"}, args: []string{"get", feats, "--as", "list"}, out: ptr("tshark\ngh\nhelm-extras")},
		{name: "AsListVerbatim", env: []string{"WS_FEATURES_ADDITIONAL=a;b c"}, args: []string{"get", feats, "--as", "list"}, out: ptr("a;b\nc")},
		{name: "AsUnknown", env: []string{"WS_SERVER_ROOT=anything"}, args: []string{"get", "server.root", "--as", "garbage"}, failed: true},
		{name: "AsValueMutex", args: []string{"get", "server.root", "--if-set", "--as", "int"}, failed: true, errHas: []string{"none of the others can be"}},

		{name: "UnknownCheckNotConflated", env: []string{"WS_SERVER_BOGUS="}, args: []string{"check", "server.bogus"}, exit: 1, errLacks: []string{"Unknown env var"}},
		{name: "InternalKeyRejected", args: []string{"show", "WS__INTERNAL_ENV_REFERENCE"}, exit: 2, errHas: []string{"Use dotted key", "WS__INTERNAL_ENV_REFERENCE"}},
		{name: "WSKeyRejectedValue", env: []string{"WS_SERVER_PORT=9000"}, args: []string{"get", "WS_SERVER_PORT"}, exit: 2, out: ptr(""), stderr: ptr("Use dotted key [server.port] instead of [WS_SERVER_PORT]\n")},
		{name: "WSKeyRejectedPretty", args: []string{"show", "WS_SERVER_PORT"}, exit: 2, stderr: ptr("Use dotted key [server.port] instead of [WS_SERVER_PORT]\n")},

		{name: "PrettyLongDescription", env: []string{"WS_SERVER_ROOT="}, args: []string{"show", "server.root"}, has: []string{"WS_SERVER_ROOT", "Root directory for the workspace.", "/workspace", "override the default", "declared"}},
		{name: "PrettyNoLongDescription", env: []string{"WS_METRICS_PORT="}, args: []string{"show", "metrics.port"}, has: []string{"WS_METRICS_PORT", "Port on which the metrics endpoint listens.", "9100"}},
		{name: "PrettySourceEnv", env: []string{"WS_SERVER_ROOT=/from-env"}, args: []string{"show", "server.root"}, has: []string{"process", "/from-env"}},
		{name: "PrettyDeprecatedAlias", env: []string{"WS_SERVER_PORT=", "WS_PORT=9000"}, args: []string{"show", "server.port"}, has: []string{"alias"}, errHas: []string{deprecatedLine}},
		{name: "PrettyPathExpanded", env: []string{"HOME=/home/kloud", "WS_SECRETS_TOKEN_FILE="}, args: []string{"show", "secrets.token_file"}, has: []string{"/home/kloud/.ws/secrets/token", "declared"}},
		{name: "PrettyNullDefault", env: []string{"HOME=/home/kloud", "WS_AUTH_GITHUB_TOKEN_FILE="}, args: []string{"show", "auth.github_token_file"}, has: []string{"declared", "(unset)"}},
		{name: "PrettySecretFile", setup: passwordFile, args: []string{"show", "auth.password"}, has: []string{"file", "<redacted>"}, lacks: []string{"super-secret"}},
		{name: "PrettySecretConvention", setup: conventionSecret, args: []string{"show", "auth.password"}, has: []string{"mount", "<redacted>"}, lacks: []string{"conv-secret"}},

		{name: "CheckPreferred", env: []string{"WS_SERVER_PORT=9000", "WS_PORT="}, args: []string{"check", "server.port", "--deprecated", "WS_PORT"}, stderr: ptr("")},
		{name: "CheckDeprecatedOnly", env: []string{"WS_SERVER_PORT=", "WS_PORT=9000"}, args: []string{"check", "server.port", "--deprecated", "WS_PORT"}, exit: 1, stderr: ptr(deprecatedLine)},
		{name: "CheckBoth", env: []string{"WS_SERVER_PORT=9000", "WS_PORT=9001"}, args: []string{"check", "server.port", "--deprecated", "WS_PORT"}, exit: 2, stderr: ptr(bothSetLine)},
		{name: "CheckUnset", env: []string{"WS_SERVER_PORT=", "WS_PORT="}, args: []string{"check", "server.port", "--deprecated", "WS_PORT"}, exit: 1},

		{name: "OrSkipValueSet", env: []string{"WS_SERVER_ROOT=/custom"}, args: []string{"get", "server.root", "--or-skip"}, out: ptr("/custom"), stderr: ptr("")},
		{name: "OrSkipValueDefault", env: []string{"WS_SERVER_ROOT="}, args: []string{"get", "server.root", "--or-skip"}, out: ptr("/workspace")},
		{name: "OrSkipValueUnset", env: []string{"WS_FEATURES_ADDITIONAL="}, args: []string{"get", feats, "--or-skip"}, exit: 1, out: ptr(""), errHas: []string{skip("WS_FEATURES_ADDITIONAL")}},
		{name: "ValueCheckPreferred", env: []string{"WS_SERVER_PORT=9000", "WS_PORT="}, args: []string{"get", "server.port", "--if-set"}, out: ptr("9000"), errLacks: []string{"none of the others can be"}},
		{name: "ValueCheckAliasOnly", env: []string{"WS_SERVER_PORT=", "WS_PORT=9001"}, args: []string{"get", "server.port", "--if-set", "--deprecated", "WS_PORT", "--or-skip"}, out: ptr("9001"), errHas: []string{deprecatedLine}},
		{name: "ValueCheckNeither", env: []string{"WS_SERVER_PORT=", "WS_PORT="}, args: []string{"get", "server.port", "--if-set", "--or-skip"}, exit: 1, out: ptr(""), errHas: []string{skip("WS_SERVER_PORT")}},
		{name: "ValueCheckBoth", env: []string{"WS_SERVER_PORT=9000", "WS_PORT=9001"}, args: []string{"get", "server.port", "--if-set", "--deprecated", "WS_PORT", "--or-skip"}, exit: 2, stderr: ptr(bothSetLine)},

		{name: "BoolOrSkipTrue", env: []string{"WS_SERVER_ROOT=true"}, args: []string{"get", "server.root", "--as", "bool", "--or-skip"}, stderr: ptr("")},
		{name: "BoolOrSkipPaddedTrue", env: []string{"WS_SERVER_ROOT=  true  "}, args: []string{"get", "server.root", "--as", "bool", "--or-skip"}},
		{name: "BoolOrSkipFalse", env: []string{"WS_SERVER_ROOT=false"}, args: []string{"get", "server.root", "--as", "bool", "--or-skip"}, exit: 1, errLacks: []string{skip("WS_SERVER_ROOT")}},
		{name: "BoolOrSkipPaddedFalse", env: []string{"WS_SERVER_ROOT=  false  "}, args: []string{"get", "server.root", "--as", "bool", "--or-skip"}, exit: 1, errLacks: []string{skip("WS_SERVER_ROOT")}},
		{name: "BoolOrSkipWhitespace", env: []string{"WS_SERVER_ROOT=   "}, args: []string{"get", "server.root", "--as", "bool", "--or-skip"}, exit: 1, errHas: []string{skip("WS_SERVER_ROOT")}},
		{name: "BoolOrSkipUnset", env: []string{"WS_FEATURES_ADDITIONAL="}, args: []string{"get", feats, "--as", "bool", "--or-skip"}, exit: 1, errHas: []string{skip("WS_FEATURES_ADDITIONAL")}},
		{name: "BoolOrSkipNullDefault", env: []string{"WS_AUTH_GITHUB_TOKEN_FILE="}, args: []string{"get", "auth.github_token_file", "--as", "bool", "--or-skip"}, exit: 1, errHas: []string{skip("WS_AUTH_GITHUB_TOKEN_FILE")}},

		{name: "ValidateLegal", env: []string{"WS_FEATURES_ADDITIONAL=tshark gh helm-extras"}, args: []string{"get", feats, "--as", "list", "--validate", charsetPackage}, out: ptr("tshark\ngh\nhelm-extras"), stderr: ptr("")},
		{name: "ValidateLegalDomains", env: []string{"WS_FEATURES_ADDITIONAL=example.com api.example.org"}, args: []string{"get", feats, "--as", "list", "--validate", charsetDomain}, out: ptr("example.com\napi.example.org")},
		{name: "ValidateOneBadFailsClosed", env: []string{"WS_FEATURES_ADDITIONAL=good evil;rm alsogood"}, args: []string{"get", feats, "--as", "list", "--validate", charsetPackage}, exit: 3, out: ptr(""), errHas: []string{"Rejected: invalid item [evil;rm]"}},
	}

	for _, args := range [][]string{{"show"}, {"get"}, {"get", "--as", "bool"}, {"get", "--as", "int"}, {"get", "--as", "list"}, {"get", "--if-set", "--or-skip"}} {
		cases = append(cases, testCase{
			name: "Unknown" + strings.Join(args, ""), args: append(args, "server.bogus"),
			exit: 2, out: ptr(""), stderr: ptr("Unknown env var [server.bogus]\n"),
		})
	}

	for _, bad := range []struct{ value, charset string }{
		{"bad;rm", charsetPackage},
		{"x$(touch /tmp/pwn)", charsetPackage},
		{"x`id`", charsetPackage},
		{"x$(touch${IFS}/tmp/pwn)", charsetIdent},
		{"pkg*", charsetPackage},
		{"abc\ndef", charsetIdent},
		{"-rf", charsetPackage},
		{"evil.com;drop", charsetDomain},
	} {
		cases = append(cases, testCase{
			name: "ValidateRejects" + bad.value, env: []string{"WS_FEATURES_ADDITIONAL=" + bad.value},
			args: []string{"get", feats, "--as", "list", "--delimiter", "|", "--validate", bad.charset},
			exit: 3, out: ptr(""), errHas: []string{"Rejected: invalid item [" + bad.value + "]"},
		})
	}

	for _, c := range cases {
		t.Run(c.name, c.run)
	}
}

func TestListShowsEverySettingAndNoSecret(t *testing.T) {
	testutil.UseEnvFixture(t)
	for key, value := range map[string]string{
		"WS_SERVER_PORT":          "abc",
		"WS_AUTH_PASSWORD":        "canary",
		"WS_AUTH_KEY":             "file:/missing/canary-path",
		"WS_MADE_UP":              "canary",
		"WS_APT_ADDITIONAL_REPOS": "https://u:canary@h/r",
		"WS_ZSH_PLUGINS":          "https://u:canary@h/r",
	} {
		t.Setenv(key, value)
	}

	for _, args := range [][]string{{"list"}, {"list", "--json"}, {"show", "auth.password", "--json"}, {"show", "apt.additional_repos", "--json"}} {
		stdout, stderr, exit := runConfig(t, args...)
		assert.Equal(t, exit, 0, stderr)
		assert.Assert(t, !strings.Contains(strings.ReplaceAll(stdout, "canary-path", ""), "canary"), stdout)

		if args[0] == "show" {
			assert.Assert(t, strings.Contains(stdout, "<redacted>") || strings.Contains(stdout, "https://***@h/r"), stdout)
			continue
		}

		for _, want := range []string{"server.root", "/workspace", "not an integer", "<redacted>", "WS_MADE_UP", "https://***@h/r"} {
			assert.Assert(t, strings.Contains(stdout, want), "%q is not in %s", want, stdout)
		}
	}
}

func TestShowMasksACredentialURL(t *testing.T) {
	testutil.UseEnvFixture(t)
	t.Setenv("WS_APT_ADDITIONAL_REPOS", "https://u:canary@h/r")
	t.Setenv("WS_ZSH_PLUGINS", "https://u:canary@h/r")

	stdout, _, exit := runConfig(t, "show", "apt.additional_repos")
	assert.Equal(t, exit, 0)
	assert.Assert(t, strings.Contains(stdout, "https://***@h/r"), stdout)

	stdout, stderr, exit := runConfig(t, "show", "zsh.plugins")
	assert.Equal(t, exit, 1)
	assert.Assert(t, strings.Contains(stderr, "rejected by pattern") && !strings.Contains(stdout+stderr, "canary"), stderr)
}
