package config

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/cmd/clitest"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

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

func TestConfig(t *testing.T) {
	for name, tc := range map[string]struct {
		env, args string
		exit      int
		out, err  string
	}{
		"EmptyIsUnset":        {"WS_SERVER_ROOT=", "get server.root", 0, "/workspace\n", ""},
		"LongDescription":     {"WS_SERVER_ROOT=", "show server.root", 0, "override the default", ""},
		"UnreadableReference": {"WS__INTERNAL_ENV_REFERENCE=/nonexistent/env.json", "get auth.sudo_disable --as bool", 2, "", "cannot read"},
		"UnknownType":         {"WS_SERVER_ROOT=anything", "get server.root --as garbage", 2, "", "garbage"},
		"TypeAndIfSet":        {"WS_SERVER_ROOT=", "get server.root --if-set --as int", 2, "", "none of the others can be"},
	} {
		t.Run(name, func(t *testing.T) {
			testutil.UseEnvFixture(t)
			key, value, _ := strings.Cut(tc.env, "=")
			t.Setenv(key, value)

			stdout, stderr, exit := runConfig(t, strings.Fields(tc.args)...)
			assert.Equal(t, exit, tc.exit, stderr)
			assert.Assert(t, strings.Contains(stdout, tc.out), stdout)
			assert.Assert(t, strings.Contains(stderr, tc.err), stderr)
		})
	}
}

func TestValidateRejectsTheWholeListForOneBadItem(t *testing.T) {
	const (
		packages = `[a-zA-Z0-9][a-zA-Z0-9._+-]*`
		domains  = `[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?`
		names    = `[a-zA-Z0-9_-]+`
	)

	for _, tc := range []struct{ value, pattern, rejected string }{
		{"tshark|gh|helm-extras", packages, ""},
		{"example.com|api.example.org", domains, ""},
		{"good|evil;rm|alsogood", packages, "evil;rm"},
		{"x$(touch /tmp/pwn)", packages, "x$(touch /tmp/pwn)"},
		{"x`id`", packages, "x`id`"},
		{"x$(touch${IFS}/tmp/pwn)", names, "x$(touch${IFS}/tmp/pwn)"},
		{"pkg*", packages, "pkg*"},
		{"abc\ndef", names, "abc\ndef"},
		{"-rf", packages, "-rf"},
		{"evil.com;drop", domains, "evil.com;drop"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			testutil.UseEnvFixture(t)
			t.Setenv("WS_FEATURES_ADDITIONAL", tc.value)

			stdout, stderr, exit := runConfig(t, "get", "features.additional", "--as", "list", "--delimiter", "|", "--validate", tc.pattern)
			if tc.rejected == "" {
				assert.Equal(t, exit, 0, stderr)
				assert.Equal(t, stdout, strings.ReplaceAll(tc.value, "|", "\n")+"\n")
				return
			}

			assert.Equal(t, exit, 3)
			assert.Equal(t, stdout, "")
			assert.Assert(t, strings.Contains(stderr, "Rejected: invalid item ["+tc.rejected+"]"), stderr)
		})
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
