package editor

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	editoripc "github.com/kloudkit/ws-cli/internals/editor"
	"github.com/kloudkit/ws-cli/internals/styles"
)

var severityStyles = map[string]func(...string) string{
	"Error":       styles.Error.Render,
	"Warning":     styles.Warning.Render,
	"Information": styles.Info.Render,
	"Hint":        styles.Muted.Render,
}

func location(p editoripc.Position) string {
	return fmt.Sprintf("%d:%d", p.Line+1, p.Character+1)
}

func renderTabs(tabs []editoripc.Tab) cli.Result {
	if len(tabs) == 0 {
		return cli.Empty(tabs, "No open editors")
	}

	rows := make([][]string, len(tabs))
	for i, tab := range tabs {
		language := styles.Muted.Render("-")
		if tab.LanguageID != nil {
			language = *tab.LanguageID
		}

		rows[i] = []string{tab.Path, language, styles.Success.Render(styles.Check(tab.Active)), styles.Warning.Render(styles.Check(tab.Dirty))}
	}

	return cli.Result{Text: func(out io.Writer) {
		styles.NewTable("Path", "Language", "Active", "Dirty").Title("Open Editors", len(tabs)).Rows(rows...).Print(out)
	}}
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
			styles.NewTable("Severity", "Location", "Source", "Message").Rows(diagnosticRows(file.Items)...).Print(out)
		}
	}}
}

func diagnosticRows(items []editoripc.Diagnostic) [][]string {
	rows := make([][]string, len(items))
	for i, item := range items {
		severity := item.Severity.Label
		if render, ok := severityStyles[severity]; ok {
			severity = render(severity)
		}

		rows[i] = []string{severity, location(item.Range.Start), item.Source, item.Message}
	}

	return rows
}
