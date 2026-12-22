package styles

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/kloudkit/ws-cli/internals/terminal"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	tables "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

const (
	proseWidth = 80
	guidePad   = 6
)

var (
	strong    = lipgloss.NewStyle().Foreground(Mauve).Bold(true)
	emphasis  = lipgloss.NewStyle().Foreground(Peach).Italic(true)
	code      = lipgloss.NewStyle().Foreground(Teal)
	reference = lipgloss.NewStyle().Foreground(Blue).Underline(true)
)

type document struct {
	source []byte
	width  int
}

func PrintMarkdown(w io.Writer, src string) {
	if strings.TrimSpace(src) != "" {
		fmt.Fprintln(w, hang(indent, indent, renderMarkdown(src, proseWidth-2*len(indent))))
	}
}

func Guide(src string) string {
	width := proseWidth
	if terminal.Width() > 0 {
		width = max(20, min(width, terminal.Width()-guidePad))
	}

	return renderMarkdown(src, width)
}

func renderMarkdown(src string, width int) string {
	d := document{[]byte(src), width}
	root := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(d.source))

	return strings.Join(each(root, d.block), "\n\n")
}

func each[T any](parent ast.Node, visit func(ast.Node) T) []T {
	var all []T
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		all = append(all, visit(child))
	}

	return all
}

func (d document) block(node ast.Node) string {
	switch node := node.(type) {
	case *ast.FencedCodeBlock:
		rows := highlight(string(node.Lines().Value(d.source)), "."+string(node.Language(d.source)))
		return hang(" ", " ", strings.Join(rows, "\n"))
	case *ast.List:
		return d.list(node)
	case *tables.Table:
		return d.table(node)
	case *ast.Heading:
		return lipgloss.Wrap(d.inline(node, strong), d.width, "")
	}

	return lipgloss.Wrap(d.inline(node, Value), d.width, "")
}

func (d document) list(list *ast.List) string {
	number := list.Start

	items := each(list, func(item ast.Node) string {
		marker := "• "
		if list.IsOrdered() {
			marker = fmt.Sprintf("%d. ", number)
			number++
		}

		inner := document{d.source, d.width - len(indent)}

		return hang(marker, strings.Repeat(" ", lipgloss.Width(marker)), strings.Join(each(item, inner.block), "\n"))
	})

	return strings.Join(items, "\n")
}

func (d document) table(node ast.Node) string {
	rows := each(node, func(row ast.Node) []string {
		return each(row, func(cell ast.Node) string { return d.inline(cell, Value) })
	})

	return table.New().
		Width(d.width).
		Border(lipgloss.NormalBorder()).
		BorderStyle(Border).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		StyleFunc(func(int, int) lipgloss.Style { return lipgloss.NewStyle().Padding(0, 1) }).
		Headers(rows[0]...).
		Rows(rows[1:]...).
		Render()
}

func (d document) inline(parent ast.Node, style lipgloss.Style) string {
	return strings.Join(each(parent, func(node ast.Node) string {
		switch node := node.(type) {
		case *ast.Text:
			words := strings.ReplaceAll(string(node.Value(d.source)), "\n", " ")
			if node.SoftLineBreak() {
				words += " "
			}

			return style.Render(words)
		case *ast.RawHTML:
			return style.Render(string(node.Segments.Value(d.source)))
		case *ast.CodeSpan:
			return d.inline(node, code)
		case *ast.Link:
			return d.inline(node, code) + " " + reference.Render(string(node.Destination))
		case *ast.Emphasis:
			if node.Level == 2 {
				return d.inline(node, strong)
			}

			return d.inline(node, emphasis)
		}

		return d.inline(node, style)
	}), "")
}

func hang(first, rest, text string) string {
	return first + strings.ReplaceAll(text, "\n", "\n"+rest)
}
