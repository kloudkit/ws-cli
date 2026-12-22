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

	return cli.String("root", root, "Root directory of additional features")
}()

var storeFlag = cli.Bool("store", "Also read the ws-feature-<name> packages in the feature stores")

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
	flags := cli.Flags{rootFlag, cli.Map("opt", "Optional variables to use during installation, from the ones ws-cli feature show lists")}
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
	Short:    "Install additional pre-configured features",
	Long:     "Run a feature's playbook to install it. A name with no local playbook installs from a ws-feature-<name> package in the feature stores. Pass variables with --opt KEY=VAL, and skip parts you do not want with --skip-extensions, --skip-completion, or --skip-repository.",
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
			return fmt.Errorf("installation failed: %w", err)
		}

		styles.PrintTitle(ctx.Out(), "Installing "+name)

		if err := features.RunPlaybook(featurePath, buildVars(ctx)); err != nil {
			return fmt.Errorf("installation failed: %w", err)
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
	Short:   "List available features that can be installed",
	Long:    "List the features you can install, marking where each comes from: the shipped set, a workspace override, your own ~/.ws/features.d, or the feature stores.",
	Aliases: []string{"ls"},
	Flags:   cli.Flags{rootFlag, storeFlag},
	MCP:     cli.ReadTool(),
	Busy:    "Reading the features",
	Result: func(ctx *cli.Context) (cli.Result, error) {
		found, err := features.ListFeatures(featureDirs(ctx))
		if err != nil {
			return cli.Result{}, fmt.Errorf("failed to list features: %w", err)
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
		styles.Hint{Command: "ws-cli feature show <name>", Description: "View feature details"},
	)
}

var showCmd = cli.Command{
	Use:        "show <name>",
	Since:      "0.8.0",
	SuggestFor: []string{"info"},
	Short:      "Show detailed information about a feature",
	Long:       "Show a feature's description and the options it accepts, each with its default.",
	Flags:      cli.Flags{rootFlag, storeFlag},
	MCP:        cli.ReadTool(),
	Complete:   names,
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
			return cli.Result{Warnings: warnings}, fmt.Errorf("failed to get feature info: %w", err)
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
	Short: "Show the feature stores and whether each answers",
	Long:  "List the OCI channels in WS_FEATURES_STORES, in priority order, and whether each registry answers.",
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
			stores[i] = store{URL: channel, Reachable: true}
			items[i] = styles.DescriptionItem{Name: channel, Description: styles.Dot(styles.Success, "answers")}

			if err := features.Probe(channel); err != nil {
				stores[i] = store{URL: channel, Error: err.Error()}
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
	Short: "Print boilerplate for a custom feature playbook",
	Long:  `Print a starter feature playbook to stdout. Redirect it into ~/.ws/features.d/<name>.yaml, extend it, then install it with "ws-cli feature install <name>".`,
	Examples: cli.Examples{
		{Note: "Start a custom feature in your own features folder", Line: "ws-cli feature new redis > ~/.ws/features.d/redis.yaml"},
	},
	Run: func(ctx *cli.Context) error {
		_, err := fmt.Fprintf(ctx.Out(), scaffoldTemplate, cmp.Or(ctx.Arg(0), "<feature>"))
		return err
	},
}

var Group = cli.Group{
	Use:   "feature",
	Since: "0.2.0",
	Short: "Install additional pre-configured features",
	Long:  "Install and inspect optional workspace features: Ansible playbooks that add tools on top of the base image. Ships a curated set and picks up your own from ~/.ws/features.d; --root reads features from another directory instead.",
	Examples: cli.Examples{
		{Note: "List the features you can install", Line: "ws-cli feature list"},
		{Note: "Install one, skipping its VS Code extensions", Line: "ws-cli feature install redis --skip-extensions"},
	},
	Commands: []cli.Node{installCmd, listCmd, showCmd, storesCmd, newCmd},
}
