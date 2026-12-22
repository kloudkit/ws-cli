package serve

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/kloudkit/ws-cli/internals/metrics"
	"github.com/kloudkit/ws-cli/internals/server"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
)

var (
	bindFlag  = cli.String("bind", "0.0.0.0", "Address to listen on")
	tokenFlag = cli.String("token", "", "Require a token: auto creates one, file:<path> reads one, or pass its value").Bare("auto")
)

const tokenHelp = " Use `--token` to require a token. The command creates one and adds it to the URL. Use `--token=file:<path>` for your own, because every user of the container can read `--token=<value>`."

func portFlag(port int) cli.Flag { return cli.Int("port", port, "Port to listen on") }

func noArgs(_ *cobra.Command, args []string) error {
	if len(args) > 0 {
		return cli.Usagef("accepts no arguments; pass a token as --token=<value>")
	}

	return nil
}

var dirCmd = cli.Command{
	Use:        "dir [path]",
	Since:      "0.8.0",
	Short:      "Serve a folder as a website",
	Long:       "Serve a folder over HTTP, the current one by default. Use it to preview built files. With `--share` the site is also public until you stop it, and dotfiles, folder listings and links out of the folder answer 404." + tokenHelp,
	SuggestFor: []string{"current"},
	Flags: cli.Flags{
		portFlag(38080),
		bindFlag,
		cli.Bool("share", "Also make the site public until you stop"),
		tokenFlag,
	},
	Run: func(ctx *cli.Context) error {
		root, err := folder(ctx)
		if err != nil {
			return err
		}

		handler := http.FileServer(http.Dir(root))
		if ctx.Bool("share") {
			if handler, err = server.Confined(root); err != nil {
				return fmt.Errorf("cannot resolve %s: %w", root, err)
			}
		}

		site, err := listen(ctx, ctx.String("bind"), handler)
		if err != nil {
			return err
		}

		signals, stop := cli.SignalContext()
		defer stop()

		announce := func() {
			styles.PrintTitle(ctx.Out(), "Static Server")
			styles.PrintKeyValues(ctx.Out(), styles.Pair{Key: "URL", Value: styles.Link(site.url())}, styles.Pair{Key: "Root", Value: root})
		}

		if ctx.Bool("share") {
			return site.share(signals, announce)
		}

		announce()
		server.PrintStop(ctx.Out())

		return site.run(signals)
	},
}

func folder(ctx *cli.Context) (string, error) {
	root, err := filepath.Abs(ctx.Arg(0))
	if err != nil {
		return "", fmt.Errorf("cannot resolve the folder to serve: %w", err)
	}

	info, err := os.Stat(root)
	switch {
	case err == nil && info.IsDir():
		return root, nil
	case ctx.Changed("token"):
		return "", cli.Usagef("the folder to serve does not exist; pass a token as --token=<value>")
	case err != nil:
		return "", fmt.Errorf("%s: %w", root, errors.Unwrap(err))
	}

	return "", fmt.Errorf("%s: not a folder", root)
}

var metricsCmd = cli.Command{
	Use:   "metrics",
	Since: "0.2.0",
	Short: "Serve metrics for Prometheus",
	Long:  "Serve workspace, container and GPU metrics in the format Prometheus reads. Choose the metrics with `--collectors`." + tokenHelp,
	Args:  noArgs,
	Flags: cli.Flags{
		portFlag(config.Load().IntOr("metrics.port", 9100)),
		bindFlag,
		cli.Strings("collectors", metrics.DefaultCollectors(), "Metrics to serve, separated by commas, such as workspace,container.cpu,gpu"),
		tokenFlag,
	},
	Run: func(ctx *cli.Context) error {
		built, err := metrics.BuildRegistry(ctx.Strings("collectors"))
		if err != nil {
			return err
		}

		for _, name := range built.Invalid {
			styles.PrintWarning(ctx.Out(), fmt.Sprintf("Skipping the unknown collector [%s]", name))
		}
		for _, warning := range built.Warnings {
			styles.PrintWarning(ctx.Out(), warning)
		}

		exporter, err := listen(ctx, ctx.String("bind"), promhttp.HandlerFor(built.Registry, promhttp.HandlerOpts{}))
		if err != nil {
			return err
		}

		signals, stop := cli.SignalContext()
		defer stop()

		styles.PrintTitle(ctx.Out(), "Metrics Server")
		styles.PrintKeyValues(ctx.Out(), styles.Pair{Key: "URL", Value: styles.Link(exporter.url())})
		fmt.Fprintln(ctx.Out())
		styles.PrintSubHeader(ctx.Out(), "Collectors")
		styles.PrintBullets(ctx.Out(), built.Expanded)
		server.PrintStop(ctx.Out())

		return exporter.run(signals)
	},
}

