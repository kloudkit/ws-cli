package seed

import (
	_ "embed"
	"fmt"
	"io"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/seed"
	"github.com/kloudkit/ws-cli/internals/styles"
)

var sourceFlag = func() cli.Flag {
	source, _ := config.Load().String("seed.source")

	return cli.String("source", source, "Folder that holds the seed")
}()

func sourceOf(ctx *cli.Context) (string, error) {
	return seed.ResolveSource(ctx.String("source"), ctx.Changed("source"))
}

//go:embed apply.md
var applyGuide string

var applyCmd = cli.Command{
	Use:   "apply [path...]",
	Since: "0.5.0",
	Short: "Apply the seed",
	Long:  "Write the files of the seed folder to their destinations. A destination that exists is kept, unless you pass `--force`. Pass paths to apply only those destinations.",
	Guide: applyGuide,
	Flags: cli.Flags{
		cli.Force,
		cli.Master,
		sourceFlag,
	},
	Run: func(ctx *cli.Context) error {
		source, err := sourceOf(ctx)
		if err != nil {
			return err
		}

		return seed.Apply(seed.Options{Source: source, Force: ctx.Bool("force"), Dests: ctx.Args, MasterKey: ctx.String("master"), Out: ctx.Out()})
	},
}

type entry struct {
	Dest      string `json:"dest"`
	Operation string `json:"operation"`
	Secret    bool   `json:"secret"`
	Template  bool   `json:"template"`
}

var listCmd = cli.Command{
	Use:        "list",
	Since:      "0.8.0",
	Short:      "List what the seed writes",
	Long:       "List the destinations of the seed without writing them. Each one shows its operation, and whether it holds a secret or a template.",
	SuggestFor: []string{"ls"},
	Flags:      cli.Flags{sourceFlag},
	MCP:        cli.ReadTool(),
	Result: func(ctx *cli.Context) (cli.Result, error) {
		source, err := sourceOf(ctx)
		if err != nil {
			return cli.Result{}, err
		}

		plan, err := seed.BuildPlan(source, false)
		if err != nil {
			return cli.Result{}, err
		}

		if len(plan.Ops) == 0 {
			return cli.Empty([]entry{}, fmt.Sprintf("No seed entries in [%s]", source)), nil
		}

		entries, items := make([]entry, len(plan.Ops)), make([]styles.DescriptionItem, len(plan.Ops))
		for i, op := range plan.Ops {
			entries[i] = entry{Dest: op.Dest, Operation: string(op.Op), Secret: op.Secret, Template: op.Template}
			items[i] = styles.DescriptionItem{Name: op.Dest, Description: entries[i].describe()}
		}

		return cli.Result{Data: entries, Text: func(out io.Writer) {
			styles.PrintTitle(out, "Seed Entries", len(items))
			styles.PrintList(out, items)
		}}, nil
	},
}

func (e entry) describe() string {
	parts := []string{e.Operation}

	if e.Secret {
		parts = append(parts, styles.Warning.Render("secret"))
	}

	if e.Template {
		parts = append(parts, styles.Info.Render("template"))
	}

	return strings.Join(parts, " ")
}

var rotateCmd = cli.Command{
	Use:   "rotate",
	Since: "0.5.0",
	Short: "Change the master key of the seed",
	Long:  "Encrypt every secret of the seed again under a new master key. Pass the current key with `--master` and the new one with `--new-master`. Nothing is written unless every secret decrypts.",
	Flags: cli.Flags{
		cli.Master,
		cli.String("new-master", "", "New master key, or the path to a file that holds it"),
		sourceFlag,
	},
	Run: func(ctx *cli.Context) error {
		source, err := sourceOf(ctx)
		if err != nil {
			return err
		}

		return seed.Rotate(seed.RotateOptions{Source: source, MasterKey: ctx.String("master"), NewMasterKey: ctx.String("new-master"), Out: ctx.Out()})
	},
}

var Group = cli.Group{
	Use:   "seed",
	Since: "0.5.0",
	Short: "Seed files into the workspace",
	Long:  "Copy files and make small edits from a seed folder. Every new container does this when it starts. A `.seed.yaml` file in the folder describes merges, templates and secrets.",
	Examples: cli.Examples{
		{Note: "List what a seed folder writes", Line: "ws-cli seed list --source /mnt/seed"},
		{Note: "Apply it and overwrite existing files", Line: "ws-cli seed apply --source /mnt/seed --force"},
	},
	Commands: []cli.Node{applyCmd, listCmd, rotateCmd},
}
