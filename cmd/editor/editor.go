package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/cmd/cli"
	editoripc "github.com/kloudkit/ws-cli/internals/editor"
	"github.com/kloudkit/ws-cli/internals/env"
	"github.com/kloudkit/ws-cli/internals/net"
	"github.com/kloudkit/ws-cli/internals/terminal"
)

var errNoEditorOverSSH = errors.New(
	"the editor commands do not work over SSH, where there is no editor to reach",
)

func query[T any](use, short, long string, fetch func(*cli.Context) (T, error), render func(T) cli.Result) cli.Command {
	return cli.Command{
		Use: use, Since: "0.5.0", Short: short, Long: long, MCP: cli.ReadTool(), Busy: "Asking the editor",
		Result: func(ctx *cli.Context) (cli.Result, error) {
			value, err := fetch(ctx)
			if err != nil {
				return cli.Result{}, err
			}

			result := render(value)
			result.Data = value

			return result, nil
		},
	}
}

var listCmd = query("list", "List the open tabs",
	"List the open tabs of the editor, with the path and language of each. The active tab and tabs with unsaved changes are marked.",
	func(*cli.Context) ([]editoripc.Tab, error) { return editoripc.Tabs() },
	renderTabs)

var selectionCmd = query("selection", "Show the selected text",
	"Show the text selected in the active tab, with its file and range. The result is empty when nothing is selected.",
	func(*cli.Context) (*editoripc.Selection, error) { return editoripc.Selected() },
	renderSelection)

var diagnosticsCmd = func() cli.Command {
	command := query("diagnostics", "List the problems the editor found",
		"List the errors and warnings that the language tools of the editor report. Use `--uri` to read one file instead of the whole workspace.",
		func(ctx *cli.Context) ([]editoripc.DiagnosticFile, error) {
			return editoripc.Diagnostics(ctx.String("uri"))
		},
		renderDiagnostics)
	command.Flags = cli.Flags{cli.String("uri", "", "Show one file only, by URI or absolute path").ForAgents()}

	return command
}()

var notifyCmd = cli.Command{
	Use:   "notify",
	Since: "0.5.0",
	Short: "Show a notification in the editor",
	Long:  "Show a notification in the editor from the JSON you pipe in. It needs a `message`, and accepts `detail`, `actions`, `modal`, `timeout` and `severity`. The command prints the chosen action, or the timeout, as JSON.",
	Examples: cli.Examples{
		{Note: "Show a message", Line: `echo '{"message": "Build finished"}' | ws-cli editor notify`},
		{Note: "Ask a question and read the answer", Line: `echo '{"message": "Deploy now?", "actions": ["Yes", "No"]}' | ws-cli editor notify`},
	},
	Run: func(ctx *cli.Context) error {
		if terminal.Is(os.Stdin) && ctx.In() == os.Stdin {
			return cli.Usagef(`pipe a JSON payload on stdin, such as echo '{"message": "hi"}' | ws-cli editor notify`)
		}

		payload, err := io.ReadAll(ctx.In())
		if err != nil {
			return fmt.Errorf("cannot read notification payload: %w", err)
		}

		var request editoripc.NotifyRequest
		if err := json.Unmarshal(payload, &request); err != nil {
			return fmt.Errorf("invalid JSON on stdin: %w", err)
		}

		if request.Message == "" {
			return errors.New(`notify requires a JSON payload with a "message"`)
		}

		answer, err := editoripc.Notify(request)
		if err == nil && len(answer) > 0 {
			_, err = fmt.Fprintf(ctx.Out(), "%s\n", answer)
		}

		return err
	},
}

var timeoutFlag = cli.Duration("timeout", net.AnswerWait, "How long to wait for the editor to answer")

func answerWait(ctx *cli.Context) (time.Duration, error) {
	wait := ctx.Duration("timeout")
	if wait <= 0 {
		return 0, cli.Usagef("--timeout must be positive, got %s", wait)
	}

	return wait, nil
}

var openCmd = cli.Command{
	Use:   "open <path>",
	Since: "0.5.0",
	Short: "Open a file in the editor",
	Long:  "Open a file in a tab of the current editor window. Use `--selection` to jump to a range, and `--preview` for a tab that the next preview replaces.",
	Flags: cli.Flags{
		cli.Bool("reuse-window", "Open a tab in the current window (default)"),
		cli.Bool("new-window", "Open in a new window"),
		cli.String("selection", "", "Select a range, as LINE:COL[-LINE:COL] counted from 1").ForAgents(),
		cli.Bool("preview", "Open a preview tab in the current window").ForAgents(),
		cli.Bool("modal", "Open an overlay instead of a tab"),
		timeoutFlag,
	},
	Exclusive: [][]string{{"reuse-window", "new-window", "modal"}, {"preview", "modal"}},
	MCP:       cli.WriteTool(),
	Run: func(ctx *cli.Context) error {
		path, err := resolvePath(ctx.Arg(0))
		if err != nil {
			return err
		}

		request := editoripc.OpenRequest{Path: path, NewWindow: ctx.Bool("new-window"), Preview: ctx.Bool("preview"), Modal: ctx.Bool("modal")}

		if selection := ctx.String("selection"); selection != "" {
			if request.Selection, err = parseSelection(selection); err != nil {
				return err
			}
		}

		wait, err := answerWait(ctx)
		if err != nil {
			return err
		}

		return editoripc.Open(request, wait)
	},
}

