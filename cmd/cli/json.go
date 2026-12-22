package cli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"

	"github.com/kloudkit/ws-cli/internals/terminal"
)

var jsonFlag = Bool("json", "Print the result as JSON").ForAgents()

func printJSON(out io.Writer, data any) error {
	var options []json.Options
	if terminal.Is(os.Stdout) {
		options = append(options, jsontext.WithIndent("  "))
	}

	encoded, err := json.Marshal(data, options...)
	if err != nil {
		return fmt.Errorf("cannot encode the result as JSON: %w", err)
	}

	_, err = fmt.Fprintf(out, "%s\n", encoded)

	return err
}
