package log

import (
	"fmt"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/logger"
	"github.com/spf13/cobra"
)

var pipeFlag = cli.Bool("pipe", "Loop through piped output").Letter("p")

func levelCmd(level, name string) cli.Command {
	return cli.Command{
		Use:   level + " message",
		Since: "0.2.0",
		Short: "Log " + name + " messages",
		Long:  fmt.Sprintf("Emit a log line at %s level in the workspace style, the same formatting the startup scripts use. --indent nests it under a preceding line, --stamp prefixes a timestamp.", level),
		Flags: cli.Flags{
			cli.Int("indent", 0, "Desired prefixed indentation").Letter("i"),
			pipeFlag,
			cli.Bool("stamp", "Prefix message with current timestamp").Letter("s"),
		},
		Args: func(cmd *cobra.Command, args []string) error {
			if piped, _ := cmd.Flags().GetBool("pipe"); piped {
				return cobra.NoArgs(cmd, args)
			}

			return cobra.ExactArgs(1)(cmd, args)
		},
		Run: func(ctx *cli.Context) error {
			if ctx.Bool("pipe") {
				logger.Pipe(ctx.In(), ctx.Out(), level, ctx.Int("indent"), ctx.Bool("stamp"))
			} else {
				logger.Log(ctx.Out(), level, ctx.Arg(0), ctx.Int("indent"), ctx.Bool("stamp"))
			}

			return nil
		},
	}
}

var stampCmd = cli.Command{
	Use:   "stamp",
	Since: "0.2.0",
	Short: "Log the current timestamp",
	Long:  "Print just the current timestamp in the workspace log style, to mark phases in a startup log.",
	Flags: cli.Flags{pipeFlag},
	Run: func(ctx *cli.Context) error {
		if ctx.Bool("pipe") {
			logger.Pipe(ctx.In(), ctx.Out(), "", 0, true)
		} else {
			logger.Log(ctx.Out(), "", "", 0, true)
		}

		return nil
	},
}

var stripCmd = cli.Command{
	Use:    "strip",
	Since:  "0.5.3",
	Short:  "Strip ANSI escapes from stdin",
	Long:   "Copy stdin to stdout line by line with every ANSI escape sequence removed. The entrypoint uses it to keep the workspace log file plain while the console stays colored.",
	Hidden: true,
	Run:    func(ctx *cli.Context) error { return logger.Strip(ctx.In(), ctx.Out()) },
}

var Group = cli.Group{
	Use:   "log",
	Since: "0.2.0",
	Short: "Log messages",
	Long:  "Emit styled, level-tagged log lines in the same formatting the startup scripts use. --pipe runs each line of piped input through the logger.",
	Examples: cli.Examples{
		{Note: "Emit an info-level line", Line: `ws-cli log info "starting up"`},
		{Note: "Nest a warning under it with a timestamp", Line: `ws-cli log warn "slow response" --indent 1 --stamp`},
	},
	Commands: []cli.Node{
		levelCmd("info", "information"), levelCmd("error", "error"), levelCmd("warn", "warning"), levelCmd("debug", "debugging"),
		stampCmd, stripCmd,
	},
}
