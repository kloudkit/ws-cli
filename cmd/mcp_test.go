package cmd_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kloudkit/ws-cli/cmd"
	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/kloudkit/ws-cli/internals/testutil"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"gotest.tools/v3/assert"
)

func (w *workspace) server(extraEnv ...string) *exec.Cmd {
	command := w.command("serve", "mcp", "--stdio")
	command.Env = append(command.Env, extraEnv...)

	return command
}

func (w *workspace) connect(t *testing.T, protocol string, extraEnv ...string) *sdk.ClientSession {
	t.Helper()

	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: w.server(extraEnv...)}, &sdk.ClientSessionOptions{ProtocolVersion: protocol})
	assert.NilError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	return session
}

func listTools(t *testing.T, session *sdk.ClientSession) map[string]*sdk.Tool {
	t.Helper()

	result, err := session.ListTools(t.Context(), nil)
	assert.NilError(t, err)

	tools := map[string]*sdk.Tool{}
	for _, tool := range result.Tools {
		tools[tool.Name] = tool
	}

	return tools
}

func callTool(t *testing.T, session *sdk.ClientSession, name string, arguments any) (string, bool) {
	t.Helper()

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
	assert.NilError(t, err, name)
	assert.Equal(t, len(result.Content), 1, name)

	return result.Content[0].(*sdk.TextContent).Text, result.IsError
}

func properties(t *testing.T, tool *sdk.Tool) []string {
	t.Helper()

	schema, ok := tool.InputSchema.(map[string]any)
	assert.Assert(t, ok, tool.Name)
	assert.Equal(t, schema["type"], "object", tool.Name)
	assert.Equal(t, schema["additionalProperties"], false, tool.Name)

	declared, _ := schema["properties"].(map[string]any)

	return slices.Sorted(maps.Keys(declared))
}

func annotatedTools(t *testing.T, c *cobra.Command) int {
	t.Helper()

	_, annotated := mcp.SpecOf(c)

	count := 0
	if annotated && c.Runnable() && !c.Hidden {
		count = 1
	}

	for _, child := range c.Commands() {
		count += annotatedTools(t, child)
	}

	return count
}

