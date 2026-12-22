package config

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/styles"
)

type entry struct {
	Key         string `json:"key"`
	Variable    string `json:"variable"`
	Type        string `json:"type"`
	Value       string `json:"value"`
	Source      string `json:"source"`
	Secret      bool   `json:"secret"`
	Error       string `json:"error,omitzero"`
	Description string `json:"description"`

	matchesDefault bool
}

func describe(settings config.Settings, property config.Property) entry {
	value, source, err := settings.Resolve(property.Key)

	e := entry{
		Key:            property.Key,
		Variable:       config.Variable(property.Key),
		Type:           property.Type,
		Value:          property.Display(value),
		Source:         string(source),
		Secret:         property.Secret,
		Description:    property.Description,
		matchesDefault: source == config.SourceEnv && property.Default != nil && value == *property.Default,
	}

	if err != nil {
		e.Value, e.Error = "", config.MaskCredentials(err.Error())
	}

	return e
}

func (e entry) shown() string {
	switch {
	case e.Error != "":
		return styles.Error.Render(e.Error)
	case e.Value == "":
		return styles.Aside("unset")
	case e.Value == config.Redacted:
		return styles.Muted.Render(e.Value)
	}

	return e.Value
}

func (e entry) origin() string {
	if e.matchesDefault {
		return e.Source + " " + styles.Aside("matches declared")
	}

	return e.Source
}

var showCmd = cli.Command{
	Use:      "show <key>",
	Since:    "0.8.0",
	Short:    "Show a setting, its source and what it does",
	Long:     "Show the value of a setting, where the value comes from and what the setting does. A secret is redacted. Find the keys with `ws-cli config list`.",
	MCP:      cli.ReadTool(),
	Complete: keys,
	Ask:      "Which setting do you want to see?",
	Result: func(ctx *cli.Context) (cli.Result, error) {
		s, err := find(ctx)
		if err != nil {
			return cli.Result{}, err
		}

		e := describe(s.Settings, s.property)
		if e.Error != "" {
			return cli.Result{}, errors.New(e.Error)
		}

		return cli.Result{Data: e, Text: func(out io.Writer) {
			styles.PrintTitle(out, e.Key, e.Variable)
			styles.PrintMarkdown(out, strings.TrimSpace(e.Description+"\n\n"+s.property.LongDescription))
			fmt.Fprintln(out)
			styles.PrintKeyValues(out, styles.Pair{Key: "Value", Value: e.shown()}, styles.Pair{Key: "Source", Value: e.origin()})
		}}, nil
	},
}

type listing struct {
	Settings   []entry  `json:"settings"`
	Undeclared []string `json:"undeclared"`
}

var listCmd = cli.Command{
	Use:   "list",
	Since: "0.8.0",
	Short: "List every setting and its value",
	Long:  "List every setting with its value and where the value comes from. Secrets are redacted. Variables that start with `WS_` but belong to no setting are named at the end, without their values.",
	Result: func(*cli.Context) (cli.Result, error) {
		reference, err := config.LoadEnvReference()
		if err != nil {
			return cli.Result{}, err
		}

		settings := config.Load()

		found := listing{Undeclared: undeclared(reference)}
		for _, variable := range slices.Sorted(maps.Keys(reference.Properties)) {
			found.Settings = append(found.Settings, describe(settings, reference.Properties[variable]))
		}

		return cli.Result{Data: found, Text: found.print}, nil
	},
}

func undeclared(reference *config.EnvReference) []string {
	names := []string{}
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		_, known := reference.Properties[name]
		_, old := reference.Deprecations[name]

		if strings.HasPrefix(name, "WS_") && !strings.HasPrefix(name, "WS__INTERNAL_") && !known && !old {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	slices.Sort(names)

	return names
}

func (l listing) print(out io.Writer) {
	table := styles.NewTable("Key", "Value", "Source").Title("Settings", len(l.Settings))
	for _, e := range l.Settings {
		table.Rows([]string{e.Key, e.shown(), e.origin()})
	}
	table.Print(out)

	if len(l.Undeclared) > 0 {
		styles.PrintTitle(out, "Undeclared Variables", len(l.Undeclared))
		styles.PrintBullets(out, l.Undeclared)
	}
}
