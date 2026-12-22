package info

import (
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"time"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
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
	Short: "Show the installed versions",
	Long:  "Show the version of the workspace, of ws-cli and of VS Code.",
	MCP:   cli.ReadTool(),
	Result: func(*cli.Context) (cli.Result, error) {
		var warnings []string

		found := versions{Workspace: config.WorkspaceVersion(), CLI: Version()}
		if found.Workspace == "" {
			warnings = append(warnings, "Cannot read the workspace version")
		}

		var err error
		if found.VSCode, err = config.VSCodeVersion(); err != nil {
			warnings = append(warnings, fmt.Sprintf("Cannot read the editor version: %v", err))
		}

		rows := slices.DeleteFunc([][]string{{"workspace", found.Workspace}, {"ws-cli", found.CLI}, {"VSCode", found.VSCode}}, func(row []string) bool { return row[1] == "" })

		return cli.Result{Data: found, Text: styles.NewTable().Title("Versions").Rows(rows...).Print, Warnings: warnings}, nil
	},
}

var extensionsCmd = cli.Command{
	Use:   "extensions",
	Since: "0.2.0",
	Short: "List the installed VS Code extensions",
	Long:  "List the VS Code extensions installed in the workspace, with their versions.",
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
	Short: "Show live resource usage",
	Long:  "Show how much CPU, memory, disk and how many file descriptors the workspace uses. Use `--gpu` to add the GPU.",
	Flags: cli.Flags{
		cli.Bool("gpu", "Include the GPU").ForAgents(),
		cli.Bool("watch", "Refresh the numbers until you press q"),
	},
	Exclusive: [][]string{{"json", "watch"}},
	MCP:       cli.ReadTool(),
	Result: func(ctx *cli.Context) (cli.Result, error) {
		if ctx.Bool("watch") {
			return cli.Result{}, watchMetrics(ctx.Bool("gpu"))
		}

		summary, err := readMetrics(ctx.Bool("gpu"))
		if err != nil {
			return cli.Result{}, err
		}

		return cli.Result{Data: summary, Text: metricsTable(summary, history{}).Print}, nil
	},
}

func readMetrics(gpu bool) (*metrics.WorkspaceSummary, error) {
	summary, err := metrics.GetWorkspaceSummary(gpu)
	if err != nil {
		return nil, fmt.Errorf("cannot read the workspace metrics: %w", err)
	}

	return summary, nil
}

type history struct{ cpu, memory string }

func metricsTable(m *metrics.WorkspaceSummary, past history) *styles.Table {
	memory := styles.FormatBytes(m.MemoryUsed) + " " + styles.Aside("no limit")
	if m.MemoryTotal > 0 {
		memory = usage(m.MemoryUsed, m.MemoryTotal)
	}

	table := styles.NewTable().Title("Metrics").Rows(
		[]string{"CPU", fmt.Sprintf("%s %.1f%% %s", styles.Bar(m.CPUUsage/100), m.CPUUsage, styles.Muted.Render("· "+styles.FormatCPUTime(m.CPUSeconds)+" CPU time")) + past.cpu},
		[]string{"Memory", memory + past.memory},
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
		[]string{"GPU Utilization", fmt.Sprintf("%s %.0f%%", styles.Bar(m.GPU.UtilizationRatio), m.GPU.UtilizationRatio*100)},
		[]string{"GPU Memory", usage(m.GPU.MemoryUsedBytes, m.GPU.MemoryTotalBytes)},
		[]string{"GPU Temperature", fmt.Sprintf("%.0f°C", m.GPU.TemperatureCelsius)},
		[]string{"GPU Power", fmt.Sprintf("%.1f W", m.GPU.PowerWatts)},
	)
}

func usage(used, total uint64) string {
	return fmt.Sprintf("%s %s / %s %s", styles.Bar(share(used, total)), styles.FormatBytes(used), styles.FormatBytes(total), styles.Aside(styles.FormatPercent(used, total)))
}

func share(used, total uint64) float64 {
	if total == 0 {
		return 0
	}

	return float64(used) / float64(total)
}

type uptime struct {
	StartedAt time.Time `json:"startedAt"`
	Seconds   int       `json:"seconds"`
}

var uptimeCmd = cli.Command{
	Use:   "uptime",
	Since: "0.2.0",
	Short: "Show how long the workspace has been running",
	Long:  "Show when the workspace started and how long it has been running.",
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
		return styles.Dot(styles.Warning, "Long running")
	case running.Hours() >= 1:
		return styles.Dot(styles.Info, "Active")
	}

	return styles.Dot(styles.Success, "Recently started")
}

var Group = cli.Group{
	Use:        "info",
	Since:      "0.2.0",
	Short:      "Show facts about the workspace",
	Long:       "Show the versions, addresses, paths, extensions, resource usage and uptime of the workspace.",
	SuggestFor: []string{"show"},
	Examples: cli.Examples{
		{Note: "Show the installed versions", Line: "ws-cli info version"},
		{Note: "Watch live resource usage", Line: "ws-cli info metrics --watch"},
		{Note: "Reach a local port from the node of the workspace", Line: `ws_node_ip=$(ws-cli info ip node --raw); ssh -N -R "3001:${ws_node_ip}:3001" "${ws_node_ip}"`},
	},
	Commands: []cli.Node{extensionsCmd, ipGroup, metricsCmd, pathGroup, uptimeCmd, versionCmd},
}
