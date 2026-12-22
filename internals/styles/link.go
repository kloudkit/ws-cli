package styles

import (
	"os"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/kloudkit/ws-cli/internals/terminal"
)

func Link(url string) string { return linkTo(url, url) }

func linkTo(url, text string) string {
	if !terminal.Draws(os.Stdout) {
		return text
	}

	return ansi.SetHyperlink(url) + text + ansi.ResetHyperlink()
}

func isURL(text string) bool {
	return (strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://")) && !strings.ContainsAny(text, " \n")
}
