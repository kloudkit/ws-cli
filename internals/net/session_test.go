package net_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/net"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func TestSessionSocketPath(t *testing.T) {
	absent := config.DefaultRuntimePath
	runtimeDir := t.TempDir()

	cases := []struct {
		name    string
		runtime string
		home    string
		xdg     string
		want    string
	}{
		{"home default", absent, "/home/kloud", "", "/home/kloud/.local/share/ws-server/session.sock"},
		{"absolute xdg", absent, "/home/kloud", "/data", "/data/ws-server/session.sock"},
		{"relative xdg falls back", absent, "/home/kloud", "rel/share", "/home/kloud/.local/share/ws-server/session.sock"},
		{"runtime directory wins", runtimeDir, "/home/kloud", "/data", filepath.Join(runtimeDir, "session.sock")},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOME", c.home)
			t.Setenv("XDG_DATA_HOME", c.xdg)
			t.Cleanup(func() { config.DefaultRuntimePath = absent })
			config.DefaultRuntimePath = c.runtime

			assert.Equal(t, net.SessionSocketPath(), c.want)
		})
	}
}

func TestSendResolvesViaRegistry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("VSCODE_IPC_HOOK_CLI", "")

	pipe := filepath.Join(home, "pipe.sock")

	var resolvedFilePath string
	assert.NilError(t, os.MkdirAll(filepath.Dir(net.SessionSocketPath()), 0o755))

	testutil.ServeUnix(t, net.SessionSocketPath(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, r.URL.Path, "/session")
		resolvedFilePath = r.URL.Query().Get("filePath")
		_ = json.NewEncoder(w).Encode(map[string]string{"socketPath": pipe})
	}))

	var gotType string
	testutil.ServeUnix(t, pipe, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var envelope map[string]any
		_ = json.Unmarshal(body, &envelope)
		gotType, _ = envelope["type"].(string)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	got, err := net.Call[map[string]bool]("/workspace/a.go", "editorList", nil, net.AnswerWait, "the reply")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, map[string]bool{"ok": true})
	assert.Equal(t, resolvedFilePath, "/workspace/a.go")
	assert.Equal(t, gotType, "editorList")
}

func TestSendPrefersHook(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	pipe := filepath.Join(t.TempDir(), "hook.sock")
	t.Setenv("VSCODE_IPC_HOOK_CLI", pipe)

	testutil.ServeUnix(t, pipe, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("[]"))
	}))

	assert.NilError(t, net.Send("", "editorList", nil, net.AnswerWait))
}

func TestSendNoEditorIsFriendly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("VSCODE_IPC_HOOK_CLI", "")

	assert.ErrorContains(t, net.Send("", "editorList", nil, net.AnswerWait), "workspace editor")
}

func TestCallReadsEveryAnswerShape(t *testing.T) {
	for body, want := range map[string]string{"": "", "null": "", ` "text"`: "text"} {
		testutil.StartIPC(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) }))

		got, err := net.Call[string]("", "clipboardRead", nil, net.AnswerWait, "the clipboard")
		assert.NilError(t, err)
		assert.Equal(t, got, want)
	}

	testutil.StartIPC(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "{") }))

	_, err := net.Call[string]("", "clipboardRead", nil, net.AnswerWait, "the clipboard")
	assert.ErrorContains(t, err, "cannot read the clipboard")
}
