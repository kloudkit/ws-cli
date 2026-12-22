package log

import (
	"fmt"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/logger"
	"github.com/spf13/cobra"
)

var pipeFlag = cli.Bool("pipe", "Log every line of stdin")

func levelCmd(article, level string) cli.Command {
	return cli.Command{
		Use:   level + " <message>",
		Since: "0.2.0",
		Short: fmt.Sprintf("Print %s %s line", article, level),
		Long:  fmt.Sprintf("Print a message as %s %s line in the workspace style. Use `--indent` to nest it under the line before it. Use `--pipe` instead of a message to log every line of stdin.", article, level),
		Flags: cli.Flags{
			cli.Int("indent", 0, "Number of levels to indent the line"),
			pipeFlag,
			cli.Bool("stamp", "Start the line with the current time"),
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
	Short: "Print the current time as a log line",
	Long:  "Print the current time in the workspace log style. Use it to mark a phase in a startup log. With `--pipe`, every line of stdin gets the time.",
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
	Short:  "Remove colors from stdin",
	Long:   "Copy stdin to stdout without its ANSI escape sequences. The entrypoint uses it to keep the log file plain while the console has colors.",
	Hidden: true,
	Run:    func(ctx *cli.Context) error { return logger.Strip(ctx.In(), ctx.Out()) },
}

var Group = cli.Group{
	Use:   "log",
	Since: "0.2.0",
	Short: "Print log lines in the workspace style",
	Long:  "Print log lines like the ones the startup scripts write. Each level is a command. Use `--pipe` to log every line of another command.",
	Examples: cli.Examples{
		{Note: "Print an info line", Line: `ws-cli log info "starting up"`},
		{Note: "Print a warning under it, with the time", Line: `ws-cli log warn "slow response" --indent 1 --stamp`},
	},
	Commands: []cli.Node{
		levelCmd("an", "info"), levelCmd("an", "error"), levelCmd("a", "warn"), levelCmd("a", "debug"),
		stampCmd, stripCmd,
	},
}
