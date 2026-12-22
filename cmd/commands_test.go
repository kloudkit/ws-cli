package cmd_test

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd"
	"github.com/kloudkit/ws-cli/cmd/editor"
	"github.com/kloudkit/ws-cli/internals/docs"
	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v4"
	"gotest.tools/v3/assert"
)

func TestCommandsManifestMatchesCommittedFile(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "commands.yaml"))
	assert.NilError(t, err)

	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), serializeEnv+"=1", "WS__INTERNAL_ENV_REFERENCE="+testutil.EnvFixture)
	got, err := command.Output()
	assert.NilError(t, err)

	assert.Equal(t, string(got), string(want))
}

func TestManifestDescribesEveryCommand(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "commands.yaml"))
	assert.NilError(t, err)

	var root docs.Command
	assert.NilError(t, yaml.Unmarshal(data, &root))

	var guides, outputs []string

	var visit func(docs.Command)
	visit = func(c docs.Command) {
		assert.Assert(t, c.Name == "ws-cli" || c.Since != "" || c.Deprecated != "", "%q needs a since or deprecated annotation", c.Name)
		assert.Equal(t, strings.TrimSpace(c.Example), c.Example, c.Name)
		assert.Assert(t, !strings.Contains(c.Output, "<tmp>"), c.Name)

		if c.Guide != "" {
			guides = append(guides, c.Name)
		}
		if c.Output != "" {
			outputs = append(outputs, c.Name)
		}

		for _, child := range c.Commands {
			visit(child)
		}
	}
	visit(root)

	assert.DeepEqual(t, guides, []string{
		"ws-cli config", "ws-cli feature install", "ws-cli port share",
		"ws-cli secrets encrypt", "ws-cli seed apply", "ws-cli serve mcp",
	})
	assert.Assert(t, slices.Contains(outputs, "ws-cli feature show"), outputs)
}

func TestReapArgsNameTheHiddenReapCommand(t *testing.T) {
	found, rest, err := cmd.RootCmd().Find(editor.ReapArgs)

	assert.NilError(t, err)
	assert.Equal(t, len(rest), 0)
	assert.Equal(t, found.CommandPath(), "ws-cli editor reap-download")
	assert.Assert(t, found.Hidden)
}

var flagMention = regexp.MustCompile(`--[a-z][a-z0-9-]*`)

func TestMcpAnnotationsAreWellFormed(t *testing.T) {
	testutil.FakeWorkspace(t)

	tools := 0

	eachCommand(func(c *cobra.Command) {
		spec, annotated := mcp.SpecOf(c)
		if !annotated {
			return
		}

		tools++

		assert.Assert(t, c.Runnable() && !c.Hidden, "%q is a tool but hidden or cannot run", c.CommandPath())

		for _, name := range spec.Flags {
			assert.Assert(t, c.Flag(name) != nil, "%q exposes the unknown flag %q", c.CommandPath(), name)
		}

		for _, flag := range flagMention.FindAllString(cmp.Or(c.Long, c.Short), -1) {
			assert.Assert(t, slices.Contains(spec.Flags, strings.TrimPrefix(flag, "--")),
				"%q describes %s, which its tool does not expose: expose it or reword the help", c.CommandPath(), flag)
		}
	})
	assert.Assert(t, tools > 0)

	built, _, err := mcp.BuildTools(cmd.RootCmd(), mcp.Settings{AllowWrite: true})
	assert.NilError(t, err)
	assert.Assert(t, len(built) > 0 && len(built) <= tools)
}
