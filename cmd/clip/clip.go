package clip

import (
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/clipboard"
)

var copyCmd = cli.Command{
	Use:   "copy",
	Since: "0.5.0",
	Short: "Copy stdin to the clipboard",
	Long:  "Copy what you pipe in to the browser clipboard. `pbcopy`, `xclip` and `xsel` do the same in the workspace.",
	Run:   func(ctx *cli.Context) error { return clipboard.Copy(ctx.In()) },
}

var pasteCmd = cli.Command{
	Use:   "paste",
	Since: "0.2.0",
	Short: "Print the clipboard",
	Long:  "Print the text on the browser clipboard. Redirect it to a file or pipe it into another command. `pbpaste`, `xclip` and `xsel` do the same in the workspace.",
	Run:   func(ctx *cli.Context) error { return clipboard.Paste(ctx.Out()) },
}

var Group = cli.Group{
	Use:   "clip",
	Since: "0.2.0",
	Short: "Use the browser clipboard from the terminal",
	Long:  "Copy text to the browser clipboard, or paste from it. Pipe any command into `copy`, and `paste` into a file or another command.",
	Examples: cli.Examples{
		{Note: "Save the clipboard to a file", Line: "ws-cli clip paste > out.txt"},
		{Note: "Search the clipboard", Line: `ws-cli clip paste | grep "pattern"`},
		{Note: "Copy the output of a command", Line: "ls | ws-cli clip copy"},
	},
	Commands: []cli.Node{copyCmd, pasteCmd},
}
