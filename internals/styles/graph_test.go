package styles

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/kloudkit/ws-cli/internals/terminal"
	"gotest.tools/v3/assert"
)

func onTerminal(t *testing.T, yes bool) {
	t.Helper()
	was := terminal.Is
	t.Cleanup(func() { terminal.Is = was })
	terminal.Is = func(*os.File) bool { return yes }
	t.Setenv("TERM", "xterm-256color")
}

func TestBar(t *testing.T) {
	for share, want := range map[float64]string{
		-1: strings.Repeat("·", 16), 0: strings.Repeat("·", 16), 0.5: strings.Repeat("■", 8) + strings.Repeat("·", 8), 3: strings.Repeat("■", 16),
	} {
		assert.Equal(t, ansi.Strip(Bar(share)), want, share)
	}
}

func TestSparkKeepsItsWidthAndTheLatestValues(t *testing.T) {
	assert.Equal(t, ansi.Strip(Spark([]float64{0, 0.5, 1})), "▁▅█"+strings.Repeat(" ", SparkWidth-3))

	many := append(make([]float64, SparkWidth), 1)
	assert.Equal(t, ansi.Strip(Spark(many)), strings.Repeat("▁", SparkWidth-1)+"█")
}

func TestLinksNeedATerminal(t *testing.T) {
	t.Setenv(forceColorEnv, "1")

	onTerminal(t, false)
	assert.Equal(t, Link("https://a.example"), "https://a.example")

	onTerminal(t, true)
	assert.Assert(t, strings.Contains(Link("https://a.example"), "\x1b]8;;https://a.example"))

	table := NewTable().Rows([]string{"URL", "https://a.example/a/long/path"}).RenderWidth(30)
	assert.Equal(t, strings.Count(table, "\x1b]8;;https://a.example/a/long/path"), 2, table)

	t.Setenv("TERM", "dumb")
	assert.Equal(t, Link("https://a.example"), "https://a.example")
}
