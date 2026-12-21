package serve

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	portcmd "github.com/kloudkit/ws-cli/cmd/port"
	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/kloudkit/ws-cli/internals/metrics"
	"github.com/kloudkit/ws-cli/internals/port"
	"github.com/kloudkit/ws-cli/internals/server"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
)

var currentCmd = cli.New("current", "0.2.0", "Serve current directory as a static site",
	"Serve the current directory over HTTP as a static site, a quick way to preview built files. With --share the site is also public on its proxy-domain host until you stop it.",
	func(cmd *cobra.Command, args []string) error {
		root, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("error getting current directory: %w", err)
		}

		announce := func(out io.Writer, url string) {
			styles.PrintTitle(out, "Static Server")
			styles.PrintKeyValues(out, styles.Pair{Key: "URL", Value: url}, styles.Pair{Key: "Root", Value: root})
		}

		if cli.Bool(cmd, "share") {
			return serveShared(cmd, root, announce)
		}

		return serve(cmd, http.FileServer(http.Dir(root)), announce)
	})

var metricsCmd = cli.New("metrics", "0.2.0", "Start the Prometheus metrics server",
	"Serve workspace and container metrics in the Prometheus exposition format, from the collectors chosen with --collectors.",
	func(cmd *cobra.Command, args []string) error {
		collectors, _ := cmd.Flags().GetStringSlice("collectors")

		result, err := metrics.BuildRegistry(collectors)
		if err != nil {
			return err
		}

		for _, c := range result.Invalid {
			styles.PrintWarning(cmd.OutOrStdout(), fmt.Sprintf("Unknown collector '%s', skipping", c))
		}
		for _, w := range result.Warnings {
			styles.PrintWarning(cmd.OutOrStdout(), w)
		}

		return serve(cmd, promhttp.HandlerFor(result.Registry, promhttp.HandlerOpts{}), func(out io.Writer, url string) {
			styles.PrintTitle(out, "Metrics Server")
			styles.PrintKeyValues(out, styles.Pair{Key: "URL", Value: url})
			fmt.Fprintln(out)
			styles.PrintSubHeader(out, "Collectors")
			styles.PrintBullets(out, result.Expanded)
		})
	})

var mcpCmd = cli.New("mcp", "0.6.2", "Serve the workspace tools to AI agents over MCP",
	"Run a Model Context Protocol server for the AI agents in the workspace: one shared server over streamable HTTP on 127.0.0.1 by default, or with --stdio a server on stdin and stdout for a single agent to start. Its tools are the ws-cli commands that opt in: read-only ones by default, the ones that act on the workspace too with WS_AI_MCP_ALLOW_WRITE, narrowed to the groups or tools named in WS_AI_MCP_TOOLS.",
	func(cmd *cobra.Command, args []string) error {
		settings, warnings := mcp.ResolveSettings()

		tools, unmatched, err := mcp.BuildTools(cmd.Root(), settings)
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

		ctx, stop := cli.SignalContext()
		defer stop()
		context.AfterFunc(ctx, stop)

		if cli.Bool(cmd, "stdio") {
			announce(cmd.ErrOrStderr(), styles.Pair{Key: "Transport", Value: "stdio"})

			return mcp.Serve(ctx, cmd.Root().Version, tools, cmd.ErrOrStderr())
		}

		out := cmd.OutOrStdout()

		config, handler, suffix, err := configure(cmd, mcp.Handler(ctx, cmd.Root().Version, tools, out))
		if err != nil {
			return err
		}

		listener, err := server.Listen(config)
		if err != nil {
			return err
		}
		defer listener.Close()

		announce(out, styles.Pair{Key: "Transport", Value: "http"}, styles.Pair{Key: "URL", Value: "http://" + listener.Addr().String() + suffix})

		return server.Handle(ctx, listener, http.NewCrossOriginProtection().Handler(handler), out)
	})

var ServeCmd = cli.Group("serve", "0.2.0", "Serve internal assets",
	"Run a small local server: the current directory as a static site, the Prometheus metrics, or the workspace tools for AI agents over MCP.",
	`# Serve the current directory
ws-cli serve current

# Serve on a custom port
ws-cli serve current --port 38081

# Serve it and make it public on its proxy-domain host until Ctrl+C
ws-cli serve current --share

# Serve the workspace tools to every AI agent over HTTP on 127.0.0.1
ws-cli serve mcp

# Serve them to one AI agent that starts the server over stdio
ws-cli serve mcp --stdio`,
	currentCmd, mcpCmd, metricsCmd)

