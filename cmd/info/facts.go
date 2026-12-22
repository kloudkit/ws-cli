package info

import (
	"io"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/logger"
	"github.com/kloudkit/ws-cli/internals/net"
	"github.com/kloudkit/ws-cli/internals/path"
	"github.com/kloudkit/ws-cli/internals/styles"
)

func fact(title, kind, label, value string) cli.Result {
	pairs := []styles.Pair{{Key: label, Value: value}}
	if kind != "" {
		pairs = append([]styles.Pair{{Key: "Type", Value: kind}}, pairs...)
	}

	return cli.Result{
		Raw:  value + "\n",
		Data: map[string]string{strings.ToLower(label): value},
		Text: func(out io.Writer) {
			styles.PrintTitle(out, title)
			styles.PrintKeyValues(out, pairs...)
		},
	}
}

func factCmd(use, short, long, title, label string, read func() (string, error)) cli.Command {
	return cli.Command{
		Use: use, Since: "0.8.0", Short: short, Long: long, Raw: true, MCP: cli.ReadTool(),
		Result: func(*cli.Context) (cli.Result, error) {
			value, err := read()
			return fact(title, "", label, value), err
		},
	}
}

var ipGroup = cli.Group{
	Use:   "ip",
	Since: "0.8.0",
	Short: "Show the IP addresses of the workspace",
	Long:  "Show the IP address of the workspace container or of the node it runs on.",
	Commands: []cli.Node{
		factCmd("internal", "Show the IP address of the workspace", "Show the IP address of the workspace container. Other containers on its network reach it there.", "Internal IP Address", "Address", net.GetInternalIP),
		factCmd("node", "Show the IP address of the node", "Show the IP address of the machine that runs the workspace, which is the default gateway of the container.", "Node IP Address", "Address", net.GetNodeIP),
	},
}

var logPathCmd = cli.Command{
	Use:      "log <name>",
	Since:    "0.8.0",
	Short:    "Show the path of a log file",
	Long:     "Show the path of a workspace log: main, metrics, mcp, docker or cloudflared. Use `ws-cli logs` to read it.",
	Raw:      true,
	MCP:      cli.ReadTool(),
	Complete: func(*cli.Context) []string { return logger.Names() },
	Ask:      "Which log do you want the path of?",
	Result: func(ctx *cli.Context) (cli.Result, error) {
		if !slices.Contains(logger.Names(), ctx.Arg(0)) {
			return cli.Result{}, cli.Usagef("unknown log %q (valid: %s)", ctx.Arg(0), strings.Join(logger.Names(), ", "))
		}

		file, err := logger.Path(ctx.Arg(0))
		return fact("Log Path", ctx.Arg(0), "Path", file), err
	},
}

var vscodeSettingsCmd = cli.Command{
	Use:   "vscode-settings",
	Since: "0.8.0",
	Short: "Show the path of the VS Code settings file",
	Long:  "Show the path of your VS Code settings file. Use `--workspace` for the one of the workspace folder.",
	Flags: cli.Flags{cli.Bool("workspace", "Show the path of the workspace settings instead").ForAgents()},
	Raw:   true,
	MCP:   cli.ReadTool(),
	Result: func(ctx *cli.Context) (cli.Result, error) {
		if ctx.Bool("workspace") {
			return fact("VS Code Settings Path", "Workspace", "Path", "/workspace/.vscode/settings.json"), nil
		}

		return fact("VS Code Settings Path", "User", "Path", path.GetHomeDirectory("/.local/share/ws-server/User/settings.json")), nil
	},
}

var pathGroup = cli.Group{
	Use:   "path",
	Since: "0.8.0",
	Short: "Show the paths of the workspace",
	Long:  "Show the path of the workspace root, a log file or the VS Code settings file.",
	Commands: []cli.Node{
		factCmd("home", "Show the path of the workspace root", "Show the folder the editor opens, which `WS_SERVER_ROOT` sets.", "Workspace Home Path", "Path", func() (string, error) {
			return config.Load().String("server.root")
		}),
		logPathCmd,
		vscodeSettingsCmd,
	},
}