func TestMcpToolsNeverLeakSecrets(t *testing.T) {
	ws := installWorkspace(t)

	canaries := map[string]string{
		"auth.password": "canary-from-the-environment",
		"auth.token":    "canary-from-a-file-reference",
		"auth.key":      "canary-from-the-convention-path",
	}

	const storeCanary = "canary-from-a-store-url"

	tokenFile := filepath.Join(ws.dir, "token")
	assert.NilError(t, os.WriteFile(tokenFile, []byte(canaries["auth.token"]+"\n"), 0o600))

	secrets := filepath.Join(ws.dir, "secrets")
	assert.NilError(t, os.MkdirAll(filepath.Join(secrets, "auth"), 0o700))
	assert.NilError(t, os.WriteFile(filepath.Join(secrets, "auth", "key"), []byte(canaries["auth.key"]+"\n"), 0o600))

	session := ws.connect(t, "",
		"WS_AI_MCP_ALLOW_WRITE=true",
		"WS_FEATURES_STORES=oci://user:"+storeCanary+"@127.0.0.1:1/kloudkit",
		"WS_SERVER_ROOT="+ws.dir,
		"WS_AUTH_PASSWORD="+canaries["auth.password"],
		"WS_AUTH_TOKEN=file:"+tokenFile,
		"WS__INTERNAL_SECRETS_ROOT="+secrets,
		"CLICOLOR_FORCE=1",
		"WS__INTERNAL_FORCE_COLOR=1",
	)

	assertClean := func(t *testing.T, text string) {
		t.Helper()

		for _, canary := range canaries {
			assert.Assert(t, !strings.Contains(text, canary), "secret value in %q", text)
		}
		assert.Assert(t, !strings.Contains(text, storeCanary), "store credential in %q", text)

		assert.Assert(t, !strings.Contains(text, "\x1b"), "escape in %q", text)
	}

	tools := listTools(t, session)
	assert.Equal(t, len(tools), annotatedTools(t, cmd.RootCmd()))

	for name, tool := range tools {
		t.Run(name, func(t *testing.T) {
			arguments := map[string]any{}
			if slices.Contains(properties(t, tool), "args") {
				arguments["args"] = []string{"x"}
			}

			text, _ := callTool(t, session, name, arguments)
			assertClean(t, text)

			if !slices.Contains(properties(t, tool), "json") {
				assert.Assert(t, name == "logs" || !tool.Annotations.ReadOnlyHint, "%s has no json parameter", name)
				return
			}

			if name == "config_show" {
				arguments["args"] = []string{"auth.password"}
			}
			if name == "info_path_log" {
				arguments["args"] = []string{"main"}
			}

			arguments["json"] = true
			text, failed := callTool(t, session, name, arguments)
			assertClean(t, text)
			assert.Assert(t, failed || json.Valid([]byte(text)), text)
			assert.Assert(t, !failed || !slices.Contains([]string{"config_show", "info_metrics", "info_path_log", "info_uptime", "info_version", "port_list", "seed_list", "template_list"}, name), text)
		})
	}

	for key := range canaries {
		t.Run(key, func(t *testing.T) {
			text, failed := callTool(t, session, "config_show", map[string]any{"args": []string{key}})

			assertClean(t, text)
			assert.Assert(t, !failed, text)
			assert.Assert(t, strings.Contains(text, key), text)
			assert.Assert(t, strings.Contains(text, "<redacted>"), text)
		})
	}

	t.Run("UnreadableSecretFile", func(t *testing.T) {
		broken := ws.connect(t, "", "WS_AUTH_TOKEN=file:"+filepath.Join(ws.dir, "missing"), "WS_AUTH_PASSWORD="+canaries["auth.password"])

		text, failed := callTool(t, broken, "config_show", map[string]any{"args": []string{"auth.token"}})

		assertClean(t, text)
		assert.Assert(t, failed, text)
		assert.Assert(t, strings.Contains(text, "missing"), text)
	})

	t.Run("ValueModeIsNotReachable", func(t *testing.T) {
		for _, arguments := range []map[string]any{
			{"args": []string{"auth.password"}, "value": true},
			{"args": []string{"--value", "auth.password"}},
			{"args": []string{"auth.password", "--value"}},
		} {
			text, failed := callTool(t, session, "config_show", arguments)

			assertClean(t, text)
			assert.Assert(t, failed, text)
		}
	})
}

type frame struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int            `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

type stdioServer struct {
	command *exec.Cmd
	stdin   io.WriteCloser
	lines   *bufio.Scanner
	stderr  bytes.Buffer
	frames  map[int]frame
}

func (w *workspace) start(t *testing.T, extraEnv ...string) *stdioServer {
	t.Helper()

	server := &stdioServer{command: w.server(extraEnv...), frames: map[int]frame{}}
	server.command.Stderr = &server.stderr

	stdin, err := server.command.StdinPipe()
	assert.NilError(t, err)
	stdout, err := server.command.StdoutPipe()
	assert.NilError(t, err)
	assert.NilError(t, server.command.Start())

	watchdog := time.AfterFunc(time.Minute, func() { _ = server.command.Process.Kill() })
	t.Cleanup(func() { watchdog.Stop() })

	server.stdin = stdin
	server.lines = bufio.NewScanner(stdout)
	server.lines.Buffer(nil, 1<<20)

	return server
}

func (s *stdioServer) send(t *testing.T, requests ...string) {
	t.Helper()

	_, err := fmt.Fprintln(s.stdin, strings.Join(requests, "\n"))
	assert.NilError(t, err)
}

func (s *stdioServer) read(t *testing.T, until int) {
	t.Helper()

	for (until == 0 || len(s.frames) < until) && s.lines.Scan() {
		var decoded frame
		assert.NilError(t, json.Unmarshal(s.lines.Bytes(), &decoded), "not a frame: %q", s.lines.Text())
		assert.Equal(t, decoded.JSONRPC, "2.0", s.lines.Text())
		assert.Assert(t, decoded.ID != nil, s.lines.Text())

		s.frames[*decoded.ID] = decoded
	}

	assert.NilError(t, s.lines.Err())
}

func (s *stdioServer) wait(t *testing.T) error {
	t.Helper()
	s.read(t, 0)

	return s.command.Wait()
}

const (
	initializeFrame  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`
	initializedFrame = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	listFrame        = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