func configure(cmd *cobra.Command, handler http.Handler) (server.Config, http.Handler, string, error) {
	config := server.Config{Port: cli.Int(cmd, "port"), Bind: cmp.Or(cli.String(cmd, "bind"), "127.0.0.1")}
	if !cmd.Flags().Changed("token") {
		return config, handler, "", nil
	}

	value := cli.String(cmd, "token")
	token, err := server.ResolveToken(value)
	if err != nil {
		return config, nil, "", err
	}

	suffix := ""
	if value == "auto" {
		suffix = "?token=" + url.QueryEscape(token)
	}

	return config, server.Gate(handler, token), suffix, nil
}

func serve(cmd *cobra.Command, handler http.Handler, announce func(io.Writer, string)) error {
	config, handler, suffix, err := configure(cmd, handler)
	if err != nil {
		return err
	}

	return server.Serve(config, handler, cmd.OutOrStdout(), func(url string) { announce(cmd.OutOrStdout(), url+suffix) })
}

func serveShared(cmd *cobra.Command, root string, announce func(io.Writer, string)) error {
	handler, err := server.Confined(root)
	if err != nil {
		return fmt.Errorf("error resolving %s: %w", root, err)
	}

	config, handler, suffix, err := configure(cmd, handler)
	if err != nil {
		return err
	}

	listener, err := server.Listen(config)
	if err != nil {
		return err
	}
	defer listener.Close()

	ctx, stop := cli.SignalContext()
	defer stop()

	holding, stopHolding := context.WithCancel(ctx)
	defer stopHolding()

	serving, stopServing := context.WithCancel(context.Background())
	served := make(chan error, 1)

	out := cmd.OutOrStdout()
	number := listener.Addr().(*net.TCPAddr).Port

	go func() {
		served <- server.Handle(serving, listener, handler, out)
		stopHolding()
	}()

	shared := false
	by, err := port.Hold(holding, number, func(event port.Event) {
		shared = true
		announce(out, server.DisplayURL(listener.Addr())+suffix)
		fmt.Fprintln(out)
		for i := range event.URLs {
			event.URLs[i] += suffix
		}
		portcmd.PrintShared(out, event)
		server.PrintStop(out)
	})

	stopServing()
	if serveErr := <-served; serveErr != nil {
		return serveErr
	}

	if err != nil {
		return err
	}

	portcmd.PrintEnded(out, number, by, shared)

	return nil
}

func noArgs(_ *cobra.Command, args []string) error {
	if len(args) > 0 {
		return errors.New("accepts no arguments; pass a token as --token=<value>")
	}

	return nil
}

func init() {
	currentCmd.Flags().IntP("port", "p", 38080, "Port to serve assets on")
	currentCmd.Flags().Bool("share", false, "Also make the site public on its proxy-domain host until you stop; dotfiles, directory listings and links leaving the folder answer 404")
	for _, cmd := range []*cobra.Command{currentCmd, metricsCmd} {
		cmd.Flags().String("bind", "0.0.0.0", "Bind address")
	}
	for _, cmd := range []*cobra.Command{currentCmd, metricsCmd, mcpCmd} {
		cmd.Args = noArgs
		cmd.Flags().String("token", "", "Answer only requests that carry a token: the bare flag (auto) generates one and adds it to the printed URL, --token=<value> uses that value, --token=file:<path> reads it from a file; an inline value is readable by every container user in /proc/<pid>/cmdline, so use file: for a value you set")
		cmd.Flags().Lookup("token").NoOptDefVal = "auto"
	}
	metricsCmd.Flags().IntP("port", "p", metrics.DefaultPort(), "Port to serve metrics on")
	metricsCmd.Flags().StringSlice("collectors", metrics.DefaultCollectors(), "Comma-separated list of collectors to enable (e.g., workspace,container.cpu,gpu)")
	mcpCmd.Flags().IntP("port", "p", mcp.DefaultPort(), "Port to serve MCP on 127.0.0.1")
	mcpCmd.Flags().Bool("stdio", false, "Serve one agent on stdin and stdout instead of HTTP")
	mcpCmd.MarkFlagsMutuallyExclusive("stdio", "token")
	mcpCmd.MarkFlagsMutuallyExclusive("stdio", "port")
}
