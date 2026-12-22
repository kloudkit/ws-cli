package logs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/clitest"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func executeLogs(args ...string) (string, error) {
	return clitest.Run(Command, "", args...)
}

func _seedLogs(t *testing.T) {
	t.Helper()

	tempDir := t.TempDir()

	files := map[string]string{
		"workspace.log":   "main marker",
		"metrics.log":     "metrics marker",
		"mcp.log":         "mcp marker",
		"dockerd.log":     "docker marker",
		"cloudflared.log": "cloudflared marker",
	}

	for name, content := range files {
		assert.NilError(t, os.WriteFile(filepath.Join(tempDir, name), []byte(content+"\n"), 0644))
	}

	t.Setenv("WS_LOGGING_DIR", tempDir)
}

func TestLogsFlags(t *testing.T) {
	assert.Equal(t, Command.Build().Flags().Lookup("target").DefValue, "main")
	assert.Assert(t, Command.Build().Flags().ShorthandLookup("T") == nil)

	for arg, want := range map[string]string{
		"--target=garbage": `invalid --target value "garbage" (accepted: main, metrics, mcp, docker, cloudflared)`,
		"--level=fatal":    `invalid --level value "fatal" (accepted: debug, info, warn, error)`,
	} {
		out, err := executeLogs(arg)
		assert.ErrorContains(t, err, want)
		assert.Assert(t, !strings.Contains(out, "Invalid log"))
	}
}

func TestLogsValidTargets(t *testing.T) {
	tests := []struct {
		target string
		marker string
	}{
		{"main", "main marker"},
		{"metrics", "metrics marker"},
		{"mcp", "mcp marker"},
		{"docker", "docker marker"},
		{"cloudflared", "cloudflared marker"},
	}

	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			_seedLogs(t)

			out, err := executeLogs("--target=" + tt.target)
			assert.NilError(t, err)
			assert.Assert(t, strings.Contains(out, tt.marker))
		})
	}
}

func TestLogsTargetComposesWithTailAndLevel(t *testing.T) {
	_seedLogs(t)

	metrics := "[2026-10-11T10:00:00.000Z] info  metrics marker\n[2026-10-11T10:00:01.000Z] debug noise\n"
	assert.NilError(t, os.WriteFile(filepath.Join(os.Getenv("WS_LOGGING_DIR"), "metrics.log"), []byte(metrics), 0644))

	out, err := executeLogs("--target=metrics", "--tail=5", "--level=info")

	assert.NilError(t, err)
	assert.Equal(t, testutil.StripAnsi(out), "[2026-10-11T10:00:00.000Z] info  metrics marker\n")
}
