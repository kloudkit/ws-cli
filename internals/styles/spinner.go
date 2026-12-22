package styles

import (
	"fmt"
	"os"
	"time"

	"github.com/kloudkit/ws-cli/internals/terminal"
)

const (
	spinnerDelay = 300 * time.Millisecond
	spinnerFrame = 80 * time.Millisecond
)

var frames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

func Spin(message string) (stop func()) {
	if !terminal.Is(os.Stderr) || os.Getenv("TERM") == "dumb" {
		return func() {}
	}

	quit, done := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(done)

		select {
		case <-quit:
			return
		case <-time.After(spinnerDelay):
		}

		out, tick := NewWriter(os.Stderr), time.NewTicker(spinnerFrame)
		defer tick.Stop()

		for i := 0; ; i++ {
			fmt.Fprintf(out, "\r%s%s %s", indent, Header.Render(string(frames[i%len(frames)])), Muted.Render(message))

			select {
			case <-quit:
				fmt.Fprint(os.Stderr, "\r\x1b[K")
				return
			case <-tick.C:
			}
		}
	}()

	return func() {
		close(quit)
		<-done
	}
}
