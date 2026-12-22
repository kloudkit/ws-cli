package feature

import (
	"cmp"
	_ "embed"
	"fmt"
	"io"
	"slices"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/features"
	"github.com/kloudkit/ws-cli/internals/path"
	"github.com/kloudkit/ws-cli/internals/styles"
)

const scaffoldTemplate = `---
- name: Install %s
  gather_facts: false
  hosts: workspace

  tasks:
    - name: Say hello
      ansible.builtin.debug:
        msg: Hello world! 👋
`

var rootFlag = func() cli.Flag {
	root, _ := config.Load().String("features.dir")

	return cli.String("root", root, "Read the features from this folder only")
}()

var storeFlag = cli.Bool("store", "Also read the feature stores")

func featureDirs(ctx *cli.Context) []string {
	root := ctx.String("root")
	if ctx.Changed("root") {
		return []string{root}
	}

	return []string{root, path.GetHomeDirectory(".ws", "features.d")}
}

func names(ctx *cli.Context) []string {
	found, err := features.ListFeatures(featureDirs(ctx))
	if err != nil {
		return nil
	}

	names := make([]string, len(found.Features))
	for i, feature := range found.Features {
		names[i] = feature.Name + "\t" + feature.Description
	}

	return names
}

func installFlags() cli.Flags {
	flags := cli.Flags{rootFlag, cli.Map("opt", "Set an option of the feature, as key=value")}
	for _, section := range features.SkippableSections {
		flags = append(flags, cli.Bool(section.Flag, section.Desc))
	}

	return flags
}

//go:embed install.md
var installGuide string

var installCmd = cli.Command{
	Use:      "install <name>",
	Since:    "0.2.0",
	Short:    "Install a feature",
	Long:     "Install a feature by running its playbook. A name without a local playbook is installed from the feature stores. Set its options with `--opt`, and leave out parts of it with the `--skip-*` flags.",
	Guide:    installGuide,
	Flags:    installFlags(),
	Complete: names,
	Ask:      "Which feature do you want to install?",
	Run: func(ctx *cli.Context) error {
		name := ctx.Arg(0)

		featurePath, err := resolveFeature(ctx, name)
		if err != nil {
			return err
		}

		if _, err := features.ParseFeatureFile(featurePath); err != nil {
			return fmt.Errorf("cannot install the feature: %w", err)
		}

		styles.PrintTitle(ctx.Out(), "Installing "+name)

		if err := features.RunPlaybook(featurePath, buildVars(ctx)); err != nil {
			return fmt.Errorf("cannot install the feature: %w", err)
		}

		styles.PrintSuccess(ctx.Out(), "Feature installed", styles.Pair{Key: "Feature", Value: name})

		return nil
	},
}

func resolveFeature(ctx *cli.Context, name string) (string, error) {
	featurePath, err := features.ResolveFeaturePath(featureDirs(ctx), name)
	if err != nil && !ctx.Changed("root") && features.HasStores() {
		return features.InstallFromStore(name)
	}

	return featurePath, err
}

func buildVars(ctx *cli.Context) map[string]any {
	vars := map[string]any{}
	for key, value := range ctx.Map("opt") {
		vars[key] = value
	}

	for _, section := range features.SkippableSections {
		if ctx.Bool(section.Flag) {
			vars[section.Key] = "true"
		}
	}

	return vars
}

var listCmd = cli.Command{
	Use:     "list",
	Since:   "0.2.0",
	Short:   "List the features you can install",
	Long:    "List the features you can install, with a note on the ones that did not ship with the workspace.",
	Aliases: []string{"ls"},
	Flags:   cli.Flags{rootFlag, storeFlag},
	MCP:     cli.ReadTool(),
	Busy:    "Reading the features",
	Result: func(ctx *cli.Context) (cli.Result, error) {
		found, err := features.ListFeatures(featureDirs(ctx))
		if err != nil {
			return cli.Result{}, fmt.Errorf("cannot list the features: %w", err)
		}

		if ctx.Bool("store") {
			remote, err := features.StoreFeatures()
			if err != nil {
				found.Warnings = append(found.Warnings, err.Error())
			}
			found.Features = features.Merge(found.Features, remote)
		}

		if len(found.Features) == 0 {
			empty := cli.Empty(found.Features, "No features found")
			empty.Warnings = found.Warnings

			return empty, nil
		}

		return cli.Result{Data: found.Features, Text: func(out io.Writer) { printFeatures(out, found.Features) }, Warnings: found.Warnings}, nil
	},
}

func printFeatures(out io.Writer, found []*features.Feature) {
	items := make([]styles.DescriptionItem, len(found))
	for i, f := range found {
		items[i] = styles.DescriptionItem{Name: f.Name, Description: f.Description}
		if f.Source != features.SourceSystem {
			items[i].Description += " " + styles.Aside(string(f.Source))
		}
	}

	styles.PrintTitle(out, "Features Available", len(items))
	styles.PrintList(out, items)
	styles.PrintHints(out,
		styles.Hint{Command: "ws-cli feature install <name>", Description: "Install a feature"},
		styles.Hint{Command: "ws-cli feature show <name>", Description: "Show a feature and its options"},
	)
}

