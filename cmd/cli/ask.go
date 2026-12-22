package cli

import (
	"errors"

	"github.com/kloudkit/ws-cli/internals/io"
	"github.com/kloudkit/ws-cli/internals/prompt"
	"github.com/spf13/cobra"
)

const noInput = "no-input"

func NoInput() Flag { return Bool(noInput, "Never ask a question, fail instead") }

func (c *Context) MayAsk() bool { return !c.Bool(noInput) && prompt.Allowed() }

func (c *Context) Overwrite(write func(force bool) error) error {
	err := write(c.Bool("force"))

	exists, found := errors.AsType[io.ExistsError](err)
	if !found || !c.MayAsk() {
		return err
	}

	agreed, asked := prompt.Confirm("Overwrite " + string(exists) + "?")
	switch {
	case asked != nil:
		return asked
	case agreed:
		return write(true)
	}

	return err
}

func orAsk(validate cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		err := validate(cmd, args)
		if err != nil && len(args) == 0 && (&Context{Command: cmd}).MayAsk() {
			return nil
		}

		return err
	}
}

func (c *Context) askArgument(question string, choices func(*Context) []string, validate cobra.PositionalArgs) error {
	missing := validate(c.Command, c.Args)
	if missing == nil {
		return nil
	}

	offered := choices(c)
	if len(offered) == 0 {
		return missing
	}

	picked, err := prompt.Choose(question, offered)
	c.Args = []string{picked}

	return err
}
