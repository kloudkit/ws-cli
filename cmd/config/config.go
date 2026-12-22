package config

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
)

var deprecatedFlag = cli.String("deprecated", "", "Deprecated WS_* variable that also counts as set")

type setting struct {
	config.Settings
	property config.Property
	key      string
	variable string
}

func parse(ctx *cli.Context) (*setting, error) {
	key := ctx.Arg(0)
	if !strings.Contains(key, ".") || strings.HasPrefix(key, "WS_") {
		return nil, abort(ctx, fmt.Sprintf("Use dotted key [%s] instead of [%s]", dotted(key), key))
	}

	return &setting{Settings: config.Load(), key: key, variable: config.Variable(key)}, nil
}

func dotted(key string) string {
	return strings.Replace(strings.ToLower(strings.TrimPrefix(key, "WS_")), "_", ".", 1)
}

func find(ctx *cli.Context) (*setting, error) {
	s, err := parse(ctx)
	if err != nil {
		return nil, err
	}

	property, declared, err := s.Property(s.key)
	if err != nil {
		if ctx.String("as") == "bool" {
			return nil, abort(ctx, err)
		}

		return nil, err
	}

	if !declared {
		return nil, abort(ctx, fmt.Sprintf("Unknown env var [%s]", s.key))
	}

	s.property = property

	return s, nil
}

func keys(*cli.Context) []string {
	reference, err := config.LoadEnvReference()
	if err != nil {
		return nil
	}

	var found []string
	for _, property := range reference.Properties {
		found = append(found, property.Group+"."+property.Name+"\t"+property.Description)
	}

	slices.Sort(found)

	return found
}

func abort(ctx *cli.Context, message any) error {
	fmt.Fprintln(ctx.Err(), message)

	return cli.Exit(2)
}

//go:embed config.md
var configGuide string

var Group = cli.Group{
	Use:        "config",
	Since:      "0.8.0",
	Short:      "Read the settings of the workspace",
	Long:       "Look up the settings of the workspace by their dotted key, such as `server.port` for `WS_SERVER_PORT`. Use `show` and `list` to read them yourself, and `get` and `check` in scripts.",
	Guide:      configGuide,
	SuggestFor: []string{"show"},
	Examples: cli.Examples{
		{Note: "List every setting with its value", Line: "ws-cli config list"},
		{Note: "Show one setting with its source and description", Line: "ws-cli config show server.port"},
		{Note: "Read a value in a script", Line: "port=$(ws-cli config get server.port)"},
	},
	Commands: []cli.Node{checkCmd, getCmd, listCmd, showCmd},
}
