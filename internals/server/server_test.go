package server

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestServeTakenPortPrintsNothing(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NilError(t, err)
	defer taken.Close()

	port := taken.Addr().(*net.TCPAddr).Port

	var out bytes.Buffer
	announced := false
	err = Serve(Config{Port: port, Bind: "127.0.0.1"}, http.NotFoundHandler(), &out, func(string) { announced = true })

	assert.ErrorContains(t, err, "address already in use")
	assert.Assert(t, !announced)
	assert.Equal(t, out.String(), "")
}

func TestServePrintsURLAfterBinding(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NilError(t, err)

	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)

	var out bytes.Buffer
	urls := make(chan string, 1)
	go serve(listener, http.NotFoundHandler(), &out, func(url string) { urls <- url })

	assert.Equal(t, <-urls, "http://localhost:"+port)

	resp, err := http.Get("http://127.0.0.1:" + port)
	assert.NilError(t, err)
	resp.Body.Close()
	listener.Close()

	assert.Assert(t, strings.HasPrefix(testutil.StripAnsi(out.String()), "\n  Press Ctrl+C to stop\n"))
}

func TestDisplayURL(t *testing.T) {
	tests := []struct {
		ip   string
		want string
	}{
		{"0.0.0.0", "http://localhost:8080"},
		{"::", "http://localhost:8080"},
		{"127.0.0.1", "http://localhost:8080"},
		{"10.1.2.3", "http://10.1.2.3:8080"},
	}

	for _, tt := range tests {
		got := DisplayURL(&net.TCPAddr{IP: net.ParseIP(tt.ip), Port: 8080})
		assert.Equal(t, got, tt.want)
	}
}

func TestAccessLogRecordsStatusAndSize(t *testing.T) {
	cases := []struct {
		handler      http.HandlerFunc
		status, size string
	}{
		{func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("hello")) }, "200", "5"},
		{func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) }, "404", "0"},
	}

	for _, c := range cases {
		var buffer bytes.Buffer
		req := httptest.NewRequest(http.MethodGet, "/healthz?token=secret", nil)
		req.RemoteAddr = "10.0.0.5:53124"

		accessLog(c.handler, &buffer).ServeHTTP(httptest.NewRecorder(), req)

		line := strings.TrimRight(testutil.StripAnsi(buffer.String()), "\n")
		assert.Assert(t, cmp.Regexp(`^\[.*?\]\s+info\s+`, line))
		assert.Assert(t, !strings.Contains(line, "secret"), line)
		assert.Assert(t, cmp.Regexp(`GET /healthz `+c.status+` \d+(\.\d+)?(ns|µs|ms|s) 10\.0\.0\.5:53124 `+c.size+`$`, line))
	}
}

func TestAccessLogLetsHandlersFlush(t *testing.T) {
	var flushed error
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flushed = http.NewResponseController(w).Flush()
	})

	recorder := httptest.NewRecorder()
	accessLog(handler, &bytes.Buffer{}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.NilError(t, flushed)
	assert.Assert(t, recorder.Flushed)
}

func TestResolveToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	write := func(name, contents string) string {
		file := filepath.Join(home, name)
		assert.NilError(t, os.WriteFile(file, []byte(contents), 0o600))
		return file
	}

	write("tok", "s3cr3t\n")
	blank, doubled := write("blank", "\n"), write("doubled", "tok\n\n")

	first, err := ResolveToken("auto")
	assert.NilError(t, err)
	second, err := ResolveToken("auto")
	assert.NilError(t, err)
	assert.Assert(t, cmp.Regexp(`^[A-Z2-7]{26}$`, first))
	assert.Assert(t, first != second)

	for value, want := range map[string]string{"abc.DEF_~+/-==": "abc.DEF_~+/-==", "file:~/tok": "s3cr3t"} {
		got, err := ResolveToken(value)
		assert.NilError(t, err, value)
		assert.Equal(t, got, want)
	}

	for _, value := range []string{"", "file:", "file:" + filepath.Join(home, "missing"), "a b", "to=k", "file:" + blank, "file:" + doubled} {
		_, err := ResolveToken(value)
		assert.Assert(t, err != nil, value)
	}
}

func TestGate(t *testing.T) {
	reached := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached++ })

	mux := http.NewServeMux()
	assert.Equal(t, Gate(mux, ""), http.Handler(mux))

	gate := Gate(handler, "T0ken")

	do := func(target string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		gate.ServeHTTP(rec, req)
		return rec
	}

	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		assert.Equal(t, do("/", map[string]string{"Authorization": scheme + " T0ken"}).Code, http.StatusOK, scheme)
	}

	for _, c := range []struct {
		target, header, value string
	}{
		{"/", "", ""},
		{"/", "Authorization", "Bearer wrong"},
		{"/", "Authorization", "Basic T0ken"},
		{"/", "Authorization", "Bearer T0k"},
		{"/?token=wrong", "Sec-Fetch-Mode", "navigate"},
	} {
		before := reached
		rec := do(c.target, map[string]string{c.header: c.value})
		assert.Equal(t, rec.Code, http.StatusUnauthorized, c.value)
		assert.Equal(t, rec.Header().Get("WWW-Authenticate"), "Bearer", c.value)
		assert.Equal(t, reached, before, c.value)
	}

	before := reached
	rec := do("/a%20b?x=1&token=T0ken", map[string]string{"Sec-Fetch-Mode": "navigate"})
	assert.Equal(t, rec.Code, http.StatusSeeOther)
	assert.Equal(t, rec.Header().Get("Location"), "/a%20b?x=1")
	assert.Equal(t, reached, before)

	reordered := do("/a%20b?b=1&a=2&x=%zz&token=T0ken", map[string]string{"Sec-Fetch-Mode": "navigate"})
	assert.Equal(t, reordered.Header().Get("Location"), "/a%20b?b=1&a=2&x=%zz")

	cookies := rec.Result().Cookies()
	assert.Equal(t, len(cookies), 1)
	session := cookies[0]
	assert.Assert(t, strings.HasPrefix(session.Name, "ws-serve-"))
	assert.Assert(t, session.HttpOnly)
	assert.Equal(t, session.SameSite, http.SameSiteLaxMode)
	assert.Equal(t, session.Path, "/")
	assert.Assert(t, session.Value != "T0ken")

	assert.Equal(t, do("/", nil, &http.Cookie{Name: session.Name, Value: session.Value}).Code, http.StatusOK)
	assert.Equal(t, do("/", nil, &http.Cookie{Name: session.Name, Value: "T0ken"}).Code, http.StatusUnauthorized)

	rec = do("/?token=T0ken", nil)
	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Header().Get("Location"), "")
	assert.Equal(t, rec.Result().Cookies()[0].Name, session.Name)

	other := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?token=T0ken", nil)
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	Gate(handler, "T0ken").ServeHTTP(other, req)
	assert.Assert(t, other.Result().Cookies()[0].Name != session.Name)

	gate = Gate(handler, "T0ken")
	assert.Equal(t, do("/", nil, &http.Cookie{Name: session.Name, Value: session.Value}).Code, http.StatusUnauthorized)
}
