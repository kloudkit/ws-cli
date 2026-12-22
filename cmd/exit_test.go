package cmd_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func (w *workspace) capture(t *testing.T, extraEnv []string, args ...string) outcome {
	t.Helper()

	command := w.command(args...)
	command.Env = append(command.Env, extraEnv...)

	return capture(t, command)
}

func TestUsageErrorsExitTwo(t *testing.T) {
	ws := installWorkspace(t)

	cases := map[string]struct {
		args []string
		env  []string
		has  []string
		code int
	}{
		"Typo in a group":       {args: []string{"log", "infoo", "x"}, has: []string{`nknown command "infoo" for "ws-cli log"`, "info"}, code: 2},
		"Typo before a flag":    {args: []string{"log", "infoo", "--stamp"}, has: []string{`nknown command "infoo" for "ws-cli log"`}, code: 2},
		"Typo at the root":      {args: []string{"prot", "list"}, has: []string{`nknown command "prot" for "ws-cli"`, "port"}, code: 2},
		"Unknown flag":          {args: []string{"info", "version", "--bogus"}, has: []string{"nknown flag: --bogus"}, code: 2},
		"Missing argument":      {args: []string{"port", "share"}, has: []string{"ccepts 1 arg(s), received 0"}, code: 2},
		"Outside a workspace":   {args: []string{"info", "version"}, env: []string{"CLI_TEST_HELPER_MANIFEST=/nonexistent"}, has: []string{"requires a running Kloud Workspace"}, code: 2},
		"Unreadable settings":   {args: []string{"log", "info", "x"}, env: []string{"WS__INTERNAL_ENV_REFERENCE=/nonexistent"}, has: []string{"annot read [/nonexistent]"}, code: 2},
		"Failure of the work":   {args: []string{"template", "show", "nope"}, has: []string{"not found"}, code: 1},
		"Editor over SSH":       {args: []string{"editor", "list"}, env: []string{"SSH_TTY=/dev/pts/0"}, has: []string{"not available over SSH"}, code: 1},
		"Metrics unreadable":    {args: []string{"info", "metrics"}, env: []string{"CLI_TEST_HELPER_CGROUPS=/nonexistent"}, has: []string{"annot read the workspace metrics", "/nonexistent"}, code: 1},
		"Uptime unreadable":     {args: []string{"info", "uptime"}, env: []string{"CLI_TEST_HELPER_STATE=/nonexistent"}, has: []string{"annot read the workspace start time"}, code: 1},
		"Bare group":            {args: []string{"port"}},
		"Bare group, no image":  {args: []string{"port"}, env: []string{"CLI_TEST_HELPER_MANIFEST=/nonexistent", "WS__INTERNAL_ENV_REFERENCE=/nonexistent"}},
		"Bare editor, over SSH": {args: []string{"editor"}, env: []string{"SSH_TTY=/dev/pts/0"}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := ws.capture(t, tc.env, tc.args...)
			assert.Equal(t, got.Code, tc.code, "%+v", got)

			for _, want := range tc.has {
				assert.Assert(t, strings.Contains(got.Stderr, want), "%q is not in %s", want, got.Stderr)
				assert.Equal(t, got.Stdout, "")
			}

			if tc.code == 0 {
				assert.Assert(t, strings.Contains(got.Stdout, "USAGE"), got.Stdout)
			}
		})
	}
}

func TestSettingsAreReadOnce(t *testing.T) {
	ws := installWorkspace(t)
	reference, err := os.ReadFile(testutil.EnvFixture)
	assert.NilError(t, err)

	pipe := filepath.Join(ws.dir, "env.json")
	assert.NilError(t, syscall.Mkfifo(pipe, 0o600))
	go func() { _ = os.WriteFile(pipe, reference, 0o600) }()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	source := ws.command("log", "info", "x")
	command := exec.CommandContext(ctx, source.Path, source.Args[1:]...)
	command.Dir, command.Env = source.Dir, append(source.Env, "WS__INTERNAL_ENV_REFERENCE="+pipe)

	out, err := command.CombinedOutput()
	assert.NilError(t, err, "a second read of the settings blocks on the pipe: %s", out)
	assert.Equal(t, string(out), "info  x\n")
}

func TestInfoEnvPrintsNoSecret(t *testing.T) {
	ws := installWorkspace(t)

	got := ws.capture(t, []string{"WS_AUTH_PASSWORD=canary", "WS_AUTH_PASSWORD_HASHED=canary", "WS_MADE_UP=canary", "WS_APT_ADDITIONAL_REPOS=https://u:canary@h/r"}, "info", "env")

	assert.Equal(t, got.Code, 0, got.Stderr)
	assert.Assert(t, !strings.Contains(got.Stdout, "canary"), got.Stdout)
	assert.Assert(t, strings.Contains(got.Stdout, "https://***@h/r") && strings.Contains(got.Stdout, "WS_MADE_UP"), got.Stdout)
}
