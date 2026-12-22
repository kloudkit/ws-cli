package logs

import (
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/logger"
)

var Command = cli.Command{
	Use:   "logs",
	Since: "0.2.0",
	Short: "Retrieve workspace logs",
	Long:  "Read a workspace daemon's log: the main log by default, or --target metrics|mcp|docker|cloudflared. Filter by --level and limit with --tail.",
	Examples: cli.Examples{
		{Note: "Stream errors live, starting from the last 100 lines", Line: "ws-cli logs --level=error --tail=100 --follow"},
		{Note: "Read a specific target instead of the main log", Line: "ws-cli logs --target metrics"},
	},
	Flags: cli.Flags{
		cli.Bool("follow", "Follow log output in real-time").Letter("f"),
		cli.Int("tail", 0, "Number of lines to show from the end (0 for all)").Letter("t").ForAgents(),
		cli.String("level", "", "Show only the lines of one log level").Letter("l").OneOf("debug", "info", "warn", "error").ForAgents(),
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
