package feature

import (
	"os"
	"path/filepath"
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

func _storePixi(t *testing.T, script string) {
	t.Helper()

	bin := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(bin, "pixi"), []byte("#!/bin/sh\n"+script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestListWithStoreKeepsLocalNames(t *testing.T) {
	testutil.UseEnvFixture(t)
	t.Cleanup(func() { testutil.ResetCommandFlags(FeatureCmd) })

	root := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(root, "demo.yaml"), []byte(_optionsPlay), 0o644))
	t.Setenv("WS_FEATURES_STORES", "oci://s/team")
	_storePixi(t, `echo '{"noarch": [{"name": "ws-feature-demo", "version": "9", "channel": "oci://s/team/"}, {"name": "ws-feature-redis", "version": "1.0.0", "channel": "oci://s/team/"}]}'`)

	out, err := clitest.Run(FeatureCmd, "", "list", "--store", "--root", root)
	assert.NilError(t, err)
	out = testutil.StripAnsi(out)
	assert.Assert(t, strings.Contains(out, "redis"), out)
	assert.Assert(t, strings.Contains(out, "(store)"), out)
	assert.Assert(t, !strings.Contains(out, "9 from"), out)

	_storePixi(t, "echo 'failed to query the channels' >&2; exit 1\n")

	out, err = clitest.Run(FeatureCmd, "", "list", "--store", "--root", root)
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(out, "failed to query the channels"), out)
	assert.Assert(t, strings.Contains(out, "demo"), out)
}

func TestStoreFlagsWithoutStoresSkipTheSearch(t *testing.T) {
	testutil.UseEnvFixture(t)
	t.Cleanup(func() { testutil.ResetCommandFlags(FeatureCmd) })

	root := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(root, "demo.yaml"), []byte(_optionsPlay), 0o644))
	t.Setenv("WS_FEATURES_STORES", "")
	_storePixi(t, "echo 'pixi ran' >&2; exit 1\n")

	out, err := clitest.Run(FeatureCmd, "", "list", "--store", "--root", root)
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(out, "No feature stores configured"), out)
	assert.Assert(t, !strings.Contains(out, "pixi ran"), out)
	assert.Assert(t, strings.Contains(out, "demo"), out)

	out, err = clitest.Run(FeatureCmd, "", "info", "redis", "--store", "--root", root)
	assert.ErrorContains(t, err, "failed to get feature info")
	assert.Assert(t, strings.Contains(out, "No feature stores configured"), out)
	assert.Assert(t, !strings.Contains(out, "pixi ran"), out)
}

func TestInstallMissFallsBackToTheStoresOnlyWhenSet(t *testing.T) {
	testutil.UseEnvFixture(t)
	t.Cleanup(func() { testutil.ResetCommandFlags(FeatureCmd) })

	root := t.TempDir()
	_storePixi(t, "echo called >&2; exit 1\n")

	t.Setenv("WS_FEATURES_STORES", "")
	_, err := resolveFeature(installCmd, "redis")
	assert.ErrorContains(t, err, "feature 'redis' not found")

	t.Setenv("WS_FEATURES_STORES", "oci://s/team")
	_, err = resolveFeature(installCmd, "redis")
	assert.ErrorContains(t, err, "from the feature stores failed")

	_, err = clitest.Run(FeatureCmd, "", "install", "redis", "--root", root)
	assert.ErrorContains(t, err, "feature 'redis' not found")
}
