package terminal

import (
	"os"

	"golang.org/x/term"
)

var Is = func(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }

func Draws(file *os.File) bool { return Is(file) && os.Getenv("TERM") != "dumb" }

func Width() int {
	if !Is(os.Stdout) {
		return 0
	}

	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		return 0
	}

	return width
}
