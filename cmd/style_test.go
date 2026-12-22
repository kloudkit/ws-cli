package cmd_test

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestOnlyHelpHasAShorthand(t *testing.T) {
	eachCommand(func(c *cobra.Command) {
		c.InitDefaultHelpFlag()
		c.InitDefaultVersionFlag()

		c.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Shorthand != "" && f.Name != "help" {
				t.Errorf("%s --%s has the shorthand -%s", c.CommandPath(), f.Name, f.Shorthand)
			}
		})
	})
}
