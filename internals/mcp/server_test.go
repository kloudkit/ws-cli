package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kloudkit/ws-cli/internals/server"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gotest.tools/v3/assert"
)

type recorder struct {
	mu    sync.Mutex
	calls [][]string
}

func (r *recorder) run(_ context.Context, args []string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls = append(r.calls, args)

	return "ok", false
}

func (r *recorder) spawned() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.calls)
}

func connect(t *testing.T, settings Settings, runner Runner) *sdk.ClientSession {
	t.Helper()
	useReference(t, false)

	tools, _, err := BuildTools(syntheticTree(), settings)
	assert.NilError(t, err)

	serverSide, clientSide := sdk.NewInMemoryTransports()

	serverSession, err := NewServer("1.2.3", tools, runner, io.Discard).Connect(t.Context(), serverSide, nil)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), clientSide, nil)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	return session
}

func TestServerInMemory(t *testing.T) {
	t.Run("RejectedCallsSpawnNothing", func(t *testing.T) {
		spy := &recorder{}
		session := connect(t, Settings{}, spy.run)

		for arguments, want := range map[string]string{
			`{"follow":true}`:     `invalid arguments for logs: validating root: unexpected additional properties ["follow"]`,
			`{"tail":"5"}`:        `invalid arguments for logs: validating root: validating /properties/tail: type: 5 has type "string", want "integer"`,
			`{"args":["--help"]}`: `invalid arguments for logs: validating root: unexpected additional properties ["args"]`,
		} {
			result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "logs", Arguments: json.RawMessage(arguments)})
			assert.NilError(t, err)
			assert.Equal(t, result.Content[0].(*sdk.TextContent).Text, want)
			assert.Assert(t, result.IsError)
		}

		for _, name := range []string{"editor_open", "info_env", "editor_reap", "feature_store", "info"} {
			_, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: json.RawMessage(`{}`)})
			assert.ErrorContains(t, err, "unknown tool", name)
		}

		assert.Equal(t, len(spy.spawned()), 0)

		_, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "logs", Arguments: json.RawMessage(`{"tail":5}`)})
		assert.NilError(t, err)
		assert.DeepEqual(t, spy.spawned(), [][]string{{"logs", "--tail=5"}})
	})

	t.Run("NoToolsStillAnswers", func(t *testing.T) {
		session := connect(t, Settings{Tools: []string{"bogus"}}, (&recorder{}).run)

		result, err := session.ListTools(t.Context(), nil)
		assert.NilError(t, err)
		assert.Equal(t, len(result.Tools), 0)
	})

	t.Run("Hints", func(t *testing.T) {
		read, write := describe(Tool{Name: "show_env", Access: Read}).Annotations, describe(Tool{Name: "editor_open", Access: Write}).Annotations

		assert.Assert(t, read.ReadOnlyHint && read.DestructiveHint == nil)
		assert.Assert(t, !write.ReadOnlyHint && write.DestructiveHint != nil && *write.DestructiveHint)
	})
}

func serveHTTP(t *testing.T, token string) *httptest.Server {
	t.Helper()
	useReference(t, false)

	tools, _, err := BuildTools(syntheticTree(), Settings{})
	assert.NilError(t, err)

	site := httptest.NewServer(http.NewCrossOriginProtection().Handler(server.Gate(Handler(t.Context(), "1.2.3", tools, io.Discard), token)))
	t.Cleanup(site.Close)

	return site
}

type bearer string

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+string(b))

	return http.DefaultTransport.RoundTrip(req)
}

func connectHTTP(t *testing.T, url, token, protocol string) (*sdk.ClientSession, error) {
	t.Helper()

	transport := &sdk.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: bearer(token)}, MaxRetries: -1}

	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), transport, &sdk.ClientSessionOptions{ProtocolVersion: protocol})
	if err == nil {
		t.Cleanup(func() { _ = session.Close() })
	}

	return session, err
}

func listed(t *testing.T, session *sdk.ClientSession) []string {
	t.Helper()

	result, err := session.ListTools(t.Context(), nil)
	assert.NilError(t, err)

	var tools []string
	for _, tool := range result.Tools {
		tools = append(tools, tool.Name)
	}

	return tools
}

func TestServerOverHTTP(t *testing.T) {
	const token = "s3cr3t"

	open, gated := serveHTTP(t, ""), serveHTTP(t, token)
	want := listed(t, connect(t, Settings{}, (&recorder{}).run))

	t.Run("ListsWhatStdioLists", func(t *testing.T) {
		for _, site := range []*httptest.Server{open, gated} {
			session, err := connectHTTP(t, site.URL, token, "2025-11-25")
			assert.NilError(t, err)

			assert.Equal(t, session.InitializeResult().ProtocolVersion, "2025-11-25")
			assert.DeepEqual(t, listed(t, session), want)
		}
	})

	t.Run("FallsBackFrom20260728", func(t *testing.T) {
		status, body := post(t, open.URL, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, map[string]string{"MCP-Protocol-Version": "2026-07-28"})
		assert.Equal(t, status, http.StatusBadRequest)
		assert.Assert(t, strings.Contains(body, `"code":-32022`) && strings.Contains(body, `"2025-11-25"`), body)

		session, err := connectHTTP(t, open.URL, "", "2026-07-28")
		assert.NilError(t, err)

		assert.Equal(t, session.InitializeResult().ProtocolVersion, "2025-11-25")
		assert.DeepEqual(t, listed(t, session), want)
	})

	t.Run("RefusesWithoutTheToken", func(t *testing.T) {
		_, err := connectHTTP(t, gated.URL, "wrong", "2025-11-25")
		assert.ErrorContains(t, err, "Unauthorized")

		status, _ := post(t, gated.URL, initialize, nil)
		assert.Equal(t, status, http.StatusUnauthorized)
	})

	for name, c := range map[string]struct {
		header    map[string]string
		tokenless int
	}{
		"ForeignOrigin":  {map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		"CrossSiteFetch": {map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		"ForeignHost":    {map[string]string{"Host": "evil.example"}, http.StatusUnauthorized},
	} {
		t.Run("Forbids"+name, func(t *testing.T) {
			status, _ := post(t, open.URL, initialize, c.header)
			assert.Equal(t, status, http.StatusForbidden)

			status, _ = post(t, gated.URL, initialize, c.header)
			assert.Equal(t, status, c.tokenless)

			c.header["Authorization"] = "Bearer " + token
			status, _ = post(t, gated.URL, initialize, c.header)
			assert.Equal(t, status, http.StatusForbidden)
		})
	}
}

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`

func post(t *testing.T, url, body string, header map[string]string) (int, string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	assert.NilError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range header {
		req.Header.Set(key, value)
	}
	if host, ok := header["Host"]; ok {
		req.Host = host
	}

	resp, err := http.DefaultClient.Do(req)
	assert.NilError(t, err)
	defer resp.Body.Close()

	read, err := io.ReadAll(resp.Body)
	assert.NilError(t, err)

	return resp.StatusCode, string(read)
}
