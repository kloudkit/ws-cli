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
	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/kloudkit/ws-cli/internals/metrics"
	"github.com/kloudkit/ws-cli/internals/server"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
)

var (
	bindFlag  = cli.String("bind", "0.0.0.0", "Bind address")
	tokenFlag = cli.String("token", "", "Answer only requests that carry a token: the bare flag (auto) generates one and adds it to the printed URL, --token=<value> uses that value, --token=file:<path> reads it from a file; an inline value is readable by every container user in /proc/<pid>/cmdline, so use file: for a value you set").Bare("auto")
)

func portFlag(port int, usage string) cli.Flag { return cli.Int("port", port, usage) }

func noArgs(_ *cobra.Command, args []string) error {
	if len(args) > 0 {
		return cli.Usagef("accepts no arguments; pass a token as --token=<value>")
	}

	return nil
}

var dirCmd = cli.Command{
	Use:        "dir [path]",
	Since:      "0.8.0",
	Short:      "Serve a folder as a static site",
	Long:       "Serve a folder over HTTP, the current one by default. Use it to preview built files. With `--share` the site is also public on its proxy-domain host until you stop it.",
	SuggestFor: []string{"current"},
	Flags: cli.Flags{
		portFlag(38080, "Port to serve assets on"),
		bindFlag,
		cli.Bool("share", "Also make the site public on its proxy-domain host until you stop; dotfiles, directory listings and links leaving the folder answer 404"),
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
				return fmt.Errorf("error resolving %s: %w", root, err)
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
	Short: "Start the Prometheus metrics server",
	Long:  "Serve workspace and container metrics in the Prometheus exposition format, from the collectors chosen with --collectors.",
	Args:  noArgs,
	Flags: cli.Flags{
		portFlag(metrics.DefaultPort(), "Port to serve metrics on"),
		bindFlag,
		cli.Strings("collectors", metrics.DefaultCollectors(), "Comma-separated list of collectors to enable (e.g., workspace,container.cpu,gpu)"),
		tokenFlag,
	},
	Run: func(ctx *cli.Context) error {
		built, err := metrics.BuildRegistry(ctx.Strings("collectors"))
		if err != nil {
			return err
		}

		for _, name := range built.Invalid {
			styles.PrintWarning(ctx.Out(), fmt.Sprintf("Unknown collector '%s', skipping", name))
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
	Short: "Serve the workspace tools to AI agents over MCP",
	Long:  "Run a Model Context Protocol server for the AI agents in the workspace: one shared server over streamable HTTP on 127.0.0.1 by default, or with --stdio a server on stdin and stdout for a single agent to start. Its tools are the ws-cli commands that opt in: read-only ones by default, the ones that act on the workspace too with WS_AI_MCP_ALLOW_WRITE, narrowed to the groups or tools named in WS_AI_MCP_TOOLS.",
	Guide: mcpGuide,
	Args:  noArgs,
	Flags: cli.Flags{
		portFlag(mcp.DefaultPort(), "Port to serve MCP on 127.0.0.1"),
		cli.Bool("stdio", "Serve one agent on stdin and stdout instead of HTTP"),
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
	Short: "Serve internal assets",
	Long:  "Run a small local server: the current directory as a static site, the Prometheus metrics, or the workspace tools for AI agents over MCP.",
	Examples: cli.Examples{
		{Note: "Serve the current directory", Line: "ws-cli serve dir"},
		{Note: "Serve on a custom port", Line: "ws-cli serve dir --port 38081"},
		{Note: "Serve it and make it public on its proxy-domain host until Ctrl+C", Line: "ws-cli serve dir --share"},
		{Note: "Serve the workspace tools to every AI agent over HTTP on 127.0.0.1", Line: "ws-cli serve mcp"},
		{Note: "Serve them to one AI agent that starts the server over stdio", Line: "ws-cli serve mcp --stdio"},
	},
	Commands: []cli.Node{dirCmd, mcpCmd, metricsCmd},
}
