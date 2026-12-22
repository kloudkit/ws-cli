package cmd

import (
	"context"
	"io"
	"os"
	"regexp"

	"charm.land/fang/v2"
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/cmd/clip"
	configcmd "github.com/kloudkit/ws-cli/cmd/config"
	"github.com/kloudkit/ws-cli/cmd/editor"
	"github.com/kloudkit/ws-cli/cmd/feature"
	"github.com/kloudkit/ws-cli/cmd/info"
	"github.com/kloudkit/ws-cli/cmd/log"
	"github.com/kloudkit/ws-cli/cmd/logs"
	"github.com/kloudkit/ws-cli/cmd/port"
	"github.com/kloudkit/ws-cli/cmd/secrets"
	"github.com/kloudkit/ws-cli/cmd/seed"
	"github.com/kloudkit/ws-cli/cmd/serve"
	"github.com/kloudkit/ws-cli/cmd/template"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/spf13/cobra"
)

const scripting = "Scripting"

var group = cli.Group{
	Use:     "ws-cli",
	Short:   "⚡ Charge the workspace batteries",
	Long:    "Inspect the workspace, read its settings, manage secrets, drive the editor and share what you run. The startup scripts use the same commands.",
	Aliases: []string{"ws"},
	Flags:   cli.Flags{cli.NoInput()},
	Before: func(ctx *cli.Context) error {
		styles.WrapOutput(ctx.Command)

		return config.Bootstrap()
	},
	Sections: []cli.Section{
		{Title: "Inspect", Commands: []cli.Node{info.Group, logs.Command}},
		{Title: "Configure", Commands: []cli.Node{configcmd.Group, feature.Group, secrets.Group, seed.Group, template.Group}},
		{Title: "Editor", Commands: []cli.Node{clip.Group, editor.Group}},
		{Title: "Share", Commands: []cli.Node{port.Group, serve.Group}},
		{Title: scripting, Commands: []cli.Node{log.Group}},
	},
}

func RootCmd() *cobra.Command {
	root := group.Build()
	root.Version = info.Version()
	root.SilenceErrors = true
	root.SetHelpCommandGroupID(scripting)
	root.SetCompletionCommandGroupID(scripting)
	root.Flags().BoolP("version", "v", false, "Show the version of ws-cli")

	return root
}

func guide(command *cobra.Command) []fang.HelpSection {
	text := command.Annotations["guide"]
	if text == "" {
		return nil
	}

	return []fang.HelpSection{{Title: "guide", Text: styles.Guide(text)}}
}

var plainWord = regexp.MustCompile(`^[a-z]+:?( |$)`)

func printError(w io.Writer, theme fang.Styles, err error) {
	if !plainWord.MatchString(err.Error()) {
		theme.ErrorText = theme.ErrorText.UnsetTransform()
	}

	fang.DefaultErrorHandler(w, theme, err)
}

func Execute() {
	err := cli.Execute(func() error {
		root := RootCmd()
		cli.CheckHelpTopics(root)
		cli.AddCompletion(root, "Print the tab completion script of a shell")

		return fang.Execute(context.Background(), root,
			fang.WithColorSchemeFunc(styles.FrappeColorScheme),
			fang.WithErrorHandler(printError),
			fang.WithVersion(info.Version()),
			fang.WithoutManpage(),
			fang.WithHelpSections(guide),
		)
	})

	os.Exit(cli.ExitCode(err))
}
