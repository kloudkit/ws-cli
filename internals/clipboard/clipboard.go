package clipboard

import (
	"fmt"
	"io"

	"github.com/kloudkit/ws-cli/internals/net"
)

func Paste(writer io.Writer) error {
	text, err := net.Call[string]("", "clipboardRead", nil, net.AnswerWait, "the clipboard")
	if err != nil {
		return err
	}

	if _, err := io.WriteString(writer, text); err != nil {
		return fmt.Errorf("cannot print clipboard data: %w", err)
	}

	return nil
}

func Copy(reader io.Reader) error {
	content, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("cannot read clipboard input: %w", err)
	}

	return net.Send("", "clipboard", map[string]string{"content": string(content)}, net.AnswerWait)
}
