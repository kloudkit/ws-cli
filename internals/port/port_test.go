package port_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/kloudkit/ws-cli/internals/port"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

const procNetTCP = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F40 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1 1 0000000000000000 100 0 0 10 0
   1: 00000000:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 2 1 0000000000000000 100 0 0 10 0
   2: 0100007F:1F40 0100007F:D431 01 00000000:00000000 00:00000000 00000000  1000        0 3 1 0000000000000000 20 4 30 10 -1
`

const procNetTCP6 = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:1F40 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 4 1 0000000000000000 100 0 0 10 0
   1: 00000000000000000000000001000000:0BB8 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 5 1 0000000000000000 100 0 0 10 0
`

func writeFile(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o644))

	return path
}

func fakeEditor(t *testing.T, serverPort int, processes map[string]string, sockets map[string][]string) {
	t.Helper()

	procDir, procDirBefore, editorPortBefore := t.TempDir(), port.ProcDir, port.EditorPort
	port.ProcDir, port.EditorPort = procDir, func() int { return serverPort }
	t.Cleanup(func() { port.ProcDir, port.EditorPort = procDirBefore, editorPortBefore })

	for pid, exe := range processes {
		fd := filepath.Join(procDir, pid, "fd")
		assert.NilError(t, os.MkdirAll(fd, 0o755))
		assert.NilError(t, os.Symlink(exe, filepath.Join(procDir, pid, "exe")))

		for i, inode := range sockets[pid] {
			assert.NilError(t, os.Symlink("socket:["+inode+"]", filepath.Join(fd, strconv.Itoa(i+3))))
		}
	}
}

func TestListenersReadsOnlyListeningSocketsFromBothTables(t *testing.T) {
	fakeEditor(t, 0, nil, nil)

	listeners, err := port.Listeners(writeFile(t, "tcp", procNetTCP), writeFile(t, "tcp6", procNetTCP6))

	assert.NilError(t, err)
	assert.DeepEqual(t, listeners, []port.Listener{
		{Port: 3000, Addresses: []string{"::1"}},
		{Port: 8000, Addresses: []string{"127.0.0.1", "::"}},
		{Port: 8080, Addresses: []string{"0.0.0.0"}},
	})
}

func TestListenersMarksTheEditorsOwnPorts(t *testing.T) {
	fakeEditor(t, 8080, map[string]string{
		"100": port.EditorDir + "/vscode/node",
		"200": "/usr/bin/node",
		"300": port.EditorDir + "-other/node",
	}, map[string][]string{
		"100": {"5", "4"},
		"200": {"1"},
		"300": {"2"},
	})
	assert.NilError(t, os.MkdirAll(filepath.Join(port.ProcDir, "self"), 0o755))

	listeners, err := port.Listeners(writeFile(t, "tcp", procNetTCP), writeFile(t, "tcp6", procNetTCP6))

	assert.NilError(t, err)
	assert.DeepEqual(t, listeners, []port.Listener{
		{Port: 3000, Addresses: []string{"::1"}, Editor: true},
		{Port: 8000, Addresses: []string{"127.0.0.1", "::"}},
		{Port: 8080, Addresses: []string{"0.0.0.0"}, Editor: true},
	})
}

func TestListenersTellsTheEditorBySocketsWhenTheServerPortIsUnknown(t *testing.T) {
	fakeEditor(t, 0, map[string]string{"100": port.EditorDir + "/server/node", "200": "/usr/bin/python3"}, map[string][]string{"100": {"2"}, "200": {"5"}})

	listeners, err := port.Listeners(writeFile(t, "tcp", procNetTCP), writeFile(t, "tcp6", procNetTCP6))

	assert.NilError(t, err)
	assert.DeepEqual(t, listeners, []port.Listener{
		{Port: 3000, Addresses: []string{"::1"}},
		{Port: 8000, Addresses: []string{"127.0.0.1", "::"}},
		{Port: 8080, Addresses: []string{"0.0.0.0"}, Editor: true},
	})
}

func TestListenersFailsWhenNoTableIsReadable(t *testing.T) {
	_, err := port.Listeners(filepath.Join(t.TempDir(), "missing"))

	assert.ErrorContains(t, err, "/proc/net/tcp")
}

func TestParsePort(t *testing.T) {
	for _, raw := range []string{"0", "65536", "http", "-1", ""} {
		_, err := port.ParsePort(raw)
		assert.ErrorContains(t, err, "invalid port", raw)
	}

	number, err := port.ParsePort("8000")
	assert.NilError(t, err)
	assert.Equal(t, number, 8000)
}

