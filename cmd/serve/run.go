package serve

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"

	"github.com/kloudkit/ws-cli/cmd/cli"
	portcmd "github.com/kloudkit/ws-cli/cmd/port"
	"github.com/kloudkit/ws-cli/internals/port"
	"github.com/kloudkit/ws-cli/internals/server"
)

type service struct {
	net.Listener
	handler http.Handler
	suffix  string
	out     io.Writer
}

func listen(ctx *cli.Context, bind string, handler http.Handler) (*service, error) {
	s := &service{handler: handler, out: ctx.Out()}

	if ctx.Changed("token") {
		value := ctx.String("token")

		token, err := server.ResolveToken(value)
		if err != nil {
			return nil, cli.Usage(err)
		}

		if s.handler = server.Gate(handler, token); value == "auto" {
			s.suffix = "?token=" + url.QueryEscape(token)
		}
	}

	var err error
	s.Listener, err = server.Listen(bind, ctx.Int("port"))

	return s, err
}

func (s *service) url() string { return server.DisplayURL(s.Addr()) + s.suffix }

func (s *service) run(ctx context.Context) error {
	return server.Handle(ctx, s.Listener, s.handler, s.out)
}

func (s *service) share(ctx context.Context, announce func()) error {
	defer s.Close()

	holding, stopHolding := context.WithCancel(ctx)
	defer stopHolding()

	serving, stopServing := context.WithCancel(context.Background())
	served := make(chan error, 1)
	number := s.Addr().(*net.TCPAddr).Port

	go func() {
		served <- s.run(serving)
		stopHolding()
	}()

	shared := false
	by, err := port.Hold(holding, number, func(event port.Event) {
		shared = true
		announce()
		fmt.Fprintln(s.out)
		for i := range event.URLs {
			event.URLs[i] += s.suffix
		}
		portcmd.PrintShared(s.out, event)
		server.PrintStop(s.out)
	})

	stopServing()
	if serveErr := <-served; serveErr != nil {
		return serveErr
	}

	if err != nil {
		return err
	}

	portcmd.PrintEnded(s.out, number, by, shared)

	return nil
}