var showCmd = cli.Command{
	Use:        "show <name>",
	Since:      "0.8.0",
	SuggestFor: []string{"info"},
	Short:      "Show a feature and its options",
	Long:       "Show what a feature installs and the options it accepts, each with its default.",
	Flags:      cli.Flags{rootFlag, storeFlag},
	MCP:        cli.ReadTool(),
	Complete:   names,
	Ask:        "Which feature do you want to see?",
	Busy:       "Reading the feature",
	Result: func(ctx *cli.Context) (cli.Result, error) {
		var warnings []string

		feature, err := features.InfoFeature(featureDirs(ctx), ctx.Arg(0))
		if err != nil && ctx.Bool("store") {
			remote, storeErr := features.StoreFeatures()
			if storeErr != nil {
				warnings = append(warnings, storeErr.Error())
			}
			if i := slices.IndexFunc(remote, func(f *features.Feature) bool { return f.Name == ctx.Arg(0) }); i >= 0 {
				feature, err = remote[i], nil
			}
		}
		if err != nil {
			return cli.Result{Warnings: warnings}, fmt.Errorf("cannot show the feature: %w", err)
		}

		return cli.Result{Data: feature, Text: func(out io.Writer) { printFeature(out, feature) }, Warnings: warnings}, nil
	},
}

func printFeature(out io.Writer, feature *features.Feature) {
	styles.PrintTitle(out, feature.Name)
	styles.PrintText(out, feature.Description)

	if len(feature.Options) == 0 {
		return
	}

	options := make([]styles.Pair, len(feature.Options))
	for i, option := range feature.Options {
		options[i] = styles.Pair{Key: option.Name, Value: option.Default}
	}

	fmt.Fprintln(out)
	styles.PrintSubHeader(out, "Options")
	styles.PrintKeyValues(out, options...)
}

type store struct {
	URL       string `json:"url"`
	Reachable bool   `json:"reachable"`
	Error     string `json:"error,omitzero"`
}

var storesCmd = cli.Command{
	Use:   "stores",
	Since: "0.8.0",
	Short: "List the feature stores and their state",
	Long:  "List the stores in `WS_FEATURES_STORES` in the order they are searched, and whether each one answers.",
	MCP:   cli.ReadTool().When("features.stores"),
	Busy:  "Asking the feature stores",
	Result: func(*cli.Context) (cli.Result, error) {
		channels, err := features.Stores()
		if err != nil {
			return cli.Result{}, err
		}

		if len(channels) == 0 {
			return cli.Result{Data: []store{}, Warnings: []string{features.ErrNoStores.Error()}}, nil
		}

		stores, items := make([]store, len(channels)), make([]styles.DescriptionItem, len(channels))
		for i, channel := range channels {
			shown := config.MaskCredentials(channel)
			stores[i] = store{URL: shown, Reachable: true}
			items[i] = styles.DescriptionItem{Name: shown, Description: styles.Dot(styles.Success, "answers")}

			if err := features.Probe(channel); err != nil {
				stores[i] = store{URL: shown, Error: err.Error()}
				items[i].Description = styles.Dot(styles.Error, "unreachable "+styles.Aside(err.Error()))
			}
		}

		return cli.Result{Data: stores, Text: func(out io.Writer) {
			styles.PrintTitle(out, "Feature Stores", len(items))
			styles.PrintList(out, items)
		}}, nil
	},
}

var newCmd = cli.Command{
	Use:   "new [name]",
	Since: "0.2.0",
	Short: "Print a starter playbook for a feature",
	Long:  "Print a playbook to build your own feature from. Save it in `~/.ws/features.d`, edit it, then install it by name.",
	Examples: cli.Examples{
		{Note: "Start your own feature", Line: "ws-cli feature new redis > ~/.ws/features.d/redis.yaml"},
	},
	Run: func(ctx *cli.Context) error {
		_, err := fmt.Fprintf(ctx.Out(), scaffoldTemplate, cmp.Or(ctx.Arg(0), "<feature>"))
		return err
	},
}

var Group = cli.Group{
	Use:   "feature",
	Since: "0.2.0",
	Short: "Install optional tools",
	Long:  "Install and inspect features, the Ansible playbooks that add tools to the workspace. A set of them ships with the workspace. Put your own in `~/.ws/features.d`.",
	Examples: cli.Examples{
		{Note: "List the features you can install", Line: "ws-cli feature list"},
		{Note: "Install a feature without its VS Code extensions", Line: "ws-cli feature install redis --skip-extensions"},
	},
	Commands: []cli.Node{installCmd, listCmd, showCmd, storesCmd, newCmd},
}
