package cli

import (
	"regexp"

	"github.com/spf13/cobra"
)

var filePlaceholder = regexp.MustCompile(`[<\[](path|file|dest|zip)\b`)

func completeArgs(c Command) cobra.CompletionFunc {
	if c.Complete != nil {
		return suggest(func(ctx *Context) []string {
			if len(ctx.Args) > 0 {
				return nil
			}

			return c.Complete(ctx)
		})
	}

	if filePlaceholder.MatchString(c.Use) {
		return nil
	}

	return cobra.NoFileCompletions
}

func suggest(values func(*Context) []string) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return values(&Context{Command: cmd, Args: args}), cobra.ShellCompDirectiveNoFileComp
	}
}
