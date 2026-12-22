package show

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/logger"
	"github.com/kloudkit/ws-cli/internals/net"
	"github.com/kloudkit/ws-cli/internals/path"
	"github.com/kloudkit/ws-cli/internals/styles"
)

var envCmd = cli.Command{
	Use:   "env <KEY>",
	Since: "0.2.0",
	Short: "Display the resolved value of a workspace environment variable",
	Long:  "Resolve a setting by its dotted key (server.port) and print it with its source and description. The value of a secret setting is shown redacted.",
	Flags: cli.Flags{
		cli.Bool("value", "Emit just the raw resolved value as a single line, for scripts"),
		cli.String("as", "", "Validate the shape and emit as one of: bool, int, list (mutex with --value)"),
		cli.Bool("check", "Check whether the variable (or its --deprecated alias) is set, so a startup script can guard on it"),
		cli.String("delimiter", "", "Override delimiter for --as=list (defaults to YAML delimiter or space)"),
		cli.String("deprecated", "", "Deprecated alias paired with --check"),
		cli.Bool("or-skip", "Exit 1 (not error) on the natural absence of the chosen projection"),
		cli.String("validate", "", "Anchored regex each --as=list token must full-match; rejects fail-closed"),
	},
	Exclusive: [][]string{{"value", "as"}, {"as", "check"}},
	MCP:       cli.ReadTool(),
	Run: func(ctx *cli.Context) error {
		s, err := parse(ctx)
		if err != nil {
			return err
		}

		if ctx.Bool("check") && !ctx.Bool("value") {
			return s.check()
		}

		if err := s.declared(); err != nil {
			return err
		}

		switch {
		case ctx.Bool("check"):
			return s.gate()
		case ctx.Bool("value"):
			return s.print(ctx.Bool("or-skip"))
		case ctx.String("as") != "":
			return s.convert(ctx.String("as"))
		}

		return s.describe()
	},
}

type setting struct {
	ctx      *cli.Context
	settings config.Settings
	property config.Property
	key      string
	variable string
}

func parse(ctx *cli.Context) (*setting, error) {
	key := ctx.Arg(0)
	if !strings.Contains(key, ".") || strings.HasPrefix(key, "WS_") {
		fmt.Fprintf(ctx.Err(), "Use dotted key [%s] instead of [%s]\n", dotted(key), key)
		return nil, cli.Exit(2)
	}

	return &setting{ctx: ctx, settings: config.Load(), key: key, variable: config.Variable(key)}, nil
}

func dotted(key string) string {
	return strings.Replace(strings.ToLower(strings.TrimPrefix(key, "WS_")), "_", ".", 1)
}

func (s *setting) declared() error {
	property, declared, err := s.settings.Property(s.key)
	if err != nil {
		if s.ctx.String("as") == "bool" {
			return s.abort(err)
		}

		return err
	}

	if !declared {
		return s.abort(fmt.Sprintf("Unknown env var [%s]", s.key))
	}

	s.property = property

	return nil
}

func (s *setting) abort(message any) error {
	fmt.Fprintln(s.ctx.Err(), message)

	return cli.Exit(2)
}

func (s *setting) skip() error {
	if s.ctx.Bool("or-skip") {
		logger.Log(s.ctx.Err(), "debug", fmt.Sprintf("Skipped: env [%s] not set", s.variable), 1, true)
	}

	return cli.Exit(1)
}

func (s *setting) check() error {
	deprecated := s.ctx.String("deprecated")

	switch config.Check(s.variable, deprecated) {
	case config.CheckPreferredSet:
		return nil
	case config.CheckDeprecatedOnly:
		fmt.Fprintln(s.ctx.Err(), config.DeprecationLine(deprecated, s.variable))
	case config.CheckBothSet:
		return s.abort(config.BothSetLine(deprecated, s.variable))
	}

	return cli.Exit(1)
}

func (s *setting) gate() error {
	deprecated := s.ctx.String("deprecated")

	switch config.Check(s.variable, deprecated) {
	case config.CheckBothSet:
		return s.abort(config.BothSetLine(deprecated, s.variable))
	case config.CheckUnset:
		return s.skip()
	}

	return s.print(false)
}

func (s *setting) print(orSkip bool) error {
	value, err := s.settings.String(s.key)
	if err != nil {
		return err
	}

	if orSkip && value == "" {
		return s.skip()
	}

	fmt.Fprintln(s.ctx.Out(), value)

	return nil
}

func (s *setting) convert(kind string) error {
	switch kind {
	case "bool":
		return s.truth()
	case "int":
		value, err := s.settings.Int(s.key)
		if err != nil {
			return err
		}

		fmt.Fprintln(s.ctx.Out(), value)

		return nil
	case "list":
		return s.list()
	}

	return cli.Usagef("invalid --as value %q (accepted: bool, int, list)", kind)
}

func (s *setting) truth() error {
	value, err := s.settings.String(s.key)
	if err != nil {
		return s.abort(err)
	}

	if s.ctx.Bool("or-skip") && strings.TrimSpace(value) == "" {
		return s.skip()
	}

	parsed, err := config.ParseBool(value)
	if err != nil {
		return s.abort(fmt.Sprintf("env [%s]: %v", s.variable, err))
	}

	if !parsed {
		return cli.Exit(1)
	}

	return nil
}