func TestServeMcpOverStdio(t *testing.T) {
	ws := installWorkspace(t)

	t.Run("EveryStdoutLineIsAFrame", func(t *testing.T) {
		server := ws.start(t, "WS_AI_MCP_ALLOW_WRITE=true", "WS_AI_MCP_TOOLS=config template")

		server.send(t, initializeFrame, initializedFrame, listFrame,
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"config_show","arguments":{"args":["server.port"]}}}`,
			`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"template_show","arguments":{"args":["nope"]}}}`,
		)
		server.read(t, 4)
		assert.NilError(t, server.stdin.Close())
		assert.NilError(t, server.wait(t), server.stderr.String())

		frames := server.frames
		assert.Equal(t, len(frames), 4, server.stderr.String())

		var initialized struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		}
		assert.NilError(t, json.Unmarshal(frames[1].Result, &initialized))
		assert.Equal(t, initialized.ProtocolVersion, "2025-11-25")
		assert.Equal(t, initialized.ServerInfo.Name, "ws-cli")
		assert.Equal(t, initialized.ServerInfo.Version, cmd.RootCmd().Version)
		assert.Assert(t, initialized.ServerInfo.Version != "")

		assert.Assert(t, strings.Contains(string(frames[2].Result), `"name":"config_show"`), string(frames[2].Result))

		value := string(frames[3].Result)
		assert.Assert(t, strings.Contains(value, "8080") && !strings.Contains(value, "isError"), value)

		missing := string(frames[4].Result)
		assert.Assert(t, strings.Contains(missing, `"isError":true`) && strings.Contains(missing, "Template [nope] not found"), missing)

		for _, want := range []string{"MCP Server", "Transport  stdio", fmt.Sprintf("Tools      %d (read and write)", strings.Count(string(frames[2].Result), `"inputSchema"`)), "Filter     config, template", "Press Ctrl+C to stop", "info  config_show ok ", "info  template_show failed "} {
			assert.Assert(t, strings.Contains(server.stderr.String(), want), "%q is not in %s", want, server.stderr.String())
		}
	})

	t.Run("SettingsShapeTheList", func(t *testing.T) {
		session := ws.connect(t, "", "WS_AI_MCP_ALLOW_WRITE=true", "WS_AI_MCP_TOOLS= info  editor_open ")

		assert.DeepEqual(t, slices.Sorted(maps.Keys(listTools(t, session))), []string{"editor_open", "info_extensions", "info_ip_internal", "info_ip_node", "info_metrics", "info_path_home", "info_path_log", "info_path_vscode_settings", "info_uptime", "info_version"})
	})

	t.Run("WarnsOnStderrOnly", func(t *testing.T) {
		cases := map[string]struct {
			env  []string
			want []string
		}{
			"UnparsableToggle": {
				[]string{"WS_AI_MCP_ALLOW_WRITE=maybe"},
				[]string{"Ignoring [WS_AI_MCP_ALLOW_WRITE], write tools stay off:"},
			},
			"UndeclaredVariables": {
				[]string{"WS__INTERNAL_ENV_REFERENCE=" + testutil.EnvFixtureWithout(t, "ai"), "WS_AI_MCP_ALLOW_WRITE=true", "WS_AI_MCP_TOOLS=info"},
				[]string{"Ignoring [WS_AI_MCP_ALLOW_WRITE]: it is not declared in this workspace", "Ignoring [WS_AI_MCP_TOOLS]: it is not declared in this workspace"},
			},
			"UnmatchedEntry": {
				[]string{"WS_AI_MCP_TOOLS=bogus info editor_open"},
				[]string{"Ignoring [WS_AI_MCP_TOOLS] entry [bogus]: it names no tool or group"},
			},
		}

		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				server := ws.start(t, tc.env...)

				server.send(t, initializeFrame, initializedFrame, listFrame)
				server.read(t, 2)
				assert.NilError(t, server.stdin.Close())
				assert.NilError(t, server.wait(t), server.stderr.String())

				for _, want := range tc.want {
					assert.Assert(t, strings.Contains(server.stderr.String(), want), server.stderr.String())
				}

				assert.Equal(t, strings.Count(server.stderr.String(), "Ignoring"), len(tc.want), server.stderr.String())
				assert.Assert(t, !strings.Contains(string(server.frames[2].Result), "Ignoring"))
				assert.Assert(t, strings.Contains(string(server.frames[2].Result), `"name":"info_version"`))
			})
		}
	})

	for name, sent := range map[string]syscall.Signal{"SIGTERM": syscall.SIGTERM, "SIGINT": syscall.SIGINT, "SIGHUP": syscall.SIGHUP} {
		t.Run("StopsOn"+name, func(t *testing.T) {
			server := ws.start(t)

			server.send(t, initializeFrame)
			server.read(t, 1)
			assert.NilError(t, server.command.Process.Signal(sent))

			assert.NilError(t, server.wait(t), server.stderr.String())
			assert.Assert(t, strings.HasSuffix(server.stderr.String(), "(read-only)\n\n  Press Ctrl+C to stop\n"), server.stderr.String())
		})
	}

	t.Run("SignalCancelsARunningCall", func(t *testing.T) {
		store, err := net.Listen("tcp", "127.0.0.1:0")
		assert.NilError(t, err)
		defer store.Close()

		reached := make(chan net.Conn, 8)
		go func() {
			for {
				conn, err := store.Accept()
				if err != nil {
					return
				}

				reached <- conn
			}
		}()

		server := ws.start(t, "WS_FEATURES_STORES=oci://"+store.Addr().String()+"/kloudkit")
		server.send(t, initializeFrame, initializedFrame, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"feature_stores","arguments":{}}}`)
		server.read(t, 1)

		select {
		case conn := <-reached:
			defer conn.Close()
		case <-time.After(30 * time.Second):
			t.Fatal("the feature_stores call never reached the store")
		}

		start := time.Now()
		assert.NilError(t, server.command.Process.Signal(syscall.SIGTERM))
		assert.NilError(t, server.wait(t), server.stderr.String())
		assert.Assert(t, time.Since(start) < 3*time.Second, "took %s", time.Since(start))
	})

	for _, protocol := range []string{"2025-11-25", "2026-07-28"} {
		t.Run("Protocol"+protocol, func(t *testing.T) {
			session := ws.connect(t, protocol)

			assert.Equal(t, session.InitializeResult().ProtocolVersion, protocol)
			assert.Assert(t, listTools(t, session)["info_path_home"] != nil)

			text, failed := callTool(t, session, "info_path_home", map[string]any{})
			assert.Assert(t, strings.Contains(text, "/workspace"), text)
			assert.Assert(t, !failed)
		})
	}
}

