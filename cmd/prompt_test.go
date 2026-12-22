package cmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func TestPrompts(t *testing.T) {
	const down, enter, interrupt = "\x1b[B", "\r", "\x03"

	ruff := func(t *testing.T) (*workspace, string) {
		ws := installWorkspace(t)
		source := filepath.Join(ws.dir, "home", ".config", "ruff", "ruff.toml")
		assert.NilError(t, os.MkdirAll(filepath.Dir(source), 0o755))
		assert.NilError(t, os.WriteFile(source, []byte("new"), 0o644))

		target := filepath.Join(ws.dir, "home", ".ruff.toml")
		assert.NilError(t, os.WriteFile(target, []byte("old"), 0o644))

		return ws, target
	}

	content := func(t *testing.T, path string) string {
		data, err := os.ReadFile(path)
		assert.NilError(t, err)

		return string(data)
	}

	t.Run("PicksAMissingArgument", func(t *testing.T) {
		t.Parallel()

		ws := installWorkspace(t)
		ws.env = append(ws.env, "ACCESSIBLE=1")
		terminal := testutil.StartInTerminal(t, ws.command("config", "show"))
		terminal.Await(t, "Which setting do you want to see?")
		terminal.Type(down)
		terminal.Type(enter)

		code, _ := terminal.Wait()
		assert.Equal(t, code, 0, terminal.Screen())
		assert.Assert(t, strings.Contains(testutil.StripAnsi(terminal.Screen()), "WS_AI_MCP_ENABLE"), terminal.Screen())
	})

	for name, answer := range map[string]struct {
		keys, content string
		code          int
	}{"y": {"y", "new", 0}, "enter": {enter, "old", 1}, "interrupt": {interrupt, "old", 130}} {
		t.Run("Overwrite_"+name, func(t *testing.T) {
			t.Parallel()

			ws, target := ruff(t)
			terminal := testutil.StartInTerminal(t, ws.command("template", "apply", "ruff"))
			terminal.Await(t, "Overwrite")
			terminal.Type(answer.keys)

			code, _ := terminal.Wait()
			assert.Equal(t, code, answer.code, terminal.Screen())
			assert.Equal(t, content(t, target), answer.content)
		})
	}

	t.Run("TerminationIsNoAnswer", func(t *testing.T) {
		t.Parallel()

		ws, target := ruff(t)
		command := ws.command("template", "apply", "ruff")
		terminal := testutil.StartInTerminal(t, command)
		terminal.Await(t, "Overwrite")
		assert.NilError(t, command.Process.Signal(syscall.SIGTERM))

		code, _ := terminal.Wait()
		assert.Equal(t, code, 130, terminal.Screen())
		assert.Equal(t, content(t, target), "old")
	})

	t.Run("RepeatsThePassword", func(t *testing.T) {
		t.Parallel()

		ws := installWorkspace(t)
		terminal := testutil.StartInTerminal(t, ws.command("secrets", "hash-password", "--raw"))
		terminal.Await(t, "Password")
		terminal.Type("hunter2" + enter)
		terminal.Await(t, "Repeat the password")
		terminal.Type("hunter" + enter)
		terminal.Await(t, "the passwords differ")
		terminal.Type("2" + enter)

		code, _ := terminal.Wait()
		screen := testutil.StripAnsi(terminal.Screen())
		assert.Equal(t, code, 0, screen)
		assert.Assert(t, strings.Contains(screen, "$argon2id$") && !strings.Contains(screen, "hunter"), screen)
	})

	for command, question := range map[string]string{
		"feature show":  "Which feature do you want to see?",
		"info path log": "Which log do you want the path of?",
	} {
		t.Run("Offers_"+command, func(t *testing.T) {
			t.Parallel()

			terminal := testutil.StartInTerminal(t, installWorkspace(t).command(strings.Fields(command)...))
			terminal.Await(t, question)
			terminal.Type(enter)

			code, _ := terminal.Wait()
			assert.Equal(t, code, 0, terminal.Screen())
		})
	}

	t.Run("BasicTerminalNeverAsks", func(t *testing.T) {
		t.Parallel()

		ws := installWorkspace(t)
		ws.env = append(ws.env, "TERM=dumb")
		for _, args := range [][]string{{"config", "show"}, {"feature", "install"}, {"secrets", "hash-password"}} {
			code, _ := testutil.StartInTerminal(t, ws.command(args...)).Wait()
			assert.Equal(t, code, 2, args)
		}
	})

	t.Run("NoInputNeverAsks", func(t *testing.T) {
		t.Parallel()

		ws := installWorkspace(t)
		for _, args := range [][]string{{"config", "show", "--no-input"}, {"secrets", "hash-password", "--no-input"}} {
			terminal := testutil.StartInTerminal(t, ws.command(args...))
			code, _ := terminal.Wait()
			assert.Equal(t, code, 2, terminal.Screen())
		}
	})
}

func TestWatchRefreshesUntilStopped(t *testing.T) {
	ws := installWorkspace(t)
	ws.env = append(ws.env, "WS_SERVER_ROOT="+ws.dir)

	got := ws.capture(t, nil, "info", "metrics", "--watch")
	assert.Equal(t, got.Code, 1)
	assert.Assert(t, strings.Contains(got.Stderr, "--watch needs a terminal"), got.Stderr)

	terminal := testutil.StartInTerminal(t, ws.command("info", "metrics", "--watch"))
	terminal.Await(t, "Press q to stop")
	terminal.Type("q")

	code, _ := terminal.Wait()
	assert.Equal(t, code, 0, terminal.Screen())
}
