package port

import (
	_ "embed"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/port"
	"github.com/kloudkit/ws-cli/internals/server"
	"github.com/kloudkit/ws-cli/internals/styles"
)

const openNotice = "sign-in is off in this workspace, so every forwarded port is already open to anyone who can reach it"

func PrintShared(out io.Writer, shared port.Event) {
	styles.PrintTitle(out, "Public Port")

	pairs := []styles.Pair{{Key: "Port", Value: strconv.Itoa(shared.Port)}, {Key: "Access", Value: shared.Access}}
	for _, url := range shared.URLs {
		pairs = append(pairs, styles.Pair{Key: "URL", Value: styles.Link(url)})
	}

	styles.PrintKeyValues(out, pairs...)

	if !shared.LoginRequired {
		fmt.Fprintln(out)
		styles.PrintWarning(out, openNotice)
	}
}

func PrintEnded(out io.Writer, port int, by string, shared bool) {
	fmt.Fprintln(out)

	if !shared {
		return
	}

	if by == "" {
		styles.PrintSuccess(out, fmt.Sprintf("Port %d is private again", port))
		return
	}

	styles.PrintWarning(out, fmt.Sprintf("Port %d is private again: unshared by %s", port, by))
}

//go:embed share.md
var shareGuide string

var shareCmd = cli.Command{
	Use:      "share <port>",
	Since:    "0.6.2",
	Short:    "Make a forwarded port public until you stop",
	Long:     "Make a port answer on its proxy-domain host without the workspace sign-in, and keep it public while this command runs. Prints the public URLs; Ctrl+C, or `ws-cli port unshare` from any terminal, makes the port private again. Needs WS_SERVER_PROXY_ALLOW_PUBLIC and WS_SERVER_PROXY_DOMAIN. The /proxy/<port>/ path always needs sign-in.",
	Guide:    shareGuide,
	Complete: listening,
	Ask:      "Which port do you want to share?",
	Run: func(ctx *cli.Context) error {
		number, err := port.ParsePort(ctx.Arg(0))
		if err != nil {
			return err
		}

		signals, stop := cli.SignalContext()
		defer stop()

		shared := false
		by, err := port.Hold(signals, number, func(event port.Event) {
			shared = true
			PrintShared(ctx.Out(), event)
			server.PrintStop(ctx.Out())
		})
		if err != nil {
			return err
		}

		PrintEnded(ctx.Out(), number, by, shared)

		return nil
	},
}

var unshareCmd = cli.Command{
	Use:      "unshare <port>",
	Since:    "0.6.2",
	Short:    "Make a public port private",
	Long:     "End the share of a public port, whoever holds it: a `ws-cli port share` in another terminal exits, and a share set in the editor's Ports view goes back to private.",
	Complete: shared,
	Ask:      "Which port do you want to make private?",
	Run: func(ctx *cli.Context) error {
		number, err := port.ParsePort(ctx.Arg(0))
		if err != nil {
			return err
		}

		if err := port.Unshare(number); err != nil {
			return err
		}

		styles.PrintSuccess(ctx.Out(), fmt.Sprintf("Port %d is private", number))

		return nil
	},
}

var listCmd = cli.Command{
	Use:   "list",
	Since: "0.6.2",
	Short: "List the listening ports and which are public",
	Long:  "List the TCP ports listening in the workspace, other than the editor's own, whether each one is public or private, its public URLs, and its state in the editor's Ports tab.",
	MCP:   cli.ReadTool(),
	Busy:  "Reading the ports",
	Result: func(*cli.Context) (cli.Result, error) {
		listeners, err := port.Listeners()
		if err != nil {
			return cli.Result{}, err
		}

		var found survey
		found.listeners = listeners
		found.listing, found.listErr = port.List()
		found.tab, found.tabErr = port.Tab()

		return found.result(), nil
	},
}

var pruneCmd = cli.Command{
	Use:        "prune",
	Since:      "0.8.0",
	SuggestFor: []string{"clear"},
	Short:      "Close the unused ports in the editor's Ports tab",
	Long:       "Close the forwarded ports in the editor's Ports tab whose process has exited. A port with a live process stays.",
	Result: func(*cli.Context) (cli.Result, error) {
		cleared, err := port.Clear()
		if err != nil {
			return cli.Result{}, err
		}

		if len(cleared.Closed) == 0 {
			return cli.Empty(cleared, "No unused ports to close"), nil
		}

		closed := make([]string, len(cleared.Closed))
		for i, number := range cleared.Closed {
			closed[i] = strconv.Itoa(number)
		}

		return cli.Result{Data: cleared, Text: func(out io.Writer) {
			styles.PrintSuccess(out, "Closed the unused ports", styles.Pair{Key: "Ports", Value: strings.Join(closed, ", ")})
		}}, nil
	},
}

var Group = cli.Group{
	Use:   "port",
	Since: "0.6.2",
	Short: "Share and list the workspace's ports",
	Long:  "Make a forwarded port public on its proxy-domain host without the workspace sign-in, list the listening ports and which are public, and tidy the editor's Ports tab.",
	Examples: cli.Examples{
		{Note: "Share a dev server until Ctrl+C", Line: "ws-cli port share 8000"},
		{Note: "End a share from any terminal", Line: "ws-cli port unshare 8000"},
		{Note: "See what is listening and what is public", Line: "ws-cli port list"},
		{Note: "Close the unused ports in the editor's Ports tab", Line: "ws-cli port prune"},
	},
	Commands: []cli.Node{shareCmd, unshareCmd, listCmd, pruneCmd},
}
