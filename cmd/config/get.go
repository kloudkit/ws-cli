package config

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/logger"
)

var checkCmd = cli.Command{
	Use:   "check <key>",
	Since: "0.8.0",
	Short: "Check whether a setting is set",
	Long:  "Exit 0 when the variable of a setting is set and 1 when it is not. Use it to guard a step in a script. With `--deprecated`, exit 1 with a warning when only the old variable is set, and 2 when both are.",
	Examples: cli.Examples{
		{Note: "Run a step only when a port is set", Line: "ws-cli config check server.port && echo \"set\""},
	},
	Flags: cli.Flags{deprecatedFlag},
	Run: func(ctx *cli.Context) error {
		s, err := parse(ctx)
		if err != nil {
			return err
		}

		deprecated := ctx.String("deprecated")

		switch config.Check(s.variable, deprecated) {
		case config.CheckPreferredSet:
			return nil
		case config.CheckDeprecatedOnly:
			fmt.Fprintln(ctx.Err(), config.DeprecationLine(deprecated, s.variable))
		case config.CheckBothSet:
			return abort(ctx, config.BothSetLine(deprecated, s.variable))
		}

		return cli.Exit(1)
	},
}

var getCmd = cli.Command{
	Use:   "get <key>",
	Since: "0.8.0",
	Short: "Print the value of a setting for scripts",
	Long:  "Print the value of a setting without styling, including the value of a secret. Use `--as` to check its type: a bool prints nothing and exits 0 for true and 1 for false, and a list prints one item per line. An unknown key or an invalid value never exits 0.",
	Examples: cli.Examples{
		{Note: "Read the port", Line: "ws-cli config get server.port"},
		{Note: "Read a value only when someone set it", Line: "ws-cli config get server.port --if-set --or-skip"},
		{Note: "Branch on a boolean", Line: "if ws-cli config get auth.sudo_disable --as bool; then echo \"no sudo\"; fi"},
	},
	Flags: cli.Flags{
		cli.String("as", "", "Read the value as a type: bool, int or list"),
		cli.String("delimiter", "", "Delimiter between list items (default: the one the setting declares)"),
		cli.String("validate", "", "Regular expression that every list item must match in full"),
		cli.Bool("if-set", "Print the value only when its variable is set"),
		deprecatedFlag,
		cli.Bool("or-skip", "Exit 1 and log a skipped line when there is no value"),
	},
	Exclusive: [][]string{{"if-set", "as"}},
	Run: func(ctx *cli.Context) error {
		if ctx.Changed("deprecated") && !ctx.Bool("if-set") {
			return cli.Usagef("--deprecated needs --if-set")
		}

		s, err := find(ctx)
		if err != nil {
			return err
		}

		switch kind := ctx.String("as"); kind {
		case "":
			return s.print(ctx)
		case "bool":
			return s.truth(ctx)
		case "int":
			value, err := s.Int(s.key)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintln(ctx.Out(), value)

			return err
		case "list":
			return s.items(ctx)
		default:
			return cli.Usagef("invalid --as value %q (accepted: bool, int, list)", kind)
		}
	},
}

func (s *setting) skip(ctx *cli.Context) error {
	if ctx.Bool("or-skip") {
		logger.Log(ctx.Err(), "debug", fmt.Sprintf("Skipped: env [%s] not set", s.variable), 1, true)
	}

	return cli.Exit(1)
}

func (s *setting) print(ctx *cli.Context) error {
	gated := ctx.Bool("if-set")

	if gated {
		deprecated := ctx.String("deprecated")

		switch config.Check(s.variable, deprecated) {
		case config.CheckBothSet:
			return abort(ctx, config.BothSetLine(deprecated, s.variable))
		case config.CheckUnset:
			return s.skip(ctx)
		}
	}

	value, err := s.String(s.key)
	if err != nil {
		return err
	}

	if !gated && value == "" && ctx.Bool("or-skip") {
		return s.skip(ctx)
	}

	_, err = fmt.Fprintln(ctx.Out(), value)

	return err
}

func (s *setting) truth(ctx *cli.Context) error {
	value, err := s.String(s.key)
	if err != nil {
		return abort(ctx, err)
	}

	if ctx.Bool("or-skip") && strings.TrimSpace(value) == "" {
		return s.skip(ctx)
	}

	parsed, err := config.ParseBool(value)
	if err != nil {
		return abort(ctx, fmt.Sprintf("env [%s]: %v", s.variable, err))
	}

	if !parsed {
		return cli.Exit(1)
	}

	return nil
}

func (s *setting) items(ctx *cli.Context) error {
	items, err := s.List(s.key, ctx.String("delimiter"))
	if err != nil {
		return err
	}

	pattern := ctx.String("validate")

	legal, err := regexp.Compile("^(?:" + pattern + ")$")
	if err != nil {
		return cli.Usagef("invalid --validate pattern %q: %w", pattern, err)
	}

	for _, item := range items {
		if pattern != "" && !legal.MatchString(item) {
			fmt.Fprintf(ctx.Err(), "Rejected: invalid item [%s]\n", item)
			return cli.Exit(3)
		}
	}

	for _, item := range items {
		fmt.Fprintln(ctx.Out(), item)
	}

	return nil
}
