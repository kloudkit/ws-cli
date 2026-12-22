package info

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/kloudkit/ws-cli/internals/config"
	"gotest.tools/v3/assert"
)

func TestVersionShowsWorkspaceCliAndEditor(t *testing.T) {
	manifest, product := config.DefaultManifestPath, config.DefaultProductJSONPath
	t.Cleanup(func() {
		config.DefaultManifestPath, config.DefaultProductJSONPath = manifest, product
	})

	config.DefaultManifestPath = filepath.Join(t.TempDir(), "manifest.json")
	config.DefaultProductJSONPath = filepath.Join(t.TempDir(), "product.json")
	assert.NilError(t, os.WriteFile(config.DefaultManifestPath, []byte(`{"version":"v0.8.0"}`), 0o644))
	assert.NilError(t, os.WriteFile(config.DefaultProductJSONPath, []byte(`{"version":"1.148.0"}`), 0o644))

	buf := &bytes.Buffer{}
	versionCmd.SetOut(buf)

	assert.NilError(t, versionCmd.RunE(versionCmd, nil))

	var rows [][]string
	for line := range strings.Lines(ansi.Strip(buf.String())) {
		if cells := strings.Split(line, "│"); len(cells) == 4 {
			rows = append(rows, []string{strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])})
		}
	}

	assert.DeepEqual(t, rows, [][]string{{"workspace", "v0.8.0"}, {"ws-cli", Version()}, {"VSCode", "1.148.0"}})
}

func TestUsage(t *testing.T) {
	assert.Equal(t, ansi.Strip(usage(1<<30, 4<<30)), "1.0 GiB / 4.0 GiB (25.0%)")
}
