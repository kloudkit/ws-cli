package cmd_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
		"Typo of a shell":       {args: []string{"completion", "basj"}, has: []string{`nknown command "basj" for "ws-cli completion"`}, code: 2},
		"Typo at the root":      {args: []string{"prot", "list"}, has: []string{`nknown command "prot" for "ws-cli"`, "port"}, code: 2},
		"Old name":              {args: []string{"show", "env", "server.port"}, has: []string{`nknown command "show" for "ws-cli"`, "config", "info"}, code: 2},
		"Old flag":              {args: []string{"config", "get", "server.port", "--check", "--as", "bool"}, has: []string{"nknown flag: --check"}, code: 2},
		"Unknown flag":          {args: []string{"info", "version", "--bogus"}, has: []string{"nknown flag: --bogus"}, code: 2},
		"Missing argument":      {args: []string{"port", "share"}, has: []string{"ccepts 1 arg(s), received 0"}, code: 2},
		"Outside a workspace":   {args: []string{"info", "version"}, env: []string{"CLI_TEST_HELPER_MANIFEST=/nonexistent"}, has: []string{"requires a running Kloud Workspace"}, code: 2},
		"Unreadable settings":   {args: []string{"log", "info", "x"}, env: []string{"WS__INTERNAL_ENV_REFERENCE=/nonexistent"}, has: []string{"annot read [/nonexistent]"}, code: 2},
		"Typo in help":          {args: []string{"help", "infoo"}, has: []string{`nknown command "infoo" for "ws-cli"`, "info"}, code: 2},
		"Typo in a help topic":  {args: []string{"help", "log", "infoo"}, has: []string{`nknown command "infoo" for "ws-cli log"`}, code: 2},
		"Wrong port":            {args: []string{"port", "share", "abc"}, has: []string{`nvalid port "abc"`}, code: 2},
		"Wrong mode":            {args: []string{"secrets", "new-key", "--output", "/nonexistent/key", "--mode", "400"}, has: []string{"nvalid file mode [400]: write it in octal, such as 0o600"}, code: 2},
		"Wrong token":           {args: []string{"serve", "metrics", "--token=file:"}, has: []string{"--token=file: requires a path"}, code: 2},
		"Wrong log":             {args: []string{"info", "path", "log", "nope"}, has: []string{`nknown log "nope"`}, code: 2},
		"Flag starts the error": {args: []string{"secrets", "new-key", "--length", "0"}, has: []string{"--length must be positive"}, code: 2},
		"Path starts the error": {args: []string{"serve", "dir", "/No/Such"}, has: []string{"/No/Such: no such file"}, code: 1},
		"Failure of the work":   {args: []string{"template", "show", "nope"}, has: []string{"not found"}, code: 1},
		"Editor over SSH":       {args: []string{"editor", "list"}, env: []string{"SSH_TTY=/dev/pts/0"}, has: []string{"do not work over SSH"}, code: 1},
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

func TestEverySuggestionIsMadeOnce(t *testing.T) {
	got := installWorkspace(t).capture(t, nil, "seed", "ls")
	assert.Equal(t, got.Code, 2)
	assert.Equal(t, strings.Count(got.Stderr, "list"), 1, got.Stderr)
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

func TestCompletion(t *testing.T) {
	ws := installWorkspace(t)

	for args, want := range map[string]string{
		"config show ":                  "server.port\tPort on which the web server listens.",
		"config get --as ":              "bool",
		"template apply ":               "ruff",
		"logs --target ":                "cloudflared",
		"logs --level ":                 "warn",
		"info path log ":                "metrics",
		"serve dir ":                    ":0",
		"info version ":                 ":4",
		"config show server.port ":      ":4",
		"port unshare ":                 ":4",
		"feature install --root /none ": ":4",
	} {
		t.Run(args, func(t *testing.T) {
			got := ws.capture(t, nil, append([]string{"__complete"}, strings.Split(args, " ")...)...)
			assert.Assert(t, slices.Contains(strings.Split(got.Stdout, "\n"), want), got.Stdout)
		})
	}
}

func TestJSONKeepsWarningsApart(t *testing.T) {
	ws := installWorkspace(t)
	force := []string{"CLICOLOR_FORCE=1", "WS__INTERNAL_FORCE_COLOR=1"}

	for _, args := range [][]string{{"port", "list"}, {"config", "list"}, {"info", "version"}, {"template", "list"}, {"seed", "list", "--source", ws.seed}, {"secrets", "new-key"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			got := ws.capture(t, force, append(args, "--json")...)
			assert.Equal(t, got.Code, 0, got.Stderr)
			assert.Assert(t, json.Valid([]byte(got.Stdout)), got.Stdout)
			assert.Assert(t, !strings.Contains(got.Stdout, "\\u001b") && !strings.Contains(got.Stdout, "\x1b"), got.Stdout)
		})
	}

	got := ws.capture(t, nil, "seed", "list", "--json", "--source", filepath.Join(ws.dir, "home"))
	assert.Equal(t, got.Stdout, "[]\n")
}
