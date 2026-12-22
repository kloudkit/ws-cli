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
	"the editor commands are not available over SSH — there is no editor session to act on",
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

var listCmd = query("list", "List the currently open editor tabs",
	"List the editor's open tabs, with each tab's path, language, and active or dirty state.",
	func(*cli.Context) ([]editoripc.Tab, error) { return editoripc.Tabs() },
	renderTabs)

var selectionCmd = query("selection", "Show the active editor's current selection",
	"Report the active editor's current selection: file, range, and selected text. Empty when nothing is selected.",
	func(*cli.Context) (*editoripc.Selection, error) { return editoripc.Selected() },
	renderSelection)

var diagnosticsCmd = func() cli.Command {
	command := query("diagnostics", "Show language diagnostics for the workspace (or a single file)",
		"Pull language-server diagnostics (errors, warnings) from the editor, across the whole workspace or a single file with --uri.",
		func(ctx *cli.Context) ([]editoripc.DiagnosticFile, error) {
			return editoripc.Diagnostics(ctx.String("uri"))
		},
		renderDiagnostics)
	command.Flags = cli.Flags{cli.String("uri", "", "Filter to a single file (URI or absolute path)").ForAgents()}

	return command
}()

var notifyCmd = cli.Command{
	Use:   "notify",
	Since: "0.5.0",
	Short: "Raise a notification in the editor",
	Long:  "Read a JSON payload from stdin and raise it as a notification in the running editor window. Requires a \"message\"; optional \"detail\", \"actions\", \"modal\", \"timeout\", and \"severity\" tune it. Prints the chosen action (or timeout) as JSON. Blocked over SSH.",
	Examples: cli.Examples{
		{Note: "A simple toast", Line: `echo '{"message": "Build finished"}' | ws-cli editor notify`},
		{Note: "Ask a question and read the chosen action", Line: `echo '{"message": "Deploy now?", "actions": ["Yes", "No"]}' | ws-cli editor notify`},
	},
	Run: func(ctx *cli.Context) error {
		if terminal.Is(os.Stdin) && ctx.In() == os.Stdin {
			return cli.Usagef(`pipe a JSON payload on stdin, e.g. echo '{"message": "hi"}' | ws-cli editor notify`)
		}

		payload, err := io.ReadAll(ctx.In())
		if err != nil {
			return fmt.Errorf("error reading notification payload: %w", err)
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

var timeoutFlag = cli.Duration("timeout", net.AnswerWait, "How long to wait for the editor to answer, such as 10s")

func answerWait(ctx *cli.Context) (time.Duration, error) {
	wait := ctx.Duration("timeout")
	if wait <= 0 {
		return 0, cli.Usagef("--timeout must be positive, got %s", wait)
	}

	return wait, nil
}

var openCmd = cli.Command{
	Use:   "open <file>",
	Since: "0.5.0",
	Short: "Open a file in the editor",
	Long:  "Open a file in the running editor window: a tab in the current window by default, a preview tab with --preview, jumping to a range with --selection. Fails fast over SSH, where there is no browser editor to open into.",
	Flags: cli.Flags{
		cli.Bool("reuse-window", "Open in the current window as a tab (default)"),
		cli.Bool("new-window", "Open in a new window"),
		cli.String("selection", "", "Select a range: LINE:COL[-LINE:COL] (1-based)").ForAgents(),
		cli.Bool("preview", "Open as a preview tab (reuse-window only)").ForAgents(),
		cli.Bool("modal", "Open in a centered overlay instead of a tab"),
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
	Short: "Reveal a file or folder in the Explorer sidebar",
	Long:  "Show and select a workspace file or folder in the editor's Explorer sidebar without opening it, like the Reveal in Explorer View action. Blocked over SSH.",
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
	Short: "Open a terminal session in the editor",
	Long:  "Open a new integrated terminal in the running editor window, in the current directory or --cwd, named with --name. Arguments after -- are joined with spaces and run in the new terminal. Blocked over SSH.",
	Flags: cli.Flags{
		cli.String("cwd", ".", "Working directory for the terminal"),
		cli.String("name", "", "Terminal tab name"),
		timeoutFlag,
	},
	Run: func(ctx *cli.Context) error {
		cwd, info, err := existingPath(ctx.String("cwd"))
		if err != nil {
			return err
		}

		if !info.IsDir() {
			return fmt.Errorf("%s: not a directory", cwd)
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
	Short: "Inspect and drive the active editor session",
	Long:  "Query and control the running editor window: list open tabs, read diagnostics and the current selection, open, reveal, or download a file, or open a terminal. Blocked over SSH, where there is no browser editor to reach.",
	Examples: cli.Examples{
		{Note: "List the open editor tabs", Line: "ws-cli editor list"},
		{Note: "Open a file at a specific line and column", Line: "ws-cli editor open src/main.go --selection 12:1"},
		{Note: "Preview a document in an overlay instead of a tab", Line: "ws-cli editor open README.md --modal"},
		{Note: "Run the tests in a new editor terminal", Line: "ws-cli editor terminal --name tests -- go test ./..."},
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
		return editoripc.Position{}, cli.Usagef("invalid selection %q (want LINE:COL[-LINE:COL], 1-based)", value)
	}

	return editoripc.Position{Line: line - 1, Character: col - 1}, nil
}