type httpServer struct {
	command *exec.Cmd
	url     string
	out     string
}

func (w *workspace) serve(t *testing.T, args ...string) *httpServer {
	t.Helper()

	command := w.command(append([]string{"serve", "mcp", "--port", "0"}, args...)...)
	stdout, err := command.StdoutPipe()
	assert.NilError(t, err)
	assert.NilError(t, command.Start())

	watchdog := time.AfterFunc(time.Minute, func() { _ = command.Process.Kill() })
	t.Cleanup(func() {
		watchdog.Stop()
		_ = command.Process.Kill()
		_ = command.Wait()
	})

	var out strings.Builder
	for lines := bufio.NewScanner(stdout); lines.Scan(); {
		out.WriteString(lines.Text() + "\n")
		if strings.Contains(lines.Text(), "Press Ctrl+C") {
			break
		}
	}
	go func() { _, _ = io.Copy(io.Discard, stdout) }()

	match := regexp.MustCompile(`URL +(http://127\.0\.0\.1:\d+\S*)`).FindStringSubmatch(out.String())
	assert.Assert(t, match != nil, out.String())

	return &httpServer{command: command, url: match[1], out: out.String()}
}

type bearer string

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+string(b))

	return http.DefaultTransport.RoundTrip(req)
}

func (s *httpServer) connect(t *testing.T, token string) *sdk.ClientSession {
	t.Helper()

	transport := &sdk.StreamableClientTransport{Endpoint: s.url, HTTPClient: &http.Client{Transport: bearer(token)}, MaxRetries: -1}

	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), transport, nil)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	return session
}

