package clip

import (
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/clipboard"
)

var copyCmd = cli.Command{
	Use:   "copy",
	Since: "0.5.0",
	Short: "Copy stdin to the clipboard",
	Long:  "Read stdin and write it to the browser clipboard. Pairs with the pbcopy/xclip/xsel shims for terminal clipboard access.",
	Run:   func(ctx *cli.Context) error { return clipboard.Copy(ctx.In()) },
}

var pasteCmd = cli.Command{
	Use:   "paste",
	Since: "0.2.0",
	Short: "Paste clipboard content",
	Long:  "Read the browser clipboard and write it to stdout, so you can redirect it to a file or pipe it onward. Pairs with the pbcopy/xclip/xsel shims for terminal clipboard access.",
	Run:   func(ctx *cli.Context) error { return clipboard.Paste(ctx.Out()) },
}

var Group = cli.Group{
	Use:   "clip",
	Since: "0.2.0",
	Short: "Interact with the native clipboard",
	Long:  "Reach the browser clipboard from the terminal.",
	Examples: cli.Examples{
		{Note: "Save the browser clipboard to a file", Line: "ws-cli clip paste > out.txt"},
		{Note: "Search within it", Line: `ws-cli clip paste | grep "pattern"`},
		{Note: "Send command output to the browser clipboard", Line: "ls | ws-cli clip copy"},
	},
	Commands: []cli.Node{copyCmd, pasteCmd},
}