func (s *setting) list() error {
	items, err := s.settings.List(s.key, s.ctx.String("delimiter"))
	if err != nil {
		return err
	}

	if pattern := s.ctx.String("validate"); pattern != "" {
		legal, err := regexp.Compile("^(?:" + pattern + ")$")
		if err != nil {
			return cli.Usagef("invalid --validate pattern %q: %w", pattern, err)
		}

		for _, item := range items {
			if !legal.MatchString(item) {
				fmt.Fprintf(s.ctx.Err(), "Rejected: invalid item [%s]\n", item)
				return cli.Exit(3)
			}
		}
	}

	for _, item := range items {
		fmt.Fprintln(s.ctx.Out(), item)
	}

	return nil
}

func (s *setting) describe() error {
	value, source, err := s.settings.Resolve(s.key)
	if err != nil {
		return err
	}

	out := s.ctx.Out()
	styles.PrintTitle(out, s.key, s.variable)

	for i, text := range []string{s.property.Description, s.property.LongDescription} {
		if text == "" {
			continue
		}

		if i > 0 {
			fmt.Fprintln(out)
		}

		styles.PrintMarkdown(out, text)
	}

	fmt.Fprintln(out)
	styles.PrintKeyValues(out,
		styles.Pair{Key: "Value", Value: shown(s.property, value)},
		styles.Pair{Key: "Source", Value: sourceLabel(s.property, source, value)},
	)

	return nil
}

func shown(property config.Property, value string) string {
	switch display := property.Display(value); display {
	case "":
		return styles.Aside("unset")
	case config.Redacted:
		return styles.Muted.Render(display)
	default:
		return display
	}
}

func sourceLabel(property config.Property, source config.ResolveSource, value string) string {
	label := source.Label()
	if source == config.SourceEnv && property.Default != nil && value == *property.Default {
		label += " " + styles.Aside("matches declared")
	}

	return label
}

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
		Use: use, Since: "0.2.0", Short: short, Long: long, Raw: true, MCP: cli.ReadTool(),
		Result: func(*cli.Context) (cli.Result, error) {
			value, err := read()
			return fact(title, "", label, value), err
		},
	}
}

var (
	ipInternalCmd = factCmd("internal", "Display the internal IP address", "Print the workspace container's internal IP address.", "Internal IP Address", "Address", net.GetInternalIP)
	ipNodeCmd     = factCmd("node", "Display the node/host IP address", "Print the IP address of the node hosting the workspace.", "Node IP Address", "Address", net.GetNodeIP)
	pathHomeCmd   = factCmd("home", "Display the workspace home path", "Print the workspace home (server root) path.", "Workspace Home Path", "Path", func() (string, error) {
		return config.Load().String("server.root")
	})
)

var pathLogCmd = cli.Command{
	Use:   "log <NAME>",
	Since: "0.8.0",
	Short: "Display the path of a workspace log file",
	Long:  "Print the path of a workspace daemon's log file under the logging directory: main, metrics, mcp, docker or cloudflared.",
	Raw:   true,
	MCP:   cli.ReadTool(),
	Result: func(ctx *cli.Context) (cli.Result, error) {
		file, err := logger.Path(ctx.Arg(0))
		return fact("Log Path", ctx.Arg(0), "Path", file), err
	},
}

var pathVscodeCmd = cli.Command{
	Use:   "vscode-settings",
	Since: "0.2.0",
	Short: "Display the VS Code settings path",
	Long:  "Print the path to the VS Code settings file: the user file by default, or the folder's with --workspace.",
	Flags: cli.Flags{cli.Bool("workspace", "Get the workspace settings").ForAgents()},
	Raw:   true,
	MCP:   cli.ReadTool(),
	Result: func(ctx *cli.Context) (cli.Result, error) {
		if ctx.Bool("workspace") {
			return fact("VS Code Settings Path", "Workspace", "Path", "/workspace/.vscode/settings.json"), nil
		}

		return fact("VS Code Settings Path", "User", "Path", path.GetHomeDirectory("/.local/share/ws-server/User/settings.json")), nil
	},
}

var Group = cli.Group{
	Use:   "show",
	Since: "0.2.0",
	Short: "Display information about the current workspace instance",
	Long:  "Resolve and print facts about this workspace instance: settings, IP addresses, and paths. --raw drops the styling for use in scripts.",
	Examples: cli.Examples{
		{Note: "Resolve a setting by its dotted key", Line: "ws-cli show env server.port"},
		{Note: "Reverse-tunnel a local port to the workspace node", Line: `ws_node_ip=$(ws-cli show ip node --raw); ssh -N -R "3001:${ws_node_ip}:3001" "${ws_node_ip}"`},
	},
	Commands: []cli.Node{
		envCmd,
		cli.Group{
			Use:      "ip",
			Since:    "0.2.0",
			Short:    "Display IP addresses",
			Long:     "Print the workspace's IP addresses: the internal container address or the node it runs on.",
			Commands: []cli.Node{ipInternalCmd, ipNodeCmd},
		},
		cli.Group{
			Use:      "path",
			Since:    "0.2.0",
			Short:    "Display various paths",
			Long:     "Print well-known workspace paths: the home root, a daemon's log file or the VS Code settings file.",
			Commands: []cli.Node{pathHomeCmd, pathLogCmd, pathVscodeCmd},
		},
	},
}
