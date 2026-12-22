package info

import (
	"errors"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/clitest"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func TestPaths(t *testing.T) {
	testutil.UseEnvFixture(t)

	for args, tc := range map[string]struct{ variable, want string }{
		"home":                        {"WS_SERVER_ROOT=/app", "Path  /app\n"},
		"home --raw":                  {"WS_SERVER_ROOT=", "/workspace\n"},
		"vscode-settings":             {"HOME=/app", "/app/.local/share/ws-server/User/settings.json"},
		"vscode-settings --raw":       {"HOME=", "/home/kloud/.local/share/ws-server/User/settings.json\n"},
		"vscode-settings --workspace": {"HOME=/app", "/workspace/.vscode/settings.json"},
		"log docker --raw":            {"WS_LOGGING_DIR=/var/log/ws", "/var/log/ws/dockerd.log\n"},
	} {
		t.Run(args, func(t *testing.T) {
			key, value, _ := strings.Cut(tc.variable, "=")
			t.Setenv(key, value)

			out, err := clitest.Run(Group, "", append([]string{"path"}, strings.Fields(args)...)...)
			assert.NilError(t, err)

			if strings.HasSuffix(args, "--raw") {
				assert.Equal(t, out, tc.want)
			} else {
				assert.Assert(t, strings.Contains(out, tc.want), out)
			}
		})
	}

	_, err := clitest.Run(Group, "", "path", "log", "bogus")
	assert.ErrorContains(t, err, "valid: main, metrics, mcp, docker, cloudflared")
}

func TestFactCmd(t *testing.T) {
	run := func(read func() (string, error)) (string, error) {
		return clitest.Run(factCmd("ip", "Show an IP address", "", "Node IP Address", "Address", read), "")
	}

	out, err := run(func() (string, error) { return "192.168.1.5", nil })
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(out, "Node IP Address") && strings.Contains(out, "192.168.1.5"), out)

	_, err = run(func() (string, error) { return "", errors.New("simulated") })
	assert.ErrorContains(t, err, "simulated")
}
