package cli

import (
	"regexp"

	"github.com/spf13/cobra"
)

var filePlaceholder = regexp.MustCompile(`[<\[](path|file|dest|zip)\b`)

func completeArgs(c Command) cobra.CompletionFunc {
	switch {
	case c.Complete != nil:
		return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			return c.Complete(&Context{Command: cmd}), cobra.ShellCompDirectiveNoFileComp
		}
	case filePlaceholder.MatchString(c.Use):
		return nil
	}

	return cobra.NoFileCompletions
}
