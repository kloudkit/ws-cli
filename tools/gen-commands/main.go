package main

import (
	"fmt"
	"os"

	"github.com/kloudkit/ws-cli/cmd"
	"github.com/kloudkit/ws-cli/internals/docs"
)

func main() {
	data, err := docs.Serialize(cmd.RootCmd(), os.DirFS("cmd/testdata/output"))
	if err == nil {
		err = os.WriteFile("commands.yaml", data, 0o644)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
