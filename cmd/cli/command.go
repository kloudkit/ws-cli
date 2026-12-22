package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type Node interface {
	Build() *cobra.Command
}

type Command struct {
	Use        string
	Since      string
	Short      string
	Long       string
	Guide      string
	Aliases    []string
	SuggestFor []string
	Examples   Examples
	Flags      Flags
	Exclusive  [][]string
	Args       cobra.PositionalArgs
	MCP        *Tool
	Hidden     bool
	Raw        bool
	Complete   func(*Context) []string
	Ask        string
	Busy       string
	Run        func(*Context) error
	Result     func(*Context) (Result, error)
}

func (c Command) Build() *cobra.Command {
	cmd := &cobra.Command{
		Use:         c.Use,
		Short:       c.Short,
		Long:        c.Long,
		Aliases:     c.Aliases,
		SuggestFor:  c.SuggestFor,
		Example:     c.Examples.String(),
		Annotations: notes(c.Since, c.Guide),
		Hidden:      c.Hidden,
		Args:        c.Args,
	}

	if cmd.Args == nil {
		cmd.Args = argsFor(c.Use)
	}

	flags, exclusive := slices.Clone(c.Flags), slices.Clone(c.Exclusive)

	if c.Result != nil {
		flags = append(flags, jsonFlag)
	}

	if c.Raw {
		flags = append(flags, Bool("raw", "Print the bare value without styling"))
		exclusive = append(exclusive, []string{"json", "raw"})
	}

	cmd.ValidArgsFunction = completeArgs(c)

	run := c.Run
	if c.Result != nil {
		run = func(ctx *Context) error { return present(ctx, c.Busy, c.Result) }
	}

	validate := cmd.Args
	if c.Ask != "" {
		cmd.Args = orAsk(validate)
	}

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		config.SetDeprecationWriter(cmd.ErrOrStderr())

		if err := flags.validate(cmd); err != nil {
			return err
		}

		ctx := &Context{Command: cmd, Args: args}

		if c.Ask != "" {
			if err := ctx.askArgument(c.Ask, c.Complete, validate); err != nil {
				return aborted(err)
			}
		}

		return settle(run(ctx))
	}

	flags.register(cmd, cmd.Flags())

	for _, names := range exclusive {
		cmd.MarkFlagsMutuallyExclusive(names...)
	}

	if c.MCP != nil {
		mcp.Expose(cmd, c.MCP.spec(flags))
	}

	return cmd
}

type Group struct {
	Use        string
	Since      string
	Short      string
	Long       string
	Guide      string
	Aliases    []string
	SuggestFor []string
	Examples   Examples
	Flags      Flags
	Before     func(*Context) error
	Commands   []Node
	Sections   []Section
}

type Section struct {
	Title    string
	Commands []Node
}

func init() { cobra.EnableTraverseRunHooks = true }

func (g Group) Build() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        g.Use,
		Short:                      g.Short,
		Long:                       g.Long,
		Aliases:                    g.Aliases,
		SuggestFor:                 g.SuggestFor,
		Example:                    g.Examples.String(),
		Annotations:                notes(g.Since, g.Guide),
		SuggestionsMinimumDistance: 2,
		Args:                       groupArgs,
		RunE:                       func(*cobra.Command, []string) error { return nil },
	}

	cmd.SetFlagErrorFunc(flagError)

	g.Flags.register(cmd, cmd.PersistentFlags())

	if g.Before != nil {
		cmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
			return g.Before(&Context{Command: cmd, Args: args})
		}
	}

	for _, child := range g.Commands {
		cmd.AddCommand(child.Build())
	}

	for _, section := range g.Sections {
		cmd.AddGroup(&cobra.Group{ID: section.Title, Title: section.Title})

		for _, node := range section.Commands {
			child := node.Build()
			child.GroupID = section.Title
			cmd.AddCommand(child)
		}
	}

	return cmd
}

func AddCompletion(root *cobra.Command, short string) {
	root.InitDefaultCompletionCmd()

	for _, child := range root.Commands() {
		if child.Name() == "completion" {
			child.Short, child.Args = short, groupArgs
			child.RunE = func(*cobra.Command, []string) error { return nil }
		}
	}
}

func CheckHelpTopics(root *cobra.Command) {
	root.InitDefaultHelpCmd()

	help, _, _ := root.Find([]string{"help"})
	help.Args = func(_ *cobra.Command, topic []string) error {
		if found, rest, _ := root.Find(topic); found.HasSubCommands() && len(rest) > 0 {
			return unknownCommand(found, rest[0])
		}

		return nil
	}
}

func groupArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return pflag.ErrHelp
	}

	return unknownCommand(cmd, args[0])
}

func unknownCommand(cmd *cobra.Command, name string) error {
	hint := ""
	if suggestions := slices.Compact(cmd.SuggestionsFor(name)); len(suggestions) > 0 {
		hint = "\n\nDid you mean this?\n\t" + strings.Join(suggestions, "\n\t")
	}

	return fmt.Errorf("unknown command %q for %q%s", name, cmd.CommandPath(), hint)
}

func flagError(cmd *cobra.Command, err error) error {
	if args := cmd.Flags().Args(); cmd.HasSubCommands() && len(args) > 0 {
		return unknownCommand(cmd, args[0])
	}

	return err
}

func argsFor(use string) cobra.PositionalArgs {
	required, optional, many := 0, 0, strings.Contains(use, "...")

	for _, word := range strings.Fields(use) {
		switch word[0] {
		case '<':
			required++
		case '[':
			optional++
		}
	}

	switch {
	case many:
		return cobra.MinimumNArgs(required)
	case optional > 0 && required > 0:
		return cobra.RangeArgs(required, required+optional)
	case optional > 0:
		return cobra.MaximumNArgs(optional)
	case required > 0:
		return cobra.ExactArgs(required)
	}

	return cobra.NoArgs
}

func notes(since, guide string) map[string]string {
	notes := map[string]string{"since": since, "guide": guide}
	maps.DeleteFunc(notes, func(_, value string) bool { return value == "" })

	return notes
}
