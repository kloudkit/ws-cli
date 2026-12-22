package editor

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/kloudkit/ws-cli/cmd/cli"
	editoripc "github.com/kloudkit/ws-cli/internals/editor"
	"github.com/kloudkit/ws-cli/internals/styles"
)

var severityStyles = map[string]lipgloss.Style{
	"Error":       styles.Error,
	"Warning":     styles.Warning,
	"Information": styles.Info,
	"Hint":        styles.Muted,
}

func location(p editoripc.Position) string {
	return fmt.Sprintf("%d:%d", p.Line+1, p.Character+1)
}

func renderTabs(tabs []editoripc.Tab) cli.Result {
	if len(tabs) == 0 {
		return cli.Empty(tabs, "No open editors")
	}

	table := styles.NewTable("Path", "Language", "Active", "Dirty").Title("Open Editors", len(tabs))
	for _, tab := range tabs {
		language := styles.Muted.Render("-")
		if tab.LanguageID != nil {
			language = *tab.LanguageID
		}

		table.Rows([]string{tab.Path, language, styles.Success.Render(styles.Check(tab.Active)), styles.Warning.Render(styles.Check(tab.Dirty))})
	}

	return cli.Result{Text: table.Print}
}

func renderSelection(selection *editoripc.Selection) cli.Result {
	if selection == nil {
		return cli.Empty(selection, "No active selection")
	}

	return cli.Result{Text: func(out io.Writer) {
		styles.PrintTitle(out, "Selection")
		styles.PrintKeyValues(out,
			styles.Pair{Key: "Path", Value: selection.Path},
			styles.Pair{Key: "Range", Value: location(selection.Range.Start) + "-" + location(selection.Range.End)},
		)

		if strings.TrimSpace(selection.Text) != "" {
			fmt.Fprintln(out)
			styles.PrintCode(out, selection.Text, selection.Path, selection.Range.Start.Line+1)
		}
	}}
}

func renderDiagnostics(files []editoripc.DiagnosticFile) cli.Result {
	reported := slices.DeleteFunc(slices.Clone(files), func(f editoripc.DiagnosticFile) bool { return len(f.Items) == 0 })
	if len(reported) == 0 {
		return cli.Empty(files, "No diagnostics")
	}

	total := 0
	for _, file := range reported {
		total += len(file.Items)
	}

	return cli.Result{Text: func(out io.Writer) {
		styles.PrintTitle(out, "Diagnostics", total)

		for i, file := range reported {
			if i > 0 {
				fmt.Fprintln(out)
			}

			styles.PrintSubHeader(out, file.URI)
			table := styles.NewTable("Severity", "Location", "Source", "Message")
			for _, item := range file.Items {
				severity := severityStyles[item.Severity.Label].Render(item.Severity.Label)
				table.Rows([]string{severity, location(item.Range.Start), item.Source, item.Message})
			}
			table.Print(out)
		}
	}}
}
