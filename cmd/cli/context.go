package cli

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kloudkit/ws-cli/internals/terminal"
	"github.com/spf13/cobra"
)

type Context struct {
	*cobra.Command
	Args []string
}

func (c *Context) In() io.Reader  { return c.InOrStdin() }
func (c *Context) Out() io.Writer { return c.OutOrStdout() }
func (c *Context) Err() io.Writer { return c.ErrOrStderr() }

func (c *Context) NothingPiped() bool { return c.In() == os.Stdin && terminal.Is(os.Stdin) }

func (c *Context) Arg(i int) string {
	if i < len(c.Args) {
		return c.Args[i]
	}

	return ""
}

func (c *Context) Changed(name string) bool { return c.Flags().Changed(name) }

func (c *Context) Bool(name string) bool              { return value(c.Flags().GetBool(name)) }
func (c *Context) String(name string) string          { return value(c.Flags().GetString(name)) }
func (c *Context) Int(name string) int                { return value(c.Flags().GetInt(name)) }
func (c *Context) Duration(name string) time.Duration { return value(c.Flags().GetDuration(name)) }
func (c *Context) Strings(name string) []string       { return value(c.Flags().GetStringSlice(name)) }
func (c *Context) Map(name string) map[string]string  { return value(c.Flags().GetStringToString(name)) }

func value[T any](v T, _ error) T { return v }

func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}