func TestHoldAnnouncesTheURLsAndReleasesWhenStopped(t *testing.T) {
	server := testutil.ServeShares(t, true)
	ctx, cancel := context.WithCancel(context.Background())

	var announced port.Event
	by, err := port.Hold(ctx, 8000, func(shared port.Event) {
		announced = shared
		cancel()
	})

	assert.NilError(t, err)
	assert.Equal(t, by, "")
	assert.DeepEqual(t, announced.URLs, []string{"https://8000.ws.example"})
	assert.Equal(t, announced.LoginRequired, true)
	assert.DeepEqual(t, server.Body(), map[string]any{
		"port":   float64(8000),
		"source": map[string]any{"kind": "cli", "pid": float64(os.Getpid())},
	})

	select {
	case <-server.Released:
	case <-time.After(3 * time.Second):
		t.Fatal("the holder never closed its request")
	}
}

func TestHoldPassesARefusalThrough(t *testing.T) {
	for name, refusal := range map[string]string{
		"off":    "public ports are off; set WS_SERVER_PROXY_ALLOW_PUBLIC=true to allow them",
		"domain": "public ports need a proxy domain; set WS_SERVER_PROXY_DOMAIN",
		"own":    "port 8080 is the workspace server's own port and cannot be shared",
	} {
		t.Run(name, func(t *testing.T) {
			testutil.ServeRefusal(t, http.StatusForbidden, refusal)

			_, err := port.Hold(context.Background(), 8000, func(port.Event) { t.Fatal("announced a refused share") })

			assert.Error(t, err, refusal)
		})
	}
}

func TestAnOldServerNeedsANewerImage(t *testing.T) {
	testutil.ServeRefusal(t, http.StatusNotFound, "not found")

	_, holdErr := port.Hold(context.Background(), 8000, func(port.Event) {})
	_, listErr := port.List()
	unshareErr := port.Unshare(8000)

	for _, err := range []error{holdErr, listErr, unshareErr} {
		assert.ErrorContains(t, err, "needs a newer workspace image")
	}
}

func TestListReturnsNothingFromAMistypedAnswer(t *testing.T) {
	testutil.ServeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"enabled":true,"loginRequired":true,"shares":"not a list"}`)
	}))

	listing, err := port.List()

	assert.ErrorContains(t, err, "error reading the public ports")
	assert.DeepEqual(t, listing, port.Listing{})
}

func TestNoServerSaysSo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")

	_, err := port.List()

	assert.ErrorContains(t, err, "cannot reach the workspace server")
}

func TestUnshareSendsThePortAndThisProcess(t *testing.T) {
	var body map[string]any
	testutil.ServeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, r.URL.Path, "/ports/unshare")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))

	assert.NilError(t, port.Unshare(8000))
	assert.Equal(t, body["port"], float64(8000))
	assert.DeepEqual(t, body["source"], map[string]any{"kind": "cli", "pid": float64(os.Getpid())})
}

func TestTabAndClearUseTheEditorVerbs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var types []string
	testutil.StartIPC(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var envelope map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &envelope)
		types = append(types, envelope["type"].(string))

		if envelope["type"] == "portList" {
			_, _ = io.WriteString(w, `[{"port":8000,"privacy":"public","forwarded":true,"running":false}]`)
			return
		}
		_, _ = io.WriteString(w, `{"closed":[8000]}`)
	}))

	tab, err := port.Tab()
	assert.NilError(t, err)
	assert.Equal(t, tab[0].Privacy, "public")
	assert.Equal(t, *tab[0].Running, false)

	cleared, err := port.Clear()
	assert.NilError(t, err)
	assert.DeepEqual(t, cleared.Closed, []int{8000})
	assert.DeepEqual(t, types, []string{"portList", "portClear"})
}

func streamingServer(t *testing.T, lines string, abort bool) {
	t.Helper()

	testutil.ServeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/x-ndjson")
		_, _ = io.WriteString(w, lines)
		w.(http.Flusher).Flush()

		if abort {
			panic(http.ErrAbortHandler)
		}
	}))
}

const sharedEvent = `{"event":"shared","port":8000,"access":"public","source":{"kind":"cli","pid":1},"urls":["https://8000.ws.example"],"loginRequired":true}`

func TestHoldEndOfStream(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines string
		abort bool
		by    string
		err   string
	}{
		{name: "before the share, clean", lines: `{"event":"sha`, err: "8000"},
		{name: "before the share, cut", lines: `{"event":"sha`, abort: true, err: "8000"},
		{name: "after the share, clean", lines: sharedEvent + "\n", by: "the workspace server"},
		{name: "after the share, cut", lines: sharedEvent + "\n", abort: true, by: "the workspace server"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			streamingServer(t, tc.lines, tc.abort)

			announced := false
			by, err := port.Hold(context.Background(), 8000, func(port.Event) { announced = true })

			if tc.err != "" {
				assert.ErrorContains(t, err, tc.err)
			} else {
				assert.NilError(t, err)
			}
			assert.Equal(t, announced, tc.err == "")
			assert.Equal(t, by, tc.by)
		})
	}
}
