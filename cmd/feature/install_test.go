package feature

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/clitest"
	"github.com/kloudkit/ws-cli/internals/features"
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
