package feature

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/features"
	"github.com/kloudkit/ws-cli/internals/path"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/spf13/cobra"
)

const noStores = "No feature stores configured (set WS_FEATURES_STORES)"

const scaffoldTemplate = `---
- name: Install %s
  gather_facts: false
  hosts: workspace

  tasks:
    - name: Say hello
      ansible.builtin.debug:
        msg: Hello world! 👋
`

var installCmd = cli.New("install <name>", "0.2.0", "Install additional pre-configured features",
	"Run a feature's playbook to install it. A name with no local playbook installs from a ws-feature-<name> package in the feature stores. Pass variables with --opt KEY=VAL, and skip parts you do not want with --skip-extensions, --skip-completion, or --skip-repository.",
	func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()

		featurePath, err := resolveFeature(cmd, args[0])
		if err != nil {
			return err
		}

		if _, err := features.ParseFeatureFile(featurePath); err != nil {
			return fmt.Errorf("installation failed: %w", err)
		}

		styles.PrintTitle(out, "Installing "+args[0])

		if err := features.RunPlaybook(featurePath, buildVars(cmd)); err != nil {
			return fmt.Errorf("installation failed: %w", err)
		}

		styles.PrintSuccess(out, "Feature installed", styles.Pair{Key: "Feature", Value: args[0]})

		return nil
	})

var listCmd = cli.MCP(cli.New("list", "0.2.0", "List available features that can be installed",
	"List the features you can install, marking where each comes from: the shipped set, a workspace override, your own ~/.ws/features.d, or the feature stores.",
	func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()

		result, err := features.ListFeatures(featureDirs(cmd))
		if err != nil {
			return fmt.Errorf("failed to list features: %w", err)
		}

		if cli.Bool(cmd, "store") {
			result.Features, result.Warnings = withStoreFeatures(result.Features, result.Warnings)
		}

		for _, w := range result.Warnings {
			styles.PrintWarning(out, w)
		}

		if len(result.Features) == 0 {
			styles.PrintEmpty(out, "No features found")
			return nil
		}

		items := make([]styles.DescriptionItem, len(result.Features))
		for i, f := range result.Features {
			items[i] = styles.DescriptionItem{Name: f.Name, Description: f.Description}
			if f.Source != features.SourceSystem {
				items[i].Description += " " + styles.Aside(string(f.Source))
			}
		}

		styles.PrintTitle(out, "Features Available", len(items))
		styles.PrintList(out, items)
		styles.PrintHints(out,
			styles.Hint{Command: "ws feature install <name>", Description: "Install a feature"},
			styles.Hint{Command: "ws feature info <name>", Description: "View feature details"},
		)

		return nil
	}), cli.MCPRead)

var infoCmd = cli.MCP(cli.New("info <name>", "0.2.0", "Show detailed information about a feature",
	"Show a feature's description and the options it accepts, each with its default.",
	func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()

		feature, err := features.InfoFeature(featureDirs(cmd), args[0])
		if err != nil && cli.Bool(cmd, "store") {
			feature = storeFeature(out, args[0])
		}
		if feature == nil {
			return fmt.Errorf("failed to get feature info: %w", err)
		}

		styles.PrintTitle(out, feature.Name)
		styles.PrintText(out, feature.Description)

		if len(feature.Options) > 0 {
			options := make([]styles.Pair, len(feature.Options))
			for i, option := range feature.Options {
				options[i] = styles.Pair{Key: option.Name, Value: option.Default}
			}

			fmt.Fprintln(out)
			styles.PrintSubHeader(out, "Options")
			styles.PrintKeyValues(out, options...)
		}

		return nil
	}), cli.MCPRead)

var storeCmd = cli.MCP(cli.New("store", "0.2.0", "Show the feature stores and whether each answers",
	"List the OCI channels in WS_FEATURES_STORES, in priority order, and whether each registry answers.",
	func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()

		stores, err := features.Stores()
		if err != nil {
			return err
		}

		if len(stores) == 0 {
			styles.PrintWarning(out, noStores)
			return nil
		}

		items := make([]styles.DescriptionItem, len(stores))
		for i, store := range stores {
			items[i] = styles.DescriptionItem{Name: store, Description: "answers"}
			if err := features.Probe(store); err != nil {
				items[i].Description = "unreachable " + styles.Aside(err.Error())
			}
		}

		styles.PrintTitle(out, "Feature Stores", len(items))
		styles.PrintList(out, items)

		return nil
	}), cli.MCPRead, cli.MCPWhen("features.stores"))

