package cmd_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"gotest.tools/v3/assert"
)

type outcome struct {
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Code   int    `json:"code"`
}

type parityForm struct {
	name string
	old  []string
}

type parityState struct {
	name, key string
	env       []string
}

var parityForms = []parityForm{
	{"show", nil},
	{"value", []string{"--value"}},
	{"value-or-skip", []string{"--value", "--or-skip"}},
	{"gate", []string{"--value", "--check"}},
	{"gate-or-skip", []string{"--value", "--check", "--or-skip"}},
	{"gate-deprecated-or-skip", []string{"--value", "--check", "--deprecated", "WS_PORT", "--or-skip"}},
	{"bool", []string{"--as", "bool"}},
	{"bool-or-skip", []string{"--as", "bool", "--or-skip"}},
	{"int", []string{"--as", "int"}},
	{"int-or-skip", []string{"--as", "int", "--or-skip"}},
	{"list", []string{"--as", "list"}},
	{"list-or-skip", []string{"--as", "list", "--or-skip"}},
	{"list-validate", []string{"--as", "list", "--validate", "[a-z0-9]+"}},
	{"list-delimiter", []string{"--as", "list", "--delimiter", ";"}},
	{"check", []string{"--check"}},
	{"check-deprecated", []string{"--check", "--deprecated", "WS_PORT"}},
}

func parityStates(dir string) []parityState {
	return []parityState{
		{"int-set", "server.port", []string{"WS_SERVER_PORT=9000"}},
		{"int-default", "server.port", nil},
		{"int-alias", "server.port", []string{"WS_PORT=9001"}},
		{"int-both", "server.port", []string{"WS_SERVER_PORT=9000", "WS_PORT=9001"}},
		{"int-invalid", "server.port", []string{"WS_SERVER_PORT=abc"}},
		{"int-matches-default", "server.port", []string{"WS_SERVER_PORT=8080"}},
		{"list-set", "features.additional", []string{"WS_FEATURES_ADDITIONAL=gh tshark"}},
		{"list-unset", "features.additional", nil},
		{"list-blank", "features.additional", []string{"WS_FEATURES_ADDITIONAL=   "}},
		{"list-illegal", "features.additional", []string{"WS_FEATURES_ADDITIONAL=gh evil;rm"}},
		{"list-delimited", "apt.additional_repos", []string{"WS_APT_ADDITIONAL_REPOS=deb a; deb b"}},
		{"list-pattern", "zsh.plugins", []string{"WS_ZSH_PLUGINS=git bad!"}},
		{"bool-true", "editor.file_downloads_disable", []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE=true"}},
		{"bool-false", "editor.file_downloads_disable", []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE=0"}},
		{"bool-padded", "editor.file_downloads_disable", []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE= TRUE "}},
		{"bool-blank", "editor.file_downloads_disable", []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE=   "}},
		{"bool-invalid", "editor.file_downloads_disable", []string{"WS_EDITOR_FILE_DOWNLOADS_DISABLE=yes"}},
		{"bool-default", "editor.file_downloads_disable", nil},
		{"path-default", "secrets.token_file", nil},
		{"path-alias", "secrets.token_file", []string{"WS_TOKEN_FILE=~/token"}},
		{"path-unset", "auth.github_token_file", nil},
		{"path-file-prefix", "server.root", []string{"WS_SERVER_ROOT=file:/tmp/x"}},
		{"path-control", "server.root", []string{"WS_SERVER_ROOT=/a\tb"}},
		{"secret-set", "auth.password", []string{"WS_AUTH_PASSWORD=s3cret"}},
		{"secret-unset", "auth.password", nil},
		{"secret-file", "auth.password", []string{"WS_AUTH_PASSWORD=file:" + filepath.Join(dir, "password")}},
		{"secret-file-missing", "auth.password", []string{"WS_AUTH_PASSWORD=file:" + filepath.Join(dir, "missing")}},
		{"secret-mount", "auth.token", nil},
		{"secret-tombstone", "auth.password", []string{"WS_AUTH_PASSWORD_FILE=" + filepath.Join(dir, "password")}},
		{"unknown", "server.bogus", nil},
		{"unknown-set", "server.bogus", []string{"WS_SERVER_BOGUS=1"}},
		{"undotted", "port", nil},
		{"undotted-underscore", "server_port", nil},
		{"variable", "WS_SERVER_PORT", []string{"WS_SERVER_PORT=9000"}},
		{"internal-variable", "WS__INTERNAL_ENV_REFERENCE", nil},
		{"three-segments", "server.port.x", nil},
	}
}

var logStamp = regexp.MustCompile(`\[\d{4}-\d{2}-\d{2}T[\d:.]+Z\]`)

func TestSettingReadsMatchTheRecordedBehavior(t *testing.T) {
	ws := installWorkspace(t)
	assert.NilError(t, os.WriteFile(filepath.Join(ws.dir, "password"), []byte("from-file\n"), 0o600))
	assert.NilError(t, os.MkdirAll(filepath.Join(ws.dir, "mounts", "auth"), 0o700))
	assert.NilError(t, os.WriteFile(filepath.Join(ws.dir, "mounts", "auth", "token"), []byte("from-mount\n"), 0o600))

	table := filepath.Join("testdata", "parity.json")
	recording := os.Getenv("UPDATE_PARITY") != ""
	recorded := map[string]outcome{}

	if !recording {
		raw, err := os.ReadFile(table)
		assert.NilError(t, err)
		assert.NilError(t, json.Unmarshal(raw, &recorded))
	}

	var mu sync.Mutex

	t.Run("cases", func(t *testing.T) {
		for _, state := range parityStates(ws.dir) {
			for _, form := range parityForms {
				name := state.name + "/" + form.name

				t.Run(name, func(t *testing.T) {
					t.Parallel()

					command := ws.command(append([]string{"show", "env", state.key}, form.old...)...)
					command.Env = append(append(command.Env, "WS__INTERNAL_SECRETS_ROOT="+filepath.Join(ws.dir, "mounts")), state.env...)
					got := capture(t, command)
					got.Stdout = strings.ReplaceAll(got.Stdout, ws.dir, "<tmp>")
					got.Stderr = strings.ReplaceAll(logStamp.ReplaceAllString(got.Stderr, "<time>"), ws.dir, "<tmp>")

					mu.Lock()
					defer mu.Unlock()

					if recording {
						recorded[name] = got
						return
					}

					want, ok := recorded[name]
					assert.Assert(t, ok, "not recorded")
					assert.DeepEqual(t, got, want)
				})
			}
		}
	})

	if recording {
		raw, err := json.MarshalIndent(recorded, "", "  ")
		assert.NilError(t, err)
		assert.NilError(t, os.WriteFile(table, append(raw, '\n'), 0o644))
	}
}

func capture(t *testing.T, command *exec.Cmd) outcome {
	t.Helper()

	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr

	err := command.Run()

	var exit *exec.ExitError
	assert.Assert(t, err == nil || errors.As(err, &exit), "%v", err)

	return outcome{stdout.String(), stderr.String(), command.ProcessState.ExitCode()}
}
