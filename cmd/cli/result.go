package cli

import (
	"fmt"
	"io"

	"github.com/kloudkit/ws-cli/internals/styles"
)

type Result struct {
	Raw      string
	Data     any
	Text     func(io.Writer)
	Warnings []string
}

func Empty(data any, message string) Result {
	return Result{Data: data, Text: func(out io.Writer) { styles.PrintEmpty(out, message) }}
}

func List(data any, title string, items []styles.Pair, hints ...styles.Pair) Result {
	return Result{Data: data, Text: func(out io.Writer) {
		styles.PrintTitle(out, title, len(items))
		styles.PrintList(out, items)

		if len(hints) > 0 {
			styles.PrintHints(out, hints...)
		}
	}}
}

func Done(data any, message string, details ...styles.Pair) Result {
	return Result{Data: data, Text: func(out io.Writer) { styles.PrintSuccess(out, message, details...) }}
}

func present(ctx *Context, busy string, produce func(*Context) (Result, error)) error {
	stop := styles.Spin(busy)
	result, err := produce(ctx)
	stop()

	notes := ctx.Out()

	switch {
	case err != nil:
		notes = ctx.Err()
	case ctx.Bool("json"):
		notes = ctx.Err()
		err = printJSON(ctx.Out(), result.Data)
	case ctx.Bool("raw"):
		notes = ctx.Err()
		_, err = io.WriteString(ctx.Out(), result.Raw)
	case result.Text != nil:
		result.Text(ctx.Out())
	}

	for i, warning := range result.Warnings {
		if i == 0 && notes == ctx.Out() && result.Text != nil {
			fmt.Fprintln(notes)
		}

		styles.PrintWarning(notes, warning)
	}

	return err
}
