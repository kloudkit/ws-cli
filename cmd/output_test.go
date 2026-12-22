package cmd_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/docs"
	"github.com/kloudkit/ws-cli/internals/metrics"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

const helperArgsEnv = "CLI_TEST_HELPER_ARGS"

func useHelperPaths() {
	config.DefaultManifestPath = os.Getenv("CLI_TEST_HELPER_MANIFEST")
	config.DefaultStatePath = os.Getenv("CLI_TEST_HELPER_STATE")

	if root := os.Getenv("CLI_TEST_HELPER_CGROUPS"); root != "" {
		metrics.CgroupRoot = root
	}
}

func TestHelperProcess(t *testing.T) {
	args := os.Getenv(helperArgsEnv)
	if args == "" {
		return
	}

	useHelperPaths()

	os.Args = append([]string{"ws-cli"}, strings.Split(args, "\x1f")...)
	cmd.Execute()
	os.Exit(0)
}

const serializeEnv = "CLI_TEST_SERIALIZE_COMMANDS"

func TestMain(m *testing.M) {
	if os.Getenv(serializeEnv) != "" {
		data, err := docs.Serialize(cmd.RootCmd(), os.DirFS(filepath.Join("testdata", "output")))
		if err != nil {
			os.Exit(1)
		}
		_, _ = os.Stdout.Write(data)
		os.Exit(0)
	}

	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-test.") {
		useHelperPaths()
		cmd.Execute()
		os.Exit(0)
	}

	os.Exit(m.Run())
}

type workspace struct {
	dir  string
	seed string
	env  []string
}

func installWorkspace(t *testing.T) *workspace {
	t.Helper()

	dir := t.TempDir()

	manifest := filepath.Join(dir, "manifest.json")
	assert.NilError(t, os.WriteFile(manifest, []byte(`{"version":"0.5.2"}`), 0o644))

	state := filepath.Join(dir, "state")
	assert.NilError(t, os.MkdirAll(state, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(state, "initialized"), []byte("2026-10-11T10:00:00Z\n"), 0o644))

	logs := filepath.Join(dir, "logs")
	assert.NilError(t, os.MkdirAll(logs, 0o755))
	assert.NilError(t, os.WriteFile(
		filepath.Join(logs, "workspace.log"),
		[]byte("[2026-10-11T10:00:00.000Z] \x1b[38;2;140;170;238minfo \x1b[m Starting\n[2026-10-11T10:00:01.000Z] error Failed\n"),
		0o644,
	))

	seed := filepath.Join(dir, "seed")
	assert.NilError(t, os.MkdirAll(filepath.Join(seed, "etc"), 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(seed, "etc", "a.conf"), []byte("a"), 0o644))

	features := filepath.Join(dir, "features")
	assert.NilError(t, os.MkdirAll(features, 0o755))
	for name, playbook := range map[string]string{
		"dotnet": "- name: Install the .NET SDK\n  hosts: workspace\n  vars:\n    version: \"10.0\"\n    skip_extensions: false\n",
		"php":    "- name: Install PHP\n  hosts: workspace\n",
	} {
		assert.NilError(t, os.WriteFile(filepath.Join(features, name+".yaml"), []byte(playbook), 0o644))
	}

	cgroups := filepath.Join(dir, "cgroups")
	assert.NilError(t, os.MkdirAll(cgroups, 0o755))
	for name, content := range map[string]string{
		"cgroup.controllers": "cpu memory\n",
		"cpu.stat":           "usage_usec 1000000\nuser_usec 600000\nsystem_usec 400000\n",
		"memory.current":     "1073741824\n",
		"memory.max":         "4294967296\n",
		"memory.stat":        "anon 536870912\nfile 268435456\n",
	} {
		assert.NilError(t, os.WriteFile(filepath.Join(cgroups, name), []byte(content), 0o644))
	}

	home := filepath.Join(dir, "home")
	assert.NilError(t, os.MkdirAll(home, 0o755))

	return &workspace{
		dir:  dir,
		seed: seed,
		env: []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + home,
			"CLI_TEST_HELPER_MANIFEST=" + manifest,
			"CLI_TEST_HELPER_STATE=" + state,
			"CLI_TEST_HELPER_CGROUPS=" + cgroups,
			"WS__INTERNAL_ENV_REFERENCE=" + testutil.EnvFixture,
			"WS_LOGGING_DIR=" + logs,
			"WS_FEATURES_DIR=" + features,
		},
	}
}

func (w *workspace) run(t *testing.T, extraEnv []string, args ...string) string {
	t.Helper()

	command := w.command(args...)
	command.Env = append(command.Env, extraEnv...)

	out, _ := command.CombinedOutput()

	return string(out)
}

func (w *workspace) command(args ...string) *exec.Cmd {
	command := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	command.Dir = filepath.Join(w.dir, "home")
	command.Env = append([]string{helperArgsEnv + "=" + strings.Join(args, "\x1f")}, w.env...)

	return command
}

