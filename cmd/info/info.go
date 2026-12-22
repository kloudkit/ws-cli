package info

import (
	"fmt"
	"io"
	"maps"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/env"
	"github.com/kloudkit/ws-cli/internals/metrics"
	"github.com/kloudkit/ws-cli/internals/styles"
)

func Version() string {
	if build, ok := debug.ReadBuildInfo(); ok && build.Main.Version != "" {
		return build.Main.Version
	}

	return "(devel)"
}

type versions struct {
	Workspace string `json:"workspace"`
	CLI       string `json:"wsCli"`
	VSCode    string `json:"vscode"`
}

var versionCmd = cli.Command{
	Use:   "version",
	Since: "0.2.0",
	Short: "Display installed workspace versions",
	Long:  "Print the versions of the workspace, ws-cli, and VS Code.",
	MCP:   cli.ReadTool(),
	Result: func(*cli.Context) (cli.Result, error) {
		var warnings []string

		found := versions{Workspace: config.WorkspaceVersion(), CLI: Version()}
		if found.Workspace == "" {
			warnings = append(warnings, "Could not determine the workspace version")
		}

		var err error
		if found.VSCode, err = config.VSCodeVersion(); err != nil {
			warnings = append(warnings, fmt.Sprintf("Could not read the editor version: %v", err))
		}

		rows := slices.DeleteFunc([][]string{{"workspace", found.Workspace}, {"ws-cli", found.CLI}, {"VSCode", found.VSCode}}, func(row []string) bool { return row[1] == "" })

		return cli.Result{Data: found, Text: styles.NewTable().Title("Versions").Rows(rows...).Print, Warnings: warnings}, nil
	},
}

var envCmd = cli.Command{
	Use:   "env",
	Since: "0.2.0",
	Short: "Display effective workspace environment variables",
	Long:  "Print every WS_* variable in effect, sorted: the resolved environment the workspace booted with.",
	Result: func(*cli.Context) (cli.Result, error) {
		all := env.GetAll()

		reference, err := config.LoadEnvReference()
		if err != nil {
			return cli.Result{}, err
		}

		var rows [][]string
		for _, key := range slices.Sorted(maps.Keys(all)) {
			if strings.HasPrefix(key, "WS_") {
				rows = append(rows, []string{key, reference.Display(key, all[key])})
			}
		}

		if len(rows) == 0 {
			return cli.Empty(rows, "No WS_* variables set"), nil
		}

		return cli.Result{Data: rows, Text: styles.NewTable().Title("Workspace Variables", len(rows)).Rows(rows...).Print}, nil
	},
}

var extensionsCmd = cli.Command{
	Use:   "extensions",
	Since: "0.2.0",
	Short: "Display installed extensions",
	Long:  "List the installed VS Code extensions with their versions.",
	MCP:   cli.ReadTool(),
	Result: func(*cli.Context) (cli.Result, error) {
		extensions, err := config.GetExtensions()
		if err != nil {
			return cli.Result{}, err
		}

		if len(extensions) == 0 {
			return cli.Empty(extensions, "No extensions installed"), nil
		}

		table := styles.NewTable("Name", "Version").Title("Extensions", len(extensions))
		for _, extension := range extensions {
			table.Rows([]string{extension.Name, extension.Version})
		}

		return cli.Result{Data: extensions, Text: table.Print}, nil
	},
}

var metricsCmd = cli.Command{
	Use:   "metrics",
	Since: "0.2.0",
	Short: "Display workspace metrics",
	Long:  "Show live resource usage: CPU, memory, disk, and file descriptors, plus GPU with --gpu.",
	Flags: cli.Flags{cli.Bool("gpu", "Include GPU metrics").ForAgents()},
	MCP:   cli.ReadTool(),
	Result: func(ctx *cli.Context) (cli.Result, error) {
		summary, err := metrics.GetWorkspaceSummary(ctx.Bool("gpu"))
		if err != nil {
			return cli.Result{}, fmt.Errorf("cannot read the workspace metrics: %w", err)
		}

		return cli.Result{Data: summary, Text: metricsTable(summary).Print}, nil
	},
}

