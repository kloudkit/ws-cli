package cli

import (
	"regexp"

	"github.com/spf13/cobra"
)

var filePlaceholder = regexp.MustCompile(`[<\[](path|file|dest|zip)\b`)

func completeArgs(c Command) cobra.CompletionFunc {
	if c.Complete != nil {
		complete := suggest(c.Complete)

		return func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			return complete(cmd, args, typed)
		}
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
