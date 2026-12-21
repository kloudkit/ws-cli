package feature

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/clitest"
	"github.com/kloudkit/ws-cli/internals/features"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"github.com/spf13/cobra"
	"gotest.tools/v3/assert"
)

const _optionsPlay = `---
- name: Install demo
  gather_facts: false
  hosts: workspace
  vars:
    _internal: x
    version: 10.0
    packages: ""
  tasks:
    - name: Install extensions
      ansible.builtin.include_role:
        name: workspace
        tasks_from: vscode_extensions.yaml
`

func TestBuildVars(t *testing.T) {
	cases := [][]string{nil, {"--skip-extensions", "--skip-completion", "--skip-repository"}}
	wants := []map[string]any{{}, {"skip_extensions": "true", "skip_completion": "true", "skip_repository": "true"}}

	for _, section := range features.SkippableSections {
		cases = append(cases, []string{"--" + section.Flag})
		wants = append(wants, map[string]any{section.Key: "true"})
	}

	cases = append(cases, []string{"--skip-extensions", "--opt", "version=14"}, []string{"--opt", "skip_extensions=false", "--skip-extensions"})
	wants = append(wants, map[string]any{"skip_extensions": "true", "version": "14"}, map[string]any{"skip_extensions": "true"})

	for i, args := range cases {
		cmd := &cobra.Command{Use: "install"}
		addInstallFlags(cmd)
		assert.NilError(t, cmd.ParseFlags(args))
		assert.DeepEqual(t, buildVars(cmd), wants[i])
	}
}

func TestInfoListsOptionsWithDefaults(t *testing.T) {
	root := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(root, "demo.yaml"), []byte(_optionsPlay), 0o644))

	out, err := clitest.Run(FeatureCmd, "", "info", "demo", "--root", root)
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(out, "  Options\n  packages         \"\"\n  version          10.0\n  skip_extensions  false\n"), out)
	assert.Assert(t, !strings.Contains(out, "_internal"))
}

func TestStoreFallbacks(t *testing.T) {
	const search = `echo '{"noarch": [{"name": "ws-feature-demo", "version": "9", "channel": "oci://s/team/"}, {"name": "ws-feature-redis", "version": "1.0.0", "channel": "oci://s/team/"}]}'`

	cases := map[string]struct {
		stores, pixi string
		args         []string
		err          string
		has, hasNot  []string
	}{
		"ListMergesLocalFirst": {"oci://s/team", search, []string{"list", "--store", "--root", "ROOT"}, "", []string{"redis", "(store)", "demo"}, []string{"9 from"}},
		"ListWarnsOnSearch":    {"oci://s/team", "echo 'failed to query the channels' >&2; exit 1", []string{"list", "--store", "--root", "ROOT"}, "", []string{"failed to query the channels", "demo"}, nil},
		"ListWithoutStores":    {"", "echo 'pixi ran' >&2; exit 1", []string{"list", "--store", "--root", "ROOT"}, "", []string{"no feature stores configured", "demo"}, []string{"pixi ran"}},
		"InfoFromStore":        {"oci://s/team", search, []string{"info", "redis", "--store", "--root", "ROOT"}, "", []string{"1.0.0 from oci://s/team/"}, nil},
		"InfoWithoutStores":    {"", "echo 'pixi ran' >&2; exit 1", []string{"info", "redis", "--store", "--root", "ROOT"}, "failed to get feature info", []string{"no feature stores configured"}, []string{"pixi ran"}},
		"InstallWithoutStores": {"", "exit 1", []string{"install", "redis"}, "feature 'redis' not found", nil, nil},
		"InstallFromStores":    {"oci://s/team", "exit 1", []string{"install", "redis"}, "from the feature stores failed", nil, nil},
		"InstallUnderRoot":     {"oci://s/team", "exit 1", []string{"install", "redis", "--root", "ROOT"}, "feature 'redis' not found", nil, nil},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.UseEnvFixture(t)
			t.Cleanup(func() { testutil.ResetCommandFlags(FeatureCmd) })

			root := t.TempDir()
			assert.NilError(t, os.WriteFile(filepath.Join(root, "demo.yaml"), []byte(_optionsPlay), 0o644))
			t.Setenv("HOME", t.TempDir())
			t.Setenv("PIXI_HOME", t.TempDir())
			t.Setenv("WS_FEATURES_STORES", c.stores)
			testutil.FakeCommand(t, "pixi", c.pixi)

			args := slices.Clone(c.args)
			if i := slices.Index(args, "ROOT"); i >= 0 {
				args[i] = root
			}

			out, err := clitest.Run(FeatureCmd, "", args...)
			if c.err != "" {
				assert.ErrorContains(t, err, c.err)
			} else {
				assert.NilError(t, err)
			}

			out = testutil.StripAnsi(out)
			for _, s := range c.has {
				assert.Assert(t, strings.Contains(out, s), out)
			}
			for _, s := range c.hasNot {
				assert.Assert(t, !strings.Contains(out, s), out)
			}
		})
	}
}
