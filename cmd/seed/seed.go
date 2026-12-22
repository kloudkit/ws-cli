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

	return cli.String("source", source, "Seed source directory")
}()

func sourceOf(ctx *cli.Context) (string, error) {
	return seed.ResolveSource(ctx.String("source"), ctx.Changed("source"))
}

//go:embed apply.md
var applyGuide string

var applyCmd = cli.Command{
	Use:   "apply [dest...]",
	Since: "0.5.0",
	Short: "Project seed content onto the filesystem",
	Long:  "Apply the seed source to the filesystem: mirror bare files and run the .seed.yaml operations. Writes only where the destination is missing unless --force; pass destinations to limit the run to those paths.",
	Guide: applyGuide,
	Flags: cli.Flags{
		cli.Force("Overwrite existing destinations"),
		cli.Master("Master key or path to key file"),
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
	Short:      "List seed destinations and their behaviors",
	Long:       "List what apply would write, without touching the filesystem: each destination with its operation and whether it carries a secret or a template.",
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
	Short: "Re-encrypt managed secrets under a new master key",
	Long:  "Re-encrypt every managed secret from the old master key (--master) to a new one (--new-master), in place. All-or-nothing: it verifies every secret decrypts before writing anything.",
	Flags: cli.Flags{
		cli.Master("Current master key or path to key file"),
		cli.String("new-master", "", "New master key or path to key file"),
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
	Short: "Project declarative content onto the filesystem",
	Long:  "Copy files and apply small edits from a seed source onto the filesystem at boot. Bare files mirror verbatim; a .seed.yaml manifest overlays behavior (copy, merge, append) and decrypts secrets under the master key. Point --source at a mounted volume to seed a container from durable storage.",
	Examples: cli.Examples{
		{Note: "Preview what apply would write", Line: "ws-cli seed list --source /mnt/seed"},
		{Note: "Apply it, overwriting existing destinations", Line: "ws-cli seed apply --source /mnt/seed --force"},
	},
	Commands: []cli.Node{applyCmd, listCmd, rotateCmd},
}
