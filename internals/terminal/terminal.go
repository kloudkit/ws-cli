package terminal

import (
	"os"

	"golang.org/x/term"
)

var Is = func(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }

func Draws(file *os.File) bool { return Is(file) && os.Getenv("TERM") != "dumb" }

func Width() int {
	width, _, _ := term.GetSize(int(os.Stdout.Fd()))

	return width
}
