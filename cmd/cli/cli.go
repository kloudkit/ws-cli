package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type Run func(cmd *cobra.Command, args []string) error

type MCPOption func(annotations map[string]string)

const (
	MCPRead  = mcp.Read
	MCPWrite = mcp.Write
)

func New(use, since, short, long string, run Run) *cobra.Command {
	return &cobra.Command{Use: use, Annotations: map[string]string{"since": since}, Short: short, Long: long, RunE: func(cmd *cobra.Command, args []string) error {
		return Failed(run(cmd, args))
	}}
}

func Group(use, since, short, long, example string, children ...*cobra.Command) *cobra.Command {
	cmd := New(use, since, short, long, func(*cobra.Command, []string) error { return nil })
	cmd.Example = example
	cmd.Args = groupArgs
	cmd.SuggestionsMinimumDistance = 2
	cmd.AddCommand(children...)

	return cmd
}

func groupArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return pflag.ErrHelp
	}

	return unknownCommand(cmd, args[0])
}

func unknownCommand(cmd *cobra.Command, name string) error {
	message := fmt.Sprintf("unknown command %q for %q", name, cmd.CommandPath())
	if suggestions := cmd.SuggestionsFor(name); len(suggestions) > 0 {
		message += "\n\nDid you mean this?\n\t" + strings.Join(suggestions, "\n\t")
	}

	return errors.New(message)
}

func FlagError(cmd *cobra.Command, err error) error {
	if args := cmd.Flags().Args(); cmd.HasSubCommands() && len(args) > 0 {
		return unknownCommand(cmd, args[0])
	}

	return err
}

type failure struct{ error }

func (f failure) Unwrap() error { return f.error }

func Failed(err error) error {
	if err == nil {
		return nil
	}

	return failure{err}
}

func ExitCode(err error) int {
	var failed failure

	switch {
	case err == nil:
		return 0
	case errors.As(err, &failed):
		return 1
	}

	return 2
}

func MCP(cmd *cobra.Command, access mcp.Access, opts ...MCPOption) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}

	cmd.Annotations[mcp.AnnotationAccess] = string(access)

	for _, opt := range opts {
		opt(cmd.Annotations)
	}

	return cmd
}

func MCPWhen(terms ...string) MCPOption {
	return func(annotations map[string]string) { annotations[mcp.AnnotationWhen] = strings.Join(terms, ",") }
}

func MCPFlags(names ...string) MCPOption {
	return func(annotations map[string]string) { annotations[mcp.AnnotationFlags] = strings.Join(names, ",") }
}

func Bool(cmd *cobra.Command, name string) bool {
	v, _ := cmd.Flags().GetBool(name)
	return v
}

func String(cmd *cobra.Command, name string) string {
	v, _ := cmd.Flags().GetString(name)
	return v
}

func Int(cmd *cobra.Command, name string) int {
	v, _ := cmd.Flags().GetInt(name)
	return v
}

func Duration(cmd *cobra.Command, name string) time.Duration {
	v, _ := cmd.Flags().GetDuration(name)
	return v
}

func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}
