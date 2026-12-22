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
	Use:   "apply <name>",
	Since: "0.2.0",
	Short: "Apply a template to a project",
	Long:  "Copy a template into the current folder, or into `--path`. A file that exists there is not overwritten.",
	Flags: cli.Flags{
		cli.Force,
		cli.String("path", ".", "Folder to copy the template into").ForAgents(),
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
		styles.PrintHints(ctx.Out(), styles.Hint{Command: "ws-cli template show --local " + name, Description: "Show the copy in the current folder"})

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
	Short:   "List the templates",
	Long:    "List the templates with the path each one comes from. A template that is already in the current folder is marked as applied.",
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
				styles.Hint{Command: "ws-cli template show <name>", Description: "Show the contents of a template"},
				styles.Hint{Command: "ws-cli template show --local <name>", Description: "Show the copy in the current folder"},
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
	Use:      "show <name>",
	Since:    "0.2.0",
	Short:    "Show the contents of a template",
	Long:     fmt.Sprintf("Show the contents of a template: %s. Use `--local` to show the copy in the current folder.", strings.Join(template.GetTemplateNames(), ", ")),
	Flags:    cli.Flags{cli.Bool("local", "Show the copy in the current folder").ForAgents()},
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
	Short: "Copy shared config files into a project",
	Long:  "Copy the workspace config of a linter or formatter into your project, and read what it holds.",
	Examples: cli.Examples{
		{Note: "List the templates", Line: "ws-cli template list"},
		{Note: "Apply the ruff config to the current folder", Line: "ws-cli template apply ruff"},
	},
	Commands: []cli.Node{applyCmd, listCmd, showCmd},
}