var pipedCommands = [][]string{
	{"info", "version"},
	{"config", "list"},
	{"info", "metrics"},
	{"info", "uptime"},
	{"info", "extensions"},
	{"config", "show", "server.port"},
	{"info", "path", "home"},
	{"info", "ip", "internal"},
	{"template", "list"},
	{"secrets", "new-key"},
	{"log", "info", "hello"},
	{"logs"},
}

func commandsWithSeed(seed string) [][]string {
	return append(pipedCommands, []string{"seed", "list", "--source", seed})
}

func TestPipedOutputIsPlain(t *testing.T) {
	ws := installWorkspace(t)

	for _, args := range commandsWithSeed(ws.seed) {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Parallel()

			out := ws.run(t, nil, args...)

			assert.Assert(t, strings.TrimSpace(out) != "", "no output from %v", args)
			assert.Assert(t, !strings.Contains(out, "\x1b"), "escape in piped output of %v: %q", args, out)
		})
	}
}

func TestClicolorForceColorsPipe(t *testing.T) {
	ws := installWorkspace(t)

	for _, args := range commandsWithSeed(ws.seed) {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Parallel()

			out := ws.run(t, []string{"CLICOLOR_FORCE=1"}, args...)

			assert.Assert(t, strings.Contains(out, "\x1b["), "no color in forced output of %v: %q", args, out)
		})
	}
}

func TestInternalForceColor(t *testing.T) {
	ws := installWorkspace(t)

	t.Run("Truecolor", func(t *testing.T) {
		out := ws.run(t, []string{"WS__INTERNAL_FORCE_COLOR=1"}, "log", "info", "hello")

		assert.Assert(t, strings.Contains(out, "\x1b[38;2;"), "want truecolor, got %q", out)
	})

	t.Run("NoColorWins", func(t *testing.T) {
		out := ws.run(t, []string{"WS__INTERNAL_FORCE_COLOR=1", "NO_COLOR=1"}, "log", "info", "hello")

		assert.Assert(t, !strings.Contains(out, "\x1b"), "want plain, got %q", out)
	})
}

func TestRawStaysPlainWhenForced(t *testing.T) {
	ws := installWorkspace(t)
	force := []string{"CLICOLOR_FORCE=1"}

	assert.Equal(t, ws.run(t, force, "info", "path", "home", "--raw"), "/workspace\n")
	assert.Equal(t, ws.run(t, force, "config", "get", "server.port"), "8080\n")
}

func TestInvalidLogLevelPrintsOneError(t *testing.T) {
	ws := installWorkspace(t)

	out := ws.run(t, nil, "logs", "--level", "fatal")

	assert.Equal(t, strings.Count(out, "ERROR"), 1, "got %q", out)
	assert.Assert(t, strings.Contains(out, "debug, info, warn, error"), "got %q", out)
}

func TestLogStrip(t *testing.T) {
	ws := installWorkspace(t)

	command := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	command.Dir = filepath.Join(ws.dir, "home")
	command.Env = append([]string{helperArgsEnv + "=log\x1fstrip", "WS__INTERNAL_FORCE_COLOR=1"}, ws.env...)
	command.Stdin = strings.NewReader("\x1b[1;31mred\x1b[0m\n\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\\ncut \x1b[38;2")

	out, err := command.Output()
	assert.NilError(t, err)
	assert.Equal(t, string(out), "red\nlink\ncut ")
}

func TestOutputGolden(t *testing.T) {
	wd, err := os.Getwd()
	assert.NilError(t, err)

	ws := installWorkspace(t)

	cases := map[string][]string{
		"config-get":      {"config", "get", "server.port"},
		"config-show":     {"config", "show", "server.port"},
		"feature-list":    {"feature", "list"},
		"feature-show":    {"feature", "show", "dotnet"},
		"info-path-home":  {"info", "path", "home"},
		"template-list":   {"template", "list"},
		"seed-list":       {"seed", "list", "--source", ws.seed},
		"log-info":        {"log", "info", "hello", "--indent", "1"},
		"logs-error":      {"logs", "--level", "error"},
		"logs-tail":       {"logs", "--tail", "1"},
		"seed-list-empty": {"seed", "list", "--source", filepath.Join(ws.dir, "home")},
	}

	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			got := ws.run(t, []string{"WS_SERVER_PORT=8443"}, args...)
			got = strings.ReplaceAll(got, ws.dir, "<tmp>")

			path := filepath.Join(wd, "testdata", "output", name+".txt")

			if os.Getenv("UPDATE_GOLDEN") != "" {
				assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				assert.NilError(t, os.WriteFile(path, []byte(got), 0o644))
			}

			want, err := os.ReadFile(path)
			assert.NilError(t, err)
			assert.Equal(t, got, string(want))
		})
	}
}