func (s *httpServer) request(t *testing.T, method, body string, header map[string]string) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, s.url, strings.NewReader(body))
	assert.NilError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range header {
		req.Header.Set(key, value)
	}

	resp, err := http.DefaultClient.Do(req)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })

	return resp
}

func TestServeMcpOverHTTP(t *testing.T) {
	ws := installWorkspace(t)

	secret := filepath.Join(ws.dir, "mcp-token")
	assert.NilError(t, os.WriteFile(secret, []byte("s3cr3t\n"), 0o600))

	server := ws.serve(t, "--token=file:"+secret)

	t.Run("ListensOnLoopbackOnly", func(t *testing.T) {
		for _, want := range []string{"MCP Server", "Transport  http", "URL        http://127.0.0.1:", "Tools      ", "(read-only)"} {
			assert.Assert(t, strings.Contains(server.out, want), "%q is not in %s", want, server.out)
		}
		assert.Assert(t, !strings.Contains(server.out, "s3cr3t"), server.out)

		port := strings.TrimPrefix(server.url, "http://127.0.0.1:")
		addrs, err := net.InterfaceAddrs()
		assert.NilError(t, err)
		for _, addr := range addrs {
			if ip, ok := addr.(*net.IPNet); ok && !ip.IP.IsLoopback() && ip.IP.To4() != nil {
				_, err := net.DialTimeout("tcp", net.JoinHostPort(ip.IP.String(), port), time.Second)
				assert.Assert(t, err != nil, "reachable on %s", ip.IP)
			}
		}
	})

	t.Run("RefusesWithoutTheToken", func(t *testing.T) {
		resp := server.request(t, http.MethodPost, initializeFrame, nil)
		assert.Equal(t, resp.StatusCode, http.StatusUnauthorized)
		assert.Equal(t, resp.Header.Get("WWW-Authenticate"), "Bearer")
	})

	t.Run("ForbidsAForeignOrigin", func(t *testing.T) {
		resp := server.request(t, http.MethodPost, initializeFrame, map[string]string{"Origin": "https://evil.example"})
		assert.Equal(t, resp.StatusCode, http.StatusForbidden)
	})

	t.Run("ServesTheToolsWithTheToken", func(t *testing.T) {
		text, failed := callTool(t, server.connect(t, "s3cr3t"), "config_show", map[string]any{"args": []string{"server.port"}})
		assert.Assert(t, strings.Contains(text, "8080") && !failed, text)
	})

	t.Run("StopsOnSIGTERMWithAnOpenStream", func(t *testing.T) {
		auth := map[string]string{"Authorization": "Bearer s3cr3t"}

		initialized := server.request(t, http.MethodPost, initializeFrame, auth)
		assert.Equal(t, initialized.StatusCode, http.StatusOK)
		session := map[string]string{"Authorization": auth["Authorization"], "Mcp-Session-Id": initialized.Header.Get("Mcp-Session-Id"), "MCP-Protocol-Version": "2025-11-25"}

		server.request(t, http.MethodPost, initializedFrame, session)

		stream := server.request(t, http.MethodGet, "", session)
		assert.Equal(t, stream.StatusCode, http.StatusOK)

		start := time.Now()
		assert.NilError(t, server.command.Process.Signal(syscall.SIGTERM))
		assert.NilError(t, server.command.Wait())
		_, _ = io.Copy(io.Discard, stream.Body)
		assert.Assert(t, time.Since(start) < 3*time.Second, "took %s", time.Since(start))
	})
}
