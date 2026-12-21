package serve

import (
	"bytes"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func TestServeTakenPort(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	defer taken.Close()

	port := strconv.Itoa(taken.Addr().(*net.TCPAddr).Port)

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"current"}, "address already in use"},
		{[]string{"metrics", "--collectors", "workspace"}, "address already in use"},
		{[]string{"current", "--token", "abc"}, "accepts no arguments; pass a token as --token=<value>"},
		{[]string{"current", "--token="}, "token must be"},
		{[]string{"metrics", "--collectors", "workspace", "--token=file:"}, "requires a path"},
		{[]string{"metrics", "--collectors", "bogus,workspace"}, "address already in use"},
	} {
		testutil.ResetCommandFlags(ServeCmd)

		var out bytes.Buffer
		ServeCmd.SetOut(&out)
		ServeCmd.SetErr(&out)
		ServeCmd.SetArgs(append(c.args, "--bind", "127.0.0.1", "--port", port))

		err := ServeCmd.Execute()
		assert.ErrorContains(t, err, c.want, c.args)
		assert.Assert(t, !strings.Contains(err.Error()+out.String(), "abc"), c.args)
		assert.Assert(t, !strings.Contains(out.String(), "Serving"))
		assert.Equal(t, strings.Contains(out.String(), "Unknown collector 'bogus'"), strings.Contains(strings.Join(c.args, " "), "bogus"))
	}
}

func TestServeMcpRefuses(t *testing.T) {
	t.Setenv("WS__INTERNAL_ENV_REFERENCE", testutil.EnvFixture)

	taken, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	defer taken.Close()

	port := strconv.Itoa(taken.Addr().(*net.TCPAddr).Port)

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--port", port}, "address already in use"},
		{[]string{"--port", port, "--token", "abc"}, "accepts no arguments; pass a token as --token=<value>"},
		{[]string{"--port", port, "--token="}, "token must be"},
		{[]string{"--port", port, "--token=file:"}, "requires a path"},
		{[]string{"--stdio", "--token=abc"}, "[stdio token] were all set"},
		{[]string{"--stdio", "--port", port}, "[port stdio] were all set"},
		{[]string{"--bind", "0.0.0.0"}, "unknown flag: --bind"},
	} {
		testutil.ResetCommandFlags(ServeCmd)

		var out bytes.Buffer
		ServeCmd.SetOut(&out)
		ServeCmd.SetErr(&out)
		ServeCmd.SetArgs(append([]string{"mcp"}, c.args...))

		err := ServeCmd.Execute()
		assert.ErrorContains(t, err, c.want, c.args)
		assert.Assert(t, !strings.Contains(err.Error()+out.String(), "abc"), c.args)
		assert.Assert(t, !strings.Contains(out.String(), "Press Ctrl+C"), c.args)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServeAnnounces(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "token")
	assert.NilError(t, os.WriteFile(secret, []byte("s3cr3t\n"), 0o600))

	for _, c := range []struct {
		args   []string
		bearer string
	}{
		{args: []string{"current"}},
		{args: []string{"metrics", "--collectors", "workspace"}},
		{args: []string{"current", "--token"}},
		{args: []string{"metrics", "--collectors", "workspace", "--token=file:" + secret}, bearer: "s3cr3t"},
	} {
		out := &syncBuffer{}
		testutil.ResetCommandFlags(ServeCmd)
		ServeCmd.SetOut(out)
		ServeCmd.SetArgs(append(c.args, "--bind", "127.0.0.1", "--port", "0"))

		go func() { _ = ServeCmd.Execute() }()

		assert.Assert(t, poll(func() bool { return strings.Contains(out.String(), "Press Ctrl+C") }), out.String())

		text := testutil.StripAnsi(out.String())
		match := regexp.MustCompile(`(http://localhost:\d+)(\?token=[A-Z2-7]{26})?`).FindStringSubmatch(text)
		assert.Assert(t, match != nil, text)
		assert.Equal(t, match[2] != "", c.args[len(c.args)-1] == "--token", text)

		gated := strings.Contains(strings.Join(c.args, " "), "--token")
		assert.Equal(t, get(t, match[1], "") == http.StatusUnauthorized, gated, c.args)
		assert.Equal(t, get(t, match[0], c.bearer), http.StatusOK, c.args)
	}
}

func get(t *testing.T, url, bearer string) int {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	assert.NilError(t, err)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := http.DefaultClient.Do(req)
	assert.NilError(t, err)
	resp.Body.Close()

	return resp.StatusCode
}

func poll(cond func() bool) bool {
	for range 200 {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestServeShareConfinesAndEnds(t *testing.T) {
	root := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(root, "index.html"), []byte("home"), 0o644))
	assert.NilError(t, os.WriteFile(filepath.Join(root, ".env"), []byte("TOKEN=x"), 0o644))
	assert.NilError(t, os.Mkdir(filepath.Join(root, "empty"), 0o755))
	t.Chdir(root)

	server := testutil.ServeShares(t, true)

	out := &syncBuffer{}
	testutil.ResetCommandFlags(ServeCmd)
	ServeCmd.SetOut(out)
	ServeCmd.SetErr(out)
	ServeCmd.SetArgs([]string{"current", "--share", "--token", "--bind", "127.0.0.1", "--port", "0"})

	finished := make(chan error, 1)
	go func() { finished <- ServeCmd.Execute() }()

	assert.Assert(t, poll(func() bool { return strings.Contains(out.String(), "Press Ctrl+C") }), out.String())

	text := testutil.StripAnsi(out.String())
	local := regexp.MustCompile(`http://localhost:\d+`).FindString(text)
	assert.Assert(t, local != "", text)
	query := regexp.MustCompile(`\?token=[A-Z2-7]{26}`).FindString(text)
	assert.Assert(t, strings.Contains(text, local+query), text)
	assert.Assert(t, strings.Contains(text, ".ws.example"+query), text)
	assert.Equal(t, get(t, local+"/", ""), http.StatusUnauthorized)

	for path, status := range map[string]int{"/": http.StatusOK, "/.env": http.StatusNotFound, "/empty/": http.StatusNotFound} {
		assert.Equal(t, get(t, local+path+query, ""), status, path)
	}

	server.Unshare <- "the editor"

	select {
	case err := <-finished:
		assert.NilError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("serve current --share kept serving after the share ended")
	}

	assert.Assert(t, strings.Contains(testutil.StripAnsi(out.String()), "unshared by the editor"))

	_, err := http.Get(local + "/")
	assert.Assert(t, err != nil, "the listener is still open")
}

func TestServeShareRefused(t *testing.T) {
	t.Chdir(t.TempDir())
	testutil.ServeRefusal(t, http.StatusForbidden, "public ports are off; set WS_SERVER_PROXY_ALLOW_PUBLIC=true to allow them")

	testutil.ResetCommandFlags(ServeCmd)
	out := &syncBuffer{}
	ServeCmd.SetOut(out)
	ServeCmd.SetErr(out)
	ServeCmd.SetArgs([]string{"current", "--share", "--bind", "127.0.0.1", "--port", "0"})

	assert.ErrorContains(t, ServeCmd.Execute(), "WS_SERVER_PROXY_ALLOW_PUBLIC")
	assert.Assert(t, !strings.Contains(out.String(), "Press Ctrl+C"))
}