//go:embed mcp.md
var mcpGuide string

var mcpCmd = cli.Command{
	Use:   "mcp",
	Since: "0.6.2",
	Short: "Serve the workspace tools to AI agents",
	Long:  "Serve ws-cli commands as tools over the Model Context Protocol (MCP), on 127.0.0.1. Agents get the tools that only read. `WS_AI_MCP_ALLOW_WRITE` adds the others, and `WS_AI_MCP_TOOLS` narrows the list. Use `--stdio` when one agent starts the server itself." + tokenHelp,
	Guide: mcpGuide,
	Args:  noArgs,
	Flags: cli.Flags{
		portFlag(config.Load().IntOr("ai.mcp_port", 7180)),
		cli.Bool("stdio", "Serve one agent on stdin and stdout"),
		tokenFlag,
	},
	Exclusive: [][]string{{"stdio", "token"}, {"stdio", "port"}},
	Run: func(ctx *cli.Context) error {
		settings, warnings := mcp.ResolveSettings()

		tools, unmatched, err := mcp.BuildTools(ctx.Root(), settings)
		if err != nil {
			return err
		}

		access := "read-only"
		if settings.AllowWrite {
			access = "read and write"
		}

		pairs := []styles.Pair{{Key: "Tools", Value: fmt.Sprintf("%d %s", len(tools), styles.Aside(access))}}
		if settings.Tools != nil {
			pairs = append(pairs, styles.Pair{Key: "Filter", Value: strings.Join(settings.Tools, ", ")})
		}

		announce := func(out io.Writer, transport ...styles.Pair) {
			for _, warning := range append(warnings, unmatched...) {
				styles.PrintWarning(out, warning)
			}

			styles.PrintTitle(out, "MCP Server")
			styles.PrintKeyValues(out, append(transport, pairs...)...)
			server.PrintStop(out)
		}

		signals, stop := cli.SignalContext()
		defer stop()
		context.AfterFunc(signals, stop)

		version := ctx.Root().Version

		if ctx.Bool("stdio") {
			announce(ctx.Err(), styles.Pair{Key: "Transport", Value: "stdio"})

			return mcp.Serve(signals, version, tools, ctx.Err())
		}

		shared, err := listen(ctx, "127.0.0.1", mcp.Handler(signals, version, tools, ctx.Out()))
		if err != nil {
			return err
		}
		defer shared.Close()

		shared.handler = http.NewCrossOriginProtection().Handler(shared.handler)
		announce(ctx.Out(), styles.Pair{Key: "Transport", Value: "http"}, styles.Pair{Key: "URL", Value: "http://" + shared.Addr().String() + shared.suffix})

		return shared.run(signals)
	},
}

var Group = cli.Group{
	Use:   "serve",
	Since: "0.2.0",
	Short: "Serve files, metrics or tools over HTTP",
	Long:  "Start a small server: a folder as a website, the workspace metrics, or the workspace tools for AI agents. Each one runs until you stop it.",
	Examples: cli.Examples{
		{Note: "Serve the current folder", Line: "ws-cli serve dir"},
		{Note: "Serve another folder on another port", Line: "ws-cli serve dir ./dist --port 38081"},
		{Note: "Share the current folder until you stop", Line: "ws-cli serve dir --share"},
		{Note: "Serve the workspace tools to AI agents over HTTP", Line: "ws-cli serve mcp"},
		{Note: "Serve them to one agent over stdio", Line: "ws-cli serve mcp --stdio"},
	},
	Commands: []cli.Node{dirCmd, mcpCmd, metricsCmd},
}
