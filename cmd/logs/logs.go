package logs

import (
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/logger"
)

var Command = cli.Command{
	Use:   "logs",
	Since: "0.2.0",
	Short: "Show the workspace logs",
	Long:  "Show the main log of the workspace. Use `--target` to read another one. Narrow it down with `--level` and `--tail`.",
	Examples: cli.Examples{
		{Note: "Follow the errors, from the last 100 lines on", Line: "ws-cli logs --level error --tail 100 --follow"},
		{Note: "Read the metrics log", Line: "ws-cli logs --target metrics"},
	},
	Flags: cli.Flags{
		cli.Bool("follow", "Keep printing new lines until you stop").Letter("f"),
		cli.Int("tail", 0, "Show only this many lines from the end (0 for all)").ForAgents(),
		cli.String("level", "", "Show only the lines of this level").OneOf("debug", "info", "warn", "error").ForAgents(),
		cli.String("target", "main", "Log to read").OneOf(logger.Names()...).ForAgents(),
	},
	MCP: cli.ReadTool(),
	Run: func(ctx *cli.Context) error {
		reader, err := logger.NewReader(ctx.Int("tail"), ctx.String("level"), ctx.String("target"))
		if err != nil {
			return err
		}

		return reader.ReadLogs(ctx.Out(), ctx.Bool("follow"))
	},
}
