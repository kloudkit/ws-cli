package port

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/kloudkit/ws-cli/internals/config"
	wsnet "github.com/kloudkit/ws-cli/internals/net"
	"github.com/kloudkit/ws-cli/internals/procfs"
)

var (
	EditorDir  = "/usr/lib/workspace"
	EditorPort = func() int {
		port, _ := config.Load().Int("server.port")
		return port
	}
)

type Listener struct {
	Port      int
	Addresses []string
	Editor    bool
}

type Source struct {
	Kind string `json:"kind"`
	Pid  int    `json:"pid,omitempty"`
}

func (s Source) String() string {
	if s.Kind == "cli" {
		return fmt.Sprintf("ws-cli pid %d", s.Pid)
	}

	return "the editor"
}

type Share struct {
	Port   int      `json:"port"`
	Access string   `json:"access"`
	Source Source   `json:"source"`
	URLs   []string `json:"urls"`
}

type Listing struct {
	Enabled       bool    `json:"enabled"`
	LoginRequired bool    `json:"loginRequired"`
	Shares        []Share `json:"shares"`
}

type Event struct {
	Share
	Event         string `json:"event"`
	LoginRequired bool   `json:"loginRequired"`
	By            string `json:"by"`
}

type TabPort struct {
	Port      int    `json:"port"`
	Privacy   string `json:"privacy"`
	Forwarded bool   `json:"forwarded"`
	Running   *bool  `json:"running"`
}

type Cleared struct {
	Closed []int `json:"closed"`
}

func Self() Source {
	return Source{Kind: "cli", Pid: os.Getpid()}
}

func ParsePort(raw string) (int, error) {
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port %q: expected a number from 1 to 65535", raw)
	}

	return port, nil
}

func Listeners() ([]Listener, error) {
	byPort := map[int][]string{}
	inodes := map[int][]string{}
	read := 0

	for _, table := range []string{"tcp", "tcp6"} {
		sockets, err := procfs.Sockets(table)
		if err != nil {
			continue
		}
		read++

		for _, socket := range sockets {
			address, port, ok := socket.Address()
			if !ok || socket.State != procfs.Listen {
				continue
			}

			if !slices.Contains(byPort[port], address) {
				byPort[port] = append(byPort[port], address)
			}
			inodes[port] = append(inodes[port], socket.Inode)
		}
	}

	if read == 0 {
		return nil, errors.New("cannot read the listening ports from /proc/net/tcp or /proc/net/tcp6")
	}

	editorPort, editorSockets := EditorPort(), editorSockets()

	listeners := make([]Listener, 0, len(byPort))
	for port, addresses := range byPort {
		slices.Sort(addresses)
		editor := port == editorPort || allEditor(inodes[port], editorSockets)
		listeners = append(listeners, Listener{Port: port, Addresses: addresses, Editor: editor})
	}

	slices.SortFunc(listeners, func(a, b Listener) int { return a.Port - b.Port })

	return listeners, nil
}

func allEditor(inodes []string, editorSockets map[string]bool) bool {
	for _, inode := range inodes {
		if !editorSockets[inode] {
			return false
		}
	}

	return true
}

func editorSockets() map[string]bool {
	sockets := map[string]bool{}
	processes, _ := procfs.Processes()

	for _, process := range processes {
		if !strings.HasPrefix(process.Executable(), strings.TrimSuffix(EditorDir, "/")+"/") {
			continue
		}

		for target := range process.OpenFiles() {
			if inode, ok := strings.CutPrefix(target, "socket:["); ok {
				sockets[strings.TrimSuffix(inode, "]")] = true
			}
		}
	}

	return sockets
}

func List() (Listing, error) {
	return wsnet.SessionCall[Listing](http.MethodGet, "/ports", nil, "the public ports")
}

func Unshare(port int) error {
	_, err := wsnet.SessionCall[json.RawMessage](http.MethodPost, "/ports/unshare", map[string]any{"port": port, "source": Self()}, "the workspace server's answer")
	return err
}

func Hold(ctx context.Context, port int, onShared func(Event)) (string, error) {
	body, err := wsnet.SessionStream("/ports/share", map[string]any{"port": port, "source": Self()})
	if err != nil {
		return "", err
	}
	defer body.Close()

	stop := context.AfterFunc(ctx, func() { body.Close() })
	defer stop()

	decoder := json.NewDecoder(body)
	shared := false
	for {
		var next Event
		if err := decoder.Decode(&next); err != nil {
			switch {
			case ctx.Err() != nil:
				return "", nil
			case shared:
				return "the workspace server", nil
			case errors.Is(err, io.EOF):
				return "", fmt.Errorf("the workspace server ended the share of port %d before confirming it", port)
			default:
				return "", fmt.Errorf("lost the workspace server while sharing port %d: %w", port, err)
			}
		}

		switch next.Event {
		case "shared":
			shared = true
			onShared(next)
		case "unshared":
			return next.By, nil
		}
	}
}

func Tab() ([]TabPort, error) {
	return wsnet.Call[[]TabPort]("", "portList", nil, wsnet.AnswerWait, "the editor's Ports tab")
}

func Clear() (Cleared, error) {
	return wsnet.Call[Cleared]("", "portClear", nil, wsnet.AnswerWait, "the editor's answer")
}
