package logs

import (
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/logger"
)

var levels = []string{"debug", "info", "warn", "error"}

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
		cli.String("level", "", "Filter by log level (debug|info|warn|error)").Letter("l").ForAgents(),
		cli.String("target", "main", "Log target to read (main|metrics|mcp|docker|cloudflared)").ForAgents(),
	},
	MCP: cli.ReadTool(),
	Run: func(ctx *cli.Context) error {
		level, target := ctx.String("level"), ctx.String("target")

		if level != "" && !slices.Contains(levels, level) {
			return cli.Usagef("invalid log level %q (valid: %s)", level, strings.Join(levels, ", "))
		}

		if !slices.Contains(logger.Names(), target) {
			return cli.Usagef("invalid log target %q (valid: %s)", target, strings.Join(logger.Names(), ", "))
		}

		reader, err := logger.NewReader(ctx.Int("tail"), level, target)
		if err != nil {
			return err
		}

		return reader.ReadLogs(ctx.Out(), ctx.Bool("follow"))
	},
}