func metricsTable(m *metrics.WorkspaceSummary) *styles.Table {
	memory := styles.FormatBytes(m.MemoryUsed) + " " + styles.Aside("no limit")
	if m.MemoryTotal > 0 {
		memory = usage(m.MemoryUsed, m.MemoryTotal)
	}

	table := styles.NewTable().Title("Metrics").Rows(
		[]string{"CPU", fmt.Sprintf("%.1f%% %s", m.CPUUsage, styles.Muted.Render("· "+styles.FormatCPUTime(m.CPUSeconds)+" CPU time"))},
		[]string{"Memory", memory},
		[]string{"Memory RSS", styles.FormatBytes(m.MemoryRSS)},
		[]string{"Disk", usage(m.DiskUsed, m.DiskTotal)},
		[]string{"File Descriptors", styles.FormatCount(m.FDOpen) + " open " + styles.Muted.Render("· limit "+styles.FormatCount(m.FDLimit)+" per process")},
	)

	switch {
	case m.GPU == nil:
		return table
	case !m.GPU.Available:
		return table.Rows([]string{"GPU", styles.Muted.Render("not available")})
	}

	return table.Rows(
		[]string{"GPU Utilization", fmt.Sprintf("%.0f%%", m.GPU.UtilizationRatio*100)},
		[]string{"GPU Memory", usage(m.GPU.MemoryUsedBytes, m.GPU.MemoryTotalBytes)},
		[]string{"GPU Temperature", fmt.Sprintf("%.0f°C", m.GPU.TemperatureCelsius)},
		[]string{"GPU Power", fmt.Sprintf("%.1f W", m.GPU.PowerWatts)},
	)
}

func usage(used, total uint64) string {
	return fmt.Sprintf("%s / %s %s", styles.FormatBytes(used), styles.FormatBytes(total), styles.Aside(styles.FormatPercent(used, total)))
}

type uptime struct {
	StartedAt time.Time `json:"startedAt"`
	Seconds   int       `json:"seconds"`
}

var uptimeCmd = cli.Command{
	Use:   "uptime",
	Since: "0.2.0",
	Short: "Display the workspace uptime",
	Long:  "Show when the workspace session started and how long it has been running.",
	MCP:   cli.ReadTool(),
	Result: func(*cli.Context) (cli.Result, error) {
		started, err := config.GetInitializedTime()
		if err != nil {
			return cli.Result{}, fmt.Errorf("cannot read the workspace start time: %w", err)
		}

		running := time.Since(started)

		return cli.Result{
			Data: uptime{StartedAt: started, Seconds: int(running.Seconds())},
			Text: func(out io.Writer) {
				styles.NewTable().Title("Uptime").Rows(
					[]string{"Started at", started.Format("2006-01-02 15:04:05 MST")},
					[]string{"Running for", styles.FormatDuration(running)},
					[]string{"Status", status(running)},
				).Print(out)
			},
		}, nil
	},
}

func status(running time.Duration) string {
	switch {
	case running.Hours() >= 36:
		return styles.Warning.Render("Long running")
	case running.Hours() >= 1:
		return styles.Info.Render("Active")
	}

	return styles.Success.Render("Recently started")
}

var Group = cli.Group{
	Use:   "info",
	Since: "0.2.0",
	Short: "Display workspace information",
	Long:  "Report facts about the running workspace: version, effective environment, installed extensions, live resource metrics, and uptime.",
	Examples: cli.Examples{
		{Note: "Show the installed versions", Line: "ws-cli info version"},
		{Note: "Watch live resource usage", Line: "ws-cli info metrics"},
	},
	Commands: []cli.Node{envCmd, extensionsCmd, metricsCmd, uptimeCmd, versionCmd},
}
