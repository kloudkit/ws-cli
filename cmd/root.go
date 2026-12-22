package cmd

import (
	"context"
	"os"

	"charm.land/fang/v2"
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/cmd/clip"
	"github.com/kloudkit/ws-cli/cmd/editor"
	"github.com/kloudkit/ws-cli/cmd/feature"
	"github.com/kloudkit/ws-cli/cmd/info"
	"github.com/kloudkit/ws-cli/cmd/log"
	"github.com/kloudkit/ws-cli/cmd/logs"
	"github.com/kloudkit/ws-cli/cmd/port"
	"github.com/kloudkit/ws-cli/cmd/secrets"
	"github.com/kloudkit/ws-cli/cmd/seed"
	"github.com/kloudkit/ws-cli/cmd/serve"
	"github.com/kloudkit/ws-cli/cmd/show"
	"github.com/kloudkit/ws-cli/cmd/template"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "ws-cli",
	Short:         "⚡ CLI companion to charge the workspace batteries",
	Long:          "The workspace command-line companion. Groups helpers for inspecting the running workspace, managing settings and secrets, driving the editor, and serving local assets. The startup scripts call most of them, and you can run any of them in the terminal.",
	Version:       info.Version(),
	Aliases:       []string{"ws"},
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		styles.WrapOutput(cmd)

		return config.Bootstrap()
	},
}

func RootCmd() *cobra.Command {
	return rootCmd
}

func Execute() {
	ctx := context.Background()

	fangOptions := []fang.Option{
		fang.WithColorSchemeFunc(styles.FrappeColorScheme),
		fang.WithVersion(info.Version()),
		fang.WithoutManpage(),
	}

	if code := cli.ExitCode(fang.Execute(ctx, rootCmd, fangOptions...)); code != 0 {
		os.Exit(code)
	}
}

func init() {
	rootCmd.SetFlagErrorFunc(cli.FlagError)
	rootCmd.AddCommand(
		clip.ClipCmd,
		editor.EditorCmd,
		feature.FeatureCmd,
		port.PortCmd,
		serve.ServeCmd,
		show.ShowCmd,
		template.TemplateCmd,
		info.InfoCmd,
		log.LogCmd,
		logs.LogsCmd,
		secrets.SecretsCmd,
		seed.SeedCmd,
	)
}
