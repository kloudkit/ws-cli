package testutil

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/kloudkit/ws-cli/internals/config"
	wsnet "github.com/kloudkit/ws-cli/internals/net"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gotest.tools/v3/assert"
)

func StripAnsi(s string) string {
	return ansi.Strip(s)
}

func ResetCommandFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		flag.Value.Set(flag.DefValue)
		flag.Changed = false
	})

	for _, c := range cmd.Commands() {
		ResetCommandFlags(c)
	}
}

func StartIPC(t *testing.T, handler http.Handler) {
	t.Helper()

	socket := filepath.Join(t.TempDir(), "pipe.sock")
	t.Setenv("VSCODE_IPC_HOOK_CLI", socket)
	ServeUnix(t, socket, handler)
}

func ServeUnix(t *testing.T, socket string, handler http.Handler) {
	t.Helper()

	listener, err := net.Listen("unix", socket)
	assert.NilError(t, err)

	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })
}

func ServeSession(t *testing.T, handler http.Handler) {
	t.Helper()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("VSCODE_IPC_HOOK_CLI", "")

	socket := wsnet.SessionSocketPath()
	assert.NilError(t, os.MkdirAll(filepath.Dir(socket), 0o755))
	ServeUnix(t, socket, handler)
}

type ShareServer struct {
	Unshare  chan string
	Released chan struct{}

	mu   sync.Mutex
	body map[string]any
}

func (s *ShareServer) Body() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.body
}

func ServeShares(t *testing.T, loginRequired bool) *ShareServer {
	t.Helper()

	server := &ShareServer{Unshare: make(chan string, 1), Released: make(chan struct{})}

	ServeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/ports/share" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"not found"}`)
			return
		}

		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)

		server.mu.Lock()
		server.body = body
		server.mu.Unlock()

		port, _ := body["port"].(float64)
		w.Header().Set("content-type", "application/x-ndjson")
		_, _ = fmt.Fprintf(w, `{"event":"shared","port":%[1]d,"access":"public","source":{"kind":"cli","pid":1},"urls":["https://%[1]d.ws.example"],"loginRequired":%[2]t}`+"\n", int(port), loginRequired)
		w.(http.Flusher).Flush()

		select {
		case by := <-server.Unshare:
			_, _ = fmt.Fprintf(w, `{"event":"unshared","port":%d,"by":%q}`+"\n", int(port), by)
		case <-r.Context().Done():
			close(server.Released)
		}
	}))

	return server
}

func ServeRefusal(t *testing.T, status int, message string) {
	t.Helper()

	ServeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := json.Marshal(map[string]string{"error": message})
		w.WriteHeader(status)
		_, _ = w.Write(raw)
	}))
}

var EnvFixture = func() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", "env.json")
}()

func UseEnvFixture(t *testing.T) {
	t.Helper()
	t.Setenv("WS__INTERNAL_ENV_REFERENCE", EnvFixture)
}

func EnvFixtureWithout(t *testing.T, group string) string {
	t.Helper()

	data, err := os.ReadFile(EnvFixture)
	assert.NilError(t, err)

	var reference map[string]map[string]any
	assert.NilError(t, json.Unmarshal(data, &reference))
	delete(reference["envs"], group)

	data, err = json.Marshal(reference)
	assert.NilError(t, err)

	path := filepath.Join(t.TempDir(), "env.json")
	assert.NilError(t, os.WriteFile(path, data, 0o644))

	return path
}

func FakeWorkspace(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	manifest := filepath.Join(dir, "manifest.json")
	assert.NilError(t, os.WriteFile(manifest, []byte(`{"version":"0.0.0"}`), 0o644))

	previous := config.DefaultManifestPath
	config.DefaultManifestPath = manifest
	t.Cleanup(func() { config.DefaultManifestPath = previous })
	UseEnvFixture(t)
}

func FakeCommand(t *testing.T, name, script string) {
	t.Helper()

	dir := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
