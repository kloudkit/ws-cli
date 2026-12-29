package net

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	nativeNet "net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/env"
)

var errNoEditor = errors.New(
	"cannot reach the workspace editor; open an editor session first",
)

var errEditorTooOld = errors.New(
	"the running editor does not support this command yet; it needs a newer workspace image",
)

// ws-server places the socket by this same rule, so change both together.
func SessionSocketPath() string {
	if info, err := os.Stat(config.DefaultRuntimePath); err == nil && info.IsDir() {
		return filepath.Join(config.DefaultRuntimePath, "session.sock")
	}

	base := filepath.Join(env.Home(), ".local", "share")

	if xdg := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(xdg) {
		base = xdg
	}

	return filepath.Join(base, "ws-server", "session.sock")
}

const AnswerWait = 3 * time.Second

func unixClient(socket string, wait time.Duration) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (nativeNet.Conn, error) {
				return (&nativeNet.Dialer{Timeout: AnswerWait}).DialContext(ctx, "unix", socket)
			},
		},
		Timeout: wait,
	}
}

type peer struct {
	name        string
	unreachable error
}

var (
	editorPeer = peer{"the workspace editor", errNoEditor}
	serverPeer = peer{"the workspace server", errors.New("cannot reach the workspace server's session socket; is the editor running?")}
)

func (p peer) requestError(err error, wait time.Duration) error {
	if opErr, ok := errors.AsType[*nativeNet.OpError](err); ok && opErr.Op == "dial" {
		return p.unreachable
	}

	if netErr, ok := errors.AsType[nativeNet.Error](err); ok && netErr.Timeout() {
		return fmt.Errorf("%s did not answer within %s", p.name, wait)
	}

	return fmt.Errorf("cannot talk to %s: %w", p.name, err)
}

func errorMessage(data []byte, status string) string {
	var text string
	if json.Unmarshal(data, &text) == nil && text != "" {
		return text
	}

	var payload struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &payload) == nil && payload.Error != "" {
		return payload.Error
	}

	if message := strings.TrimSpace(string(data)); message != "" {
		return message
	}

	return status
}

func resolveWindowSocket(filePath string) (string, error) {
	if hook := os.Getenv("VSCODE_IPC_HOOK_CLI"); hook != "" {
		return hook, nil
	}

	target := "http://unix/session?filePath=" + url.QueryEscape(filePath)

	resp, err := unixClient(SessionSocketPath(), AnswerWait).Get(target)
	if err != nil {
		return "", editorPeer.requestError(err, AnswerWait)
	}
	defer resp.Body.Close()

	var payload struct {
		SocketPath string `json:"socketPath"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || payload.SocketPath == "" {
		return "", errNoEditor
	}

	return payload.SocketPath, nil
}

func Call[T any](window, kind string, request any, wait time.Duration, what string) (T, error) {
	body, err := send(window, kind, request, wait)

	return decode[T](body, err, what)
}

func Send(window, kind string, request any, wait time.Duration) error {
	_, err := send(window, kind, request, wait)

	return err
}

func decode[T any](body []byte, err error, what string) (T, error) {
	var zero, value T
	if err != nil {
		return zero, err
	}

	if len(bytes.TrimSpace(body)) == 0 || string(bytes.TrimSpace(body)) == "null" {
		return zero, nil
	}

	if err := json.Unmarshal(body, &value); err != nil {
		return zero, fmt.Errorf("cannot read %s: %w", what, err)
	}

	return value, nil
}

func envelope(kind string, request any) ([]byte, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	if request == nil || string(data) == "{}" {
		return fmt.Appendf(nil, `{"type":%q}`, kind), nil
	}

	return fmt.Appendf(nil, `{"type":%q,%s`, kind, data[1:]), nil
}

func send(window, kind string, request any, wait time.Duration) ([]byte, error) {
	socket, err := resolveWindowSocket(window)
	if err != nil {
		return nil, err
	}

	body, err := envelope(kind, request)
	if err != nil {
		return nil, fmt.Errorf("cannot encode editor request: %w", err)
	}

	resp, err := unixClient(socket, wait).Post("http://unix/", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, editorPeer.requestError(err, wait)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cannot read editor response: %w", err)
	}

	if resp.StatusCode >= http.StatusMultipleChoices {
		message := errorMessage(data, resp.Status)

		if resp.StatusCode == http.StatusNotFound && strings.HasPrefix(message, "Unknown message type") {
			return nil, errEditorTooOld
		}

		return nil, fmt.Errorf("workspace editor returned %d: %s", resp.StatusCode, message)
	}

	return data, nil
}

func sessionRequest(wait time.Duration, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("cannot encode workspace server request: %w", err)
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, "http://unix"+path, reader)
	if err != nil {
		return nil, err
	}
	resp, err := unixClient(SessionSocketPath(), wait).Do(req)
	if err != nil {
		return nil, serverPeer.requestError(err, AnswerWait)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()

		data, _ := io.ReadAll(resp.Body)
		message := errorMessage(data, resp.Status)

		if resp.StatusCode == http.StatusNotFound && message == "not found" {
			return nil, errEditorTooOld
		}

		return nil, errors.New(message)
	}

	return resp, nil
}

func SessionCall[T any](method, path string, body any, what string) (T, error) {
	resp, err := sessionRequest(AnswerWait, method, path, body)
	if err != nil {
		return decode[T](nil, err, what)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)

	return decode[T](data, err, what)
}

func SessionStream(path string, body any) (io.ReadCloser, error) {
	resp, err := sessionRequest(0, http.MethodPost, path, body)
	if err != nil {
		return nil, err
	}

	return resp.Body, nil
}
