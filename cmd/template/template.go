package template

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/path"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/kloudkit/ws-cli/internals/template"
)

func names(*cli.Context) []string { return template.GetTemplateNames() }

func sourcePath(config template.Config) string {
	return path.ShortenHomePath(path.ResolveConfigPath(config.SourcePath))
}

var applyCmd = cli.Command{
	Use:   "apply <template>",
	Since: "0.2.0",
	Short: "Apply a configuration template to the current project",
	Long:  "Copy a template, a shared config like ruff or markdownlint, into the project at --path (the current directory by default). Fails when the file is already there.",
	Flags: cli.Flags{
		cli.Force("Overwrite existing files"),
		cli.String("path", ".", "Target directory path").ForAgents(),
	},
	MCP:      cli.WriteTool(),
	Complete: names,
	Ask:      "Which template do you want to apply?",
	Run: func(ctx *cli.Context) error {
		name, targetPath := ctx.Arg(0), ctx.String("path")

		if err := ctx.Overwrite(func(force bool) error { return template.ApplyTemplate(name, targetPath, force) }); err != nil {
			return err
		}

		config := template.SupportedTemplates[name]
		target, _ := filepath.Abs(filepath.Join(targetPath, config.OutputName))

		styles.PrintSuccess(ctx.Out(), "Template applied",
			styles.Pair{Key: "Template", Value: name},
			styles.Pair{Key: "Source", Value: sourcePath(config)},
			styles.Pair{Key: "Target", Value: target},
		)
		styles.PrintHints(ctx.Out(), styles.Hint{Command: "ws-cli template show --local " + name, Description: "View applied template"})

		return nil
	},
}

type entry struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	Applied bool   `json:"applied"`
}

var listCmd = cli.Command{
	Use:     "list",
	Since:   "0.2.0",
	Short:   "List all available configuration templates",
	Long:    "List the templates you can apply, with their source paths and whether one is already applied here.",
	Aliases: []string{"ls"},
	MCP:     cli.ReadTool(),
	Result: func(*cli.Context) (cli.Result, error) {
		names := template.GetTemplateNames()

		entries, items := make([]entry, len(names)), make([]styles.DescriptionItem, len(names))
		for i, name := range names {
			config := template.SupportedTemplates[name]
			_, err := os.Stat(config.OutputName)

			entries[i] = entry{Name: name, Source: path.ResolveConfigPath(config.SourcePath), Applied: err == nil}
			items[i] = styles.DescriptionItem{Name: name, Description: sourcePath(config)}

			if entries[i].Applied {
				items[i].Description += " " + styles.Aside("applied")
			}
		}

		return cli.Result{Data: entries, Text: func(out io.Writer) {
			styles.PrintTitle(out, "Templates Available", len(items))
			styles.PrintList(out, items)
			styles.PrintHints(out,
				styles.Hint{Command: "ws-cli template apply <name>", Description: "Apply a template"},
				styles.Hint{Command: "ws-cli template show <name>", Description: "View template contents"},
				styles.Hint{Command: "ws-cli template show --local <name>", Description: "View applied template"},
			)
		}}, nil
	},
}

type contents struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

var showCmd = cli.Command{
	Use:      "show <template>",
	Since:    "0.2.0",
	Short:    "Display the contents of a configuration template",
	Long:     fmt.Sprintf("Display the contents of a configuration template. Available templates: %s.", strings.Join(template.GetTemplateNames(), ", ")),
	Flags:    cli.Flags{cli.Bool("local", "Show the local version of the template (if applied)").ForAgents()},
	MCP:      cli.ReadTool(),
	Complete: names,
	Ask:      "Which template do you want to see?",
	Result: func(ctx *cli.Context) (cli.Result, error) {
		name, local := ctx.Arg(0), ctx.Bool("local")

		content, err := template.ShowTemplate(name, local)
		if err != nil {
			return cli.Result{}, err
		}

		config := template.SupportedTemplates[name]
		title, source := "Template "+name, sourcePath(config)
		if local {
			title, source = "Local Template "+name, config.OutputName
		}

		return cli.Result{Data: contents{Name: name, Path: source, Content: content}, Text: func(out io.Writer) {
			styles.PrintTitle(out, title, source)
			styles.PrintCode(out, content, config.OutputName, 1)
		}}, nil
	},
}

var Group = cli.Group{
	Use:   "template",
	Since: "0.2.0",
	Short: "Manage static configuration files",
	Long:  "Copy shared configuration files (linters, formatters) from their global locations into a project, and inspect what they hold.",
	Examples: cli.Examples{
		{Note: "List available templates", Line: "ws-cli template list"},
		{Note: "Apply the ruff config to the current project", Line: "ws-cli template apply ruff"},
	},
	Commands: []cli.Node{applyCmd, listCmd, showCmd},
}
