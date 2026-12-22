package cli

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

type Context struct {
	*cobra.Command
	Args []string
}

func (c *Context) In() io.Reader  { return c.InOrStdin() }
func (c *Context) Out() io.Writer { return c.OutOrStdout() }
func (c *Context) Err() io.Writer { return c.ErrOrStderr() }

func (c *Context) Arg(i int) string {
	if i < len(c.Args) {
		return c.Args[i]
	}

	return ""
}

func (c *Context) Changed(name string) bool { return c.Flags().Changed(name) }

func (c *Context) Bool(name string) bool {
	v, _ := c.Flags().GetBool(name)
	return v
}

func (c *Context) String(name string) string {
	v, _ := c.Flags().GetString(name)
	return v
}

func (c *Context) Int(name string) int {
	v, _ := c.Flags().GetInt(name)
	return v
}

func (c *Context) Duration(name string) time.Duration {
	v, _ := c.Flags().GetDuration(name)
	return v
}

func (c *Context) Strings(name string) []string {
	v, _ := c.Flags().GetStringSlice(name)
	return v
}

func (c *Context) Map(name string) map[string]string {
	v, _ := c.Flags().GetStringToString(name)
	return v
}

func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}