var revealCmd = cli.Command{
	Use:   "reveal <path>",
	Since: "0.6.1",
	Short: "Reveal a file or folder in the Explorer",
	Long:  "Select a file or folder in the Explorer sidebar without opening it.",
	Flags: cli.Flags{timeoutFlag},
	MCP:   cli.WriteTool(),
	Run: func(ctx *cli.Context) error {
		path, _, err := existingPath(ctx.Arg(0))
		if err != nil {
			return err
		}

		wait, err := answerWait(ctx)
		if err != nil {
			return err
		}

		return editoripc.Reveal(path, wait)
	},
}

var terminalCmd = cli.Command{
	Use:   "terminal [-- command...]",
	Since: "0.6.1",
	Short: "Open a terminal in the editor",
	Long:  "Open a terminal in the editor window, in the current folder. Put a command after `--` to run it in the new terminal.",
	Flags: cli.Flags{
		cli.String("cwd", ".", "Folder the terminal starts in"),
		cli.String("name", "", "Name of the terminal tab"),
		timeoutFlag,
	},
	Run: func(ctx *cli.Context) error {
		cwd, info, err := existingPath(ctx.String("cwd"))
		if err != nil {
			return err
		}

		if !info.IsDir() {
			return fmt.Errorf("%s: not a folder", cwd)
		}

		wait, err := answerWait(ctx)
		if err != nil {
			return err
		}

		return editoripc.OpenTerminal(editoripc.TerminalRequest{Cwd: cwd, Name: ctx.String("name"), Command: strings.Join(ctx.Args, " ")}, wait)
	},
}

var Group = cli.Group{
	Use:   "editor",
	Since: "0.5.0",
	Short: "Inspect and drive the editor",
	Long:  "List the open tabs, read problems and the selection, open files, and start downloads and terminals. Run it in a terminal of the browser editor. The commands fail over SSH, where there is no editor to reach.",
	Examples: cli.Examples{
		{Note: "List the open tabs", Line: "ws-cli editor list"},
		{Note: "Open a file at a line and column", Line: "ws-cli editor open src/main.go --selection 12:1"},
		{Note: "Read a document in an overlay", Line: "ws-cli editor open README.md --modal"},
		{Note: "Run the tests in a new terminal", Line: "ws-cli editor terminal --name tests -- go test ./..."},
	},
	Before: func(*cli.Context) error {
		if env.IsSSHSession() {
			return cli.Failure(errNoEditorOverSSH)
		}

		return nil
	},
	Commands: []cli.Node{diagnosticsCmd, downloadCmd, listCmd, notifyCmd, openCmd, reapCmd, revealCmd, selectionCmd, terminalCmd},
}

func existingPath(value string) (string, os.FileInfo, error) {
	path, err := filepath.Abs(value)
	if err != nil {
		return "", nil, fmt.Errorf("cannot resolve path %q: %w", value, err)
	}

	info, err := os.Stat(path)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", path, errors.Unwrap(err))
	}

	return path, info, nil
}

func resolvePath(value string) (string, error) {
	if strings.Contains(value, "://") {
		return value, nil
	}

	abs, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path %q: %w", value, err)
	}

	return abs, nil
}

func parseSelection(value string) (*editoripc.Range, error) {
	start, end, found := strings.Cut(value, "-")

	from, err := parsePosition(start)
	if err != nil {
		return nil, err
	}

	to := from
	if found {
		if to, err = parsePosition(end); err != nil {
			return nil, err
		}
	}

	return &editoripc.Range{Start: from, End: to}, nil
}

func parsePosition(value string) (editoripc.Position, error) {
	rawLine, rawCol, ok := strings.Cut(value, ":")
	line, errLine := strconv.Atoi(rawLine)
	col, errCol := strconv.Atoi(rawCol)

	if !ok || errLine != nil || errCol != nil || line < 1 || col < 1 {
		return editoripc.Position{}, cli.Usagef("invalid selection %q (expected LINE:COL[-LINE:COL], counted from 1)", value)
	}

	return editoripc.Position{Line: line - 1, Character: col - 1}, nil
}
