package info

import (
	"bytes"
	"errors"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/metrics"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/kloudkit/ws-cli/internals/terminal"
)

const refreshEvery = 2 * time.Second

type sample struct {
	summary *metrics.WorkspaceSummary
	err     error
}

type watcher struct {
	gpu    bool
	latest sample
	cpu    []float64
	memory []float64
}

func watchMetrics(gpu bool) error {
	if !terminal.Is(os.Stdout) || !terminal.Is(os.Stdin) {
		return cli.Failure(errors.New("--watch needs a terminal"))
	}

	final, err := tea.NewProgram(watcher{gpu: gpu}, tea.WithEnvironment(styles.ColorEnv())).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}

	if err != nil {
		return err
	}

	return final.(watcher).latest.err
}

func (w watcher) read() tea.Msg {
	summary, err := readMetrics(w.gpu)

	return sample{summary, err}
}

func (w watcher) Init() tea.Cmd { return w.read }

func (w watcher) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case sample:
		if w.latest = message; message.err != nil {
			return w, tea.Quit
		}

		w.cpu = append(w.cpu, message.summary.CPUUsage/100)
		w.memory = append(w.memory, share(message.summary.MemoryUsed, message.summary.MemoryTotal))

		return w, tea.Tick(refreshEvery, func(time.Time) tea.Msg { return w.read() })
	case tea.KeyPressMsg:
		switch message.String() {
		case "q", "esc", "ctrl+c":
			return w, tea.Quit
		}
	}

	return w, nil
}

func (w watcher) past() history {
	past := history{cpu: "\n" + styles.Spark(w.cpu)}
	if w.latest.summary.MemoryTotal > 0 {
		past.memory = "\n" + styles.Spark(w.memory)
	}

	return past
}

func (w watcher) View() tea.View {
	if w.latest.summary == nil {
		return tea.NewView("")
	}

	var screen bytes.Buffer
	metricsTable(w.latest.summary, w.past()).Print(&screen)
	styles.PrintMuted(&screen, "Press q to stop")

	return tea.NewView(screen.String())
}