var newCmd = cli.New("new [name]", "0.2.0", "Print boilerplate for a custom feature playbook",
	`Print a starter feature playbook to stdout. Redirect it into ~/.ws/features.d/<name>.yaml, extend it, then install it with "ws-cli feature install <name>".`,
	func(cmd *cobra.Command, args []string) error {
		fmt.Fprintf(cmd.OutOrStdout(), scaffoldTemplate, append(args, "<feature>")[0])
		return nil
	})

var FeatureCmd = cli.Group("feature", "0.2.0", "Install additional pre-configured features",
	"Install and inspect optional workspace features: Ansible playbooks that add tools on top of the base image. Ships a curated set and picks up your own from ~/.ws/features.d; --root reads features from another directory instead.",
	`# List the features you can install
ws-cli feature list

# Install one, skipping its VS Code extensions
ws-cli feature install redis --skip-extensions`,
	installCmd, listCmd, infoCmd, storeCmd, newCmd)

func resolveFeature(cmd *cobra.Command, name string) (string, error) {
	featurePath, err := features.ResolveFeaturePath(featureDirs(cmd), name)
	if err == nil || cmd.Flags().Changed("root") {
		return featurePath, err
	}

	if stores, _ := features.Stores(); len(stores) == 0 {
		return "", err
	}

	return features.InstallFromStore(name)
}

func withStoreFeatures(local []*features.Feature, warnings []string) ([]*features.Feature, []string) {
	if stores, _ := features.Stores(); len(stores) == 0 {
		return local, append(warnings, noStores)
	}

	remote, err := features.StoreFeatures()
	if err != nil {
		return local, append(warnings, err.Error())
	}

	known := map[string]bool{}
	for _, f := range local {
		known[f.Name] = true
	}

	for _, f := range remote {
		if !known[f.Name] {
			local = append(local, f)
		}
	}

	slices.SortFunc(local, func(a, b *features.Feature) int { return strings.Compare(a.Name, b.Name) })

	return local, warnings
}

func storeFeature(out io.Writer, name string) *features.Feature {
	if stores, _ := features.Stores(); len(stores) == 0 {
		styles.PrintWarning(out, noStores)

		return nil
	}

	remote, _ := features.StoreFeatures()

	for _, f := range remote {
		if f.Name == name {
			return f
		}
	}

	return nil
}

func featureDirs(cmd *cobra.Command) []string {
	root := cli.String(cmd, "root")
	if cmd.Flags().Changed("root") {
		return []string{root}
	}

	return []string{root, path.GetHomeDirectory(".ws", "features.d")}
}

func buildVars(cmd *cobra.Command) map[string]any {
	opts, _ := cmd.Flags().GetStringToString("opt")

	vars := make(map[string]any, len(opts)+len(features.SkippableSections))
	for key, value := range opts {
		vars[key] = value
	}

	for _, section := range features.SkippableSections {
		if cli.Bool(cmd, section.Flag) {
			vars[section.Key] = "true"
		}
	}

	return vars
}

func addInstallFlags(cmd *cobra.Command) {
	cmd.PersistentFlags().StringToString("opt", map[string]string{}, "Optional variables to use during installation, from the ones feature info lists")

	for _, section := range features.SkippableSections {
		cmd.Flags().Bool(section.Flag, false, section.Desc)
	}
}

func init() {
	root, _ := config.Resolve("features", "dir")

	FeatureCmd.PersistentFlags().String("root", root, "Root directory of additional features")
	addInstallFlags(installCmd)

	installCmd.Args, infoCmd.Args, newCmd.Args = cobra.ExactArgs(1), cobra.ExactArgs(1), cobra.MaximumNArgs(1)
	listCmd.Aliases = []string{"ls"}

	for _, c := range []*cobra.Command{listCmd, infoCmd} {
		c.Flags().Bool("store", false, "Also read the ws-feature-<name> packages in the feature stores")
	}

	newCmd.Example = `# Start a custom feature in your own features folder
ws-cli feature new redis > ~/.ws/features.d/redis.yaml`
}
